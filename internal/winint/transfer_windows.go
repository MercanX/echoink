package winint

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

var (
	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	procGetWindowThreadProcessID = user32.NewProc("GetWindowThreadProcessId")
	procGetGUIThreadInfo         = user32.NewProc("GetGUIThreadInfo")
	procSendInput                = user32.NewProc("SendInput")
	procOpenClipboard            = user32.NewProc("OpenClipboard")
	procCloseClipboard           = user32.NewProc("CloseClipboard")
	procEmptyClipboard           = user32.NewProc("EmptyClipboard")
	procEnumClipboardFormats     = user32.NewProc("EnumClipboardFormats")
	procGetClipboardData         = user32.NewProc("GetClipboardData")
	procSetClipboardData         = user32.NewProc("SetClipboardData")
	procGetClipboardOwner        = user32.NewProc("GetClipboardOwner")
	procGetClipboardFormatName   = user32.NewProc("GetClipboardFormatNameW")
	procRegisterClipboardFormat  = user32.NewProc("RegisterClipboardFormatW")
	procGlobalAlloc              = kernel32.NewProc("GlobalAlloc")
	procGlobalFree               = kernel32.NewProc("GlobalFree")
	procGlobalLock               = kernel32.NewProc("GlobalLock")
	procGlobalUnlock             = kernel32.NewProc("GlobalUnlock")
	procGlobalSize               = kernel32.NewProc("GlobalSize")
)

const (
	cfUnicodeText = 13
	// maxSnapshot'tan büyük pano kopyalanmaz; metin tuş olarak gönderilir.
	maxSnapshot = 64 << 20

	inputKeyboard   = 1
	keyUp           = 2
	keyUnicode      = 4
	vkV             = 0x56
	tokenElevation  = 20
	queryLimited    = 0x1000
	clipboardTries  = 15
	clipboardPeriod = 20 * time.Millisecond
)

// privateFormats metni pano geçmişi, bulut panosu ve pano izleyicileri dışında
// tutar (Windows "Cloud Clipboard and Clipboard History Formats"). Değer DWORD 0'dır.
var privateFormats = []string{
	"ExcludeClipboardContentFromMonitorProcessing",
	"CanIncludeInClipboardHistory",
	"CanUploadToCloudClipboard",
}

// ownCopies kullanıcının Echoink içindeki "Kopyala" işlemlerini sayar; pano
// sahibi aynı pencere olduğundan sahiplik tek başına bunu ayıramaz.
var ownCopies atomic.Uint64

type guiThreadInfo struct {
	size, flags                                     uint32
	active, focus, capture, menuOwner, moveSize, cr uintptr
	caret                                           [4]int32
}

type keyInput struct {
	kind        uint32
	_           uint32
	vk, scan    uint16
	flags, time uint32
	extra       uintptr
	_           [8]byte // INPUT birliğinin en büyük üyesi MOUSEINPUT'tur
}

// CurrentTarget ön plandaki pencere ve odaklı denetimidir.
func CurrentTarget() Target {
	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return Target{}
	}
	t := Target{Window: hwnd}
	tid, _, _ := procGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&t.Process)))
	info := guiThreadInfo{size: uint32(unsafe.Sizeof(guiThreadInfo{}))}
	if r, _, _ := procGetGUIThreadInfo.Call(tid, uintptr(unsafe.Pointer(&info))); r != 0 {
		t.Focus = info.focus
	}
	return t
}

// Deliver metni t hâlâ ön plandaysa oraya yazar; owner panonun sahibi olacak
// penceredir. Arayüz iş parçacığından çağrılmaz.
func Deliver(ctx context.Context, owner uintptr, t Target, text string) (restored bool, err error) {
	return deliver(ctx, windows{owner}, t, text)
}

// CopyText kullanıcının açık isteğiyle metni panoya koyar.
func CopyText(owner uintptr, text string) error {
	return withClipboard(owner, func() error {
		h, err := globalFrom(textBytes(text))
		if err != nil {
			return err
		}
		ownCopies.Add(1)
		procEmptyClipboard.Call()
		return setData(cfUnicodeText, h)
	})
}

