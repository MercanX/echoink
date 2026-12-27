package winint

import (
	"syscall"
	"unsafe"
)

var (
	procShellNotifyIcon     = shell32.NewProc("Shell_NotifyIconW")
	procLoadIcon            = user32.NewProc("LoadIconW")
	procCreatePopupMenu     = user32.NewProc("CreatePopupMenu")
	procAppendMenu          = user32.NewProc("AppendMenuW")
	procTrackPopupMenu      = user32.NewProc("TrackPopupMenu")
	procDestroyMenu         = user32.NewProc("DestroyMenu")
	procGetCursorPos        = user32.NewProc("GetCursorPos")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	procPostMessage         = user32.NewProc("PostMessageW")
)

// Icon tepside gösterilen durumdur. Değeri, uygulamanın kendi simgesi
// yüklenemezse kullanılan hazır Windows simgesidir.
type Icon uintptr

const (
	IconIdle      Icon = 32512 // IDI_APPLICATION
	IconRecording Icon = 32513 // IDI_ERROR: kırmızı
	IconWorking   Icon = 32516 // IDI_INFORMATION
)

const (
	nimAdd, nimModify, nimDelete = 0, 1, 2
	nifMessage, nifIcon, nifTip  = 1, 2, 4
	nifInfo                      = 0x10
)

type notifyIconData struct {
	size            uint32
	hwnd            uintptr
	id, flags, msg  uint32
	icon            uintptr
	tip             [128]uint16
	state, mask     uint32
	info            [256]uint16
	version         uint32
	infoTitle       [64]uint16
	infoFlags       uint32
	guid            [16]byte
	balloonIconHand uintptr
}

// Tray sistem tepsisindeki simgedir. Pencerenin iş parçacığından kullanılır.
type Tray struct {
	Window  uintptr
	Message uint32           // fare olayları pencereye bu iletiyle gelir
	Icons   map[Icon]uintptr // durumların simge tutamaçları; çağıranındır
	icon    Icon
	tip     string
}

func (t *Tray) call(op uintptr, d notifyIconData) error {
	d.size, d.hwnd, d.id = uint32(unsafe.Sizeof(d)), t.Window, 1
	if r, _, err := procShellNotifyIcon.Call(op, uintptr(unsafe.Pointer(&d))); r == 0 {
		return winErr("Shell_NotifyIcon", err)
	}
	return nil
}

func (t *Tray) data() notifyIconData {
	h := t.Icons[t.icon]
	if h == 0 {
		h, _, _ = procLoadIcon.Call(0, uintptr(t.icon))
	}
	d := notifyIconData{flags: nifMessage | nifIcon | nifTip, msg: t.Message, icon: h}
	fill(d.tip[:], t.tip)
	return d
}

// Add simgeyi ekler; Explorer yeniden başlayınca da çağrılır.
func (t *Tray) Add(icon Icon, tip string) error {
	t.icon, t.tip = icon, tip
	return t.call(nimAdd, t.data())
}

// Set simgeyi ve üzerine gelince görünen yazıyı değiştirir.
func (t *Tray) Set(icon Icon, tip string) error {
	t.icon, t.tip = icon, tip
	return t.call(nimModify, t.data())
}

// Notify bildirim gösterir. Windows bildirimleri saklayabildiği için transkript
// verilmemelidir.
func (t *Tray) Notify(title, text string) error {
	d := notifyIconData{flags: nifInfo}
	fill(d.infoTitle[:], title)
	fill(d.info[:], text)
	return t.call(nimModify, d)
}

// Remove simgeyi kaldırır.
func (t *Tray) Remove() { _ = t.call(nimDelete, notifyIconData{}) }

func fill(dst []uint16, s string) {
	u := utf16z(s)
	copy(dst[:len(dst)-1], u)
}

// MenuItem tepsi menüsünün satırıdır; Text boşsa ayırıcıdır.
type MenuItem struct {
	ID       int
	Text     string
	Disabled bool
}

// ShowMenu menüyü imlecin yanında açar ve seçilen kimliği, seçim yoksa 0 döndürür.
func ShowMenu(hwnd uintptr, items []MenuItem) int {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return 0
	}
	defer procDestroyMenu.Call(menu)
	for _, it := range items {
		if it.Text == "" {
			procAppendMenu.Call(menu, 0x800 /* MF_SEPARATOR */, 0, 0)
			continue
		}
		flags := uintptr(0)
		if it.Disabled {
			flags = 1 // MF_GRAYED
		}
		text := utf16z(it.Text)
		procAppendMenu.Call(menu, flags, uintptr(it.ID), uintptr(unsafe.Pointer(&text[0])))
	}
	var pt [2]int32
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	// Pencere öne alınmazsa menü dışarı tıklanınca kapanmaz (belgelenmiş davranış).
	procSetForegroundWindow.Call(hwnd)
	id, _, _ := procTrackPopupMenu.Call(menu, 0x102 /* TPM_RETURNCMD|TPM_RIGHTBUTTON */, uintptr(pt[0]), uintptr(pt[1]), 0, hwnd, 0)
	procPostMessage.Call(hwnd, 0, 0, 0)
	return int(id)
}

var (
	procRegSetKeyValue    = advapi32.NewProc("RegSetKeyValueW")
	procRegDeleteKeyValue = advapi32.NewProc("RegDeleteKeyValueW")
	procRegGetValue       = advapi32.NewProc("RegGetValueW")
)

const (
	hkcu         = uintptr(syscall.HKEY_CURRENT_USER)
	runKey       = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValue     = "Echoink"
	regSZ        = 1
	rrfString    = 2
	errNotFound  = 2
	autostartArg = "--tray"
)

func autostartCommand(exe string) string { return `"` + exe + `" ` + autostartArg }

// AutostartEnabled bu kullanıcı için açılış kaydının bulunduğudur.
func AutostartEnabled() bool {
	key, val := utf16z(runKey), utf16z(runValue)
	r, _, _ := procRegGetValue.Call(hkcu, uintptr(unsafe.Pointer(&key[0])), uintptr(unsafe.Pointer(&val[0])), rrfString, 0, 0, 0)
	return r == 0
}

// SetAutostart açılış kaydını yalnız bu kullanıcı için yazar veya siler.
func SetAutostart(on bool, exe string) error {
	key, val := utf16z(runKey), utf16z(runValue)
	if !on {
		r, _, _ := procRegDeleteKeyValue.Call(hkcu, uintptr(unsafe.Pointer(&key[0])), uintptr(unsafe.Pointer(&val[0])))
		if r != 0 && r != errNotFound {
			return winErr("RegDeleteKeyValue", syscall.Errno(r))
		}
		return nil
	}
	data := utf16z(autostartCommand(exe))
	r, _, _ := procRegSetKeyValue.Call(hkcu, uintptr(unsafe.Pointer(&key[0])), uintptr(unsafe.Pointer(&val[0])),
		regSZ, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)*2))
	if r != 0 {
		return winErr("RegSetKeyValue", syscall.Errno(r))
	}
	return nil
}