type windows struct{ owner uintptr }

func (windows) current() Target       { return CurrentTarget() }
func (windows) sleep(d time.Duration) { time.Sleep(d) }

func (windows) keysHeld() bool {
	for _, vk := range []uint32{vkShift, vkControl, vkMenu, vkLWin, vkRWin} {
		if KeyDown(vk) {
			return true
		}
	}
	return false
}

// elevated yetkisi okunamayan süreci de yükseltilmiş sayar: SendInput böyle
// pencerelerde sessizce etkisiz kalabilir.
func (windows) elevated(pid uint32) bool {
	if self, err := syscall.OpenCurrentProcessToken(); err == nil {
		defer self.Close()
		if on, err := tokenElevated(self); err == nil && on {
			return false
		}
	}
	p, err := syscall.OpenProcess(queryLimited, false, pid)
	if err != nil {
		return true
	}
	defer syscall.CloseHandle(p)
	var t syscall.Token
	if err := syscall.OpenProcessToken(p, syscall.TOKEN_QUERY, &t); err != nil {
		return true
	}
	defer t.Close()
	on, err := tokenElevated(t)
	return err != nil || on
}

func tokenElevated(t syscall.Token) (bool, error) {
	var v [4]byte
	var n uint32
	err := syscall.GetTokenInformation(t, tokenElevation, &v[0], uint32(len(v)), &n)
	return v != [4]byte{}, err
}

func (w windows) swap(text string) (s snapshot, ok bool, err error) {
	err = withClipboard(w.owner, func() error {
		if s.items, ok = readClipboard(); !ok {
			return nil
		}
		s.copy = ownCopies.Load()
		items := []clipItem{{cfUnicodeText, textBytes(text)}}
		for _, name := range privateFormats {
			n := utf16z(name)
			f, _, e := procRegisterClipboardFormat.Call(uintptr(unsafe.Pointer(&n[0])))
			if f == 0 {
				return winErr("RegisterClipboardFormat", e)
			}
			items = append(items, clipItem{uint32(f), make([]byte, 4)})
		}
		if err := writeClipboard(items); err != nil {
			return errors.Join(err, writeClipboard(s.items))
		}
		return nil
	})
	return s, ok, err
}

func (w windows) restore(s snapshot) error {
	return withClipboard(w.owner, func() error {
		// Panoyu değiştiren her uygulama önce boşaltır ve sahipliği alır. Sahip
		// değiştiyse içerik kullanıcının yeni kopyasıdır, dokunulmaz.
		owner, _, _ := procGetClipboardOwner.Call()
		if owner != w.owner || ownCopies.Load() != s.copy {
			return nil
		}
		return writeClipboard(s.items)
	})
}

func (windows) paste() error {
	_, err := sendKeys([]keyInput{
		{kind: inputKeyboard, vk: vkControl}, {kind: inputKeyboard, vk: vkV},
		{kind: inputKeyboard, vk: vkV, flags: keyUp}, {kind: inputKeyboard, vk: vkControl, flags: keyUp},
	})
	return err
}

func (windows) typeText(text string) error {
	var keys []keyInput
	for _, u := range utf16.Encode([]rune(text)) {
		keys = append(keys, keyInput{kind: inputKeyboard, scan: u, flags: keyUnicode},
			keyInput{kind: inputKeyboard, scan: u, flags: keyUnicode | keyUp})
	}
	n, err := sendKeys(keys)
	if err != nil && n > 0 {
		return fmt.Errorf("%w: %w", ErrPartial, err)
	}
	return err
}

// sendKeys hata dönerse n, Windows'un yine de kabul ettiği tuş olayı sayısıdır.
func sendKeys(keys []keyInput) (int, error) {
	n, _, err := procSendInput.Call(uintptr(len(keys)), uintptr(unsafe.Pointer(&keys[0])), unsafe.Sizeof(keys[0]))
	if int(n) == len(keys) {
		return int(n), nil
	}
	if n > 0 { // yarım kalan dizide Ctrl basılı kalmasın
		up := keyInput{kind: inputKeyboard, vk: vkControl, flags: keyUp}
		procSendInput.Call(1, uintptr(unsafe.Pointer(&up)), unsafe.Sizeof(up))
	}
	return int(n), winErr("SendInput", err)
}

// withClipboard panoyu açıp fn'i çalıştırır. Pano iş parçacığına bağlıdır.
func withClipboard(owner uintptr, fn func() error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var last error
	for range clipboardTries {
		r, _, err := procOpenClipboard.Call(owner)
		if r != 0 {
			defer procCloseClipboard.Call()
			return fn()
		}
		last = err
		time.Sleep(clipboardPeriod)
	}
	return winErr("OpenClipboard", last)
}

// readClipboard bütün biçimleri kopyalar; biri bile güvenle geri konamayacaksa
// false döner.
func readClipboard() ([]clipItem, bool) {
	var formats []uint32
	hasDIB := false
	for f := uintptr(0); ; {
		if f, _, _ = procEnumClipboardFormats.Call(f); f == 0 {
			break
		}
		formats = append(formats, uint32(f))
		hasDIB = hasDIB || f == 8 || f == 17
	}
	items, total := []clipItem{}, 0
	for _, f := range formats {
		if f == 2 || f == 9 { // CF_BITMAP, CF_PALETTE: Windows bunları DIB'den üretir
			if hasDIB {
				continue
			}
			return nil, false
		}
		if !memoryFormat(f, formatName(f)) {
			return nil, false
		}
		h, _, _ := procGetClipboardData.Call(uintptr(f))
		if h == 0 {
			return nil, false
		}
		size, _, _ := procGlobalSize.Call(h)
		if total += int(size); size == 0 || total > maxSnapshot {
			return nil, false
		}
		p, _, _ := procGlobalLock.Call(h)
		if p == 0 {
			return nil, false
		}
		data := make([]byte, size)
		copyFrom(data, p)
		procGlobalUnlock.Call(h)
		items = append(items, clipItem{f, data})
	}
	return items, true
}

// memoryFormat biçimin düz bellek olarak kopyalanabildiğidir. OLE panosu
// (Explorer dosyaları, Office) kaynağın canlı nesnesine bağlıdır, kopyalanamaz.
func memoryFormat(f uint32, name string) bool {
	switch f {
	case 1, 7, 8, 13, 15, 16, 17: // metinler, DIB, HDROP, LOCALE, DIBV5
		return true
	}
	return f >= 0xC000 && name != "" && name != "DataObject" && name != "Ole Private Data"
}

func formatName(f uint32) string {
	var buf [256]uint16
	n, _, _ := procGetClipboardFormatName.Call(uintptr(f), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf[:n])
}

func writeClipboard(items []clipItem) error {
	if r, _, err := procEmptyClipboard.Call(); r == 0 {
		return winErr("EmptyClipboard", err)
	}
	var errs error
	for _, it := range items {
		h, err := globalFrom(it.data)
		if err == nil {
			err = setData(it.format, h)
		}
		errs = errors.Join(errs, err)
	}
	return errs
}

// setData başarılı olursa belleğin sahibi Windows olur.
func setData(format uint32, h uintptr) error {
	if r, _, err := procSetClipboardData.Call(uintptr(format), h); r == 0 {
		procGlobalFree.Call(h)
		return winErr(fmt.Sprintf("SetClipboardData(%d)", format), err)
	}
	return nil
}

func globalFrom(data []byte) (uintptr, error) {
	h, _, err := procGlobalAlloc.Call(2 /* GMEM_MOVEABLE */, uintptr(len(data)))
	if h == 0 {
		return 0, winErr("GlobalAlloc", err)
	}
	p, _, err := procGlobalLock.Call(h)
	if p == 0 {
		procGlobalFree.Call(h)
		return 0, winErr("GlobalLock", err)
	}
	copyTo(p, data)
	procGlobalUnlock.Call(h)
	return h, nil
}

func textBytes(s string) []byte {
	u := utf16z(s)
	b := make([]byte, 0, len(u)*2)
	for _, c := range u {
		b = append(b, byte(c), byte(c>>8))
	}
	return b
}
