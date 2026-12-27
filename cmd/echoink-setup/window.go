package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	comctl32 = syscall.NewLazyDLL("comctl32.dll")

	procRegisterClassEx      = user32.NewProc("RegisterClassExW")
	procCreateWindowEx       = user32.NewProc("CreateWindowExW")
	procDefWindowProc        = user32.NewProc("DefWindowProcW")
	procDestroyWindow        = user32.NewProc("DestroyWindow")
	procShowWindow           = user32.NewProc("ShowWindow")
	procAdjustWindowRectEx   = user32.NewProc("AdjustWindowRectEx")
	procSystemParametersInfo = user32.NewProc("SystemParametersInfoW")
	procGetDpiForSystem      = user32.NewProc("GetDpiForSystem")
	procGetMessage           = user32.NewProc("GetMessageW")
	procTranslateMessage     = user32.NewProc("TranslateMessage")
	procDispatchMessage      = user32.NewProc("DispatchMessageW")
	procIsDialogMessage      = user32.NewProc("IsDialogMessageW")
	procPostMessage          = user32.NewProc("PostMessageW")
	procSendMessage          = user32.NewProc("SendMessageW")
	procPostQuitMessage      = user32.NewProc("PostQuitMessage")
	procSetFocus             = user32.NewProc("SetFocus")
	procEnableWindow         = user32.NewProc("EnableWindow")
	procSetWindowLongPtr     = user32.NewProc("SetWindowLongPtrW")
	procMessageBox           = user32.NewProc("MessageBoxW")
	procLoadCursor           = user32.NewProc("LoadCursorW")
	procLoadIcon             = user32.NewProc("LoadIconW")
	procGetModuleHandle      = kernel32.NewProc("GetModuleHandleW")
	procCreateMutex          = kernel32.NewProc("CreateMutexW")
	procGetSystemDirectory   = kernel32.NewProc("GetSystemDirectoryW")
	procCreateFont           = gdi32.NewProc("CreateFontW")
	procInitCommonControlsEx = comctl32.NewProc("InitCommonControlsEx")
)

const (
	wmDestroy = 0x0002
	wmClose   = 0x0010
	wmSetFont = 0x0030
	wmCommand = 0x0111
	wmRun     = 0x8001 // başka goroutine'in arayüz işi

	bmGetCheck, bmSetCheck                       = 0xF0, 0xF1
	pbmSetPos, pbmSetMarquee                     = 0x402, 0x40A
	wsChild, wsVisible, wsTabStop         uint32 = 0x40000000, 0x10000000, 0x10000
	windowStyle                           uint32 = 0x00CA0000 // başlık, sistem menüsü, küçültme
	ssNoPrefix, bsDefPush, bsAutoCheckBox uint32 = 0x80, 0x1, 0x3
)

// Denetim kimlikleri. 1 ve 2, Enter ve Esc'nin Windows'taki karşılıklarıdır.
const (
	idInstall = 1 + iota
	idCancel
	idIntro
	idDictation
	idDictationDetail
	idSpeech
	idSpeechDetail
	idBar
	idStatus
	idLicenses
	idLog
	idCount
)

const winWidth, winHeight = 560, 410 // %100 ölçekte iç alan

type wndClassEx struct {
	size, style               uint32
	proc                      uintptr
	clsExtra, wndExtra        int32
	inst, icon, cursor, brush uintptr
	menuName, className       *uint16
	iconSm                    uintptr
}

type message struct {
	hwnd           uintptr
	id             uint32
	wparam, lparam uintptr
	time           uint32
	x, y           int32
	_              uint32
}

type winRect struct{ left, top, right, bottom int32 }

type state int

const (
	idle state = iota
	running
	finished
)

// setup tek pencerenin durumudur; alanlarına yalnız arayüz iş parçacığı dokunur.
type setup struct {
	options options
	t       map[string]string
	logPath string
	temp    string // lisans metninin geçici klasörü

	// Testte gerçek kurulum yapmamak ve pencere veya program açmamak için değiştirilir.
	install func(context.Context, options, func(step)) failure
	ask     func(text string) bool
	launch  func(path string, args ...string) error
	license func() (string, error)

	hwnd    uintptr
	ctl     [idCount]uintptr
	state   state
	stop    context.CancelFunc
	marquee bool

	stopping, closing bool // kurulum durduruluyor; durunca pencere de kapanır

	mu    sync.Mutex
	queue []func()
}

func newSetup(in *installer, o options, t map[string]string, logPath string) *setup {
	s := &setup{options: o, t: t, logPath: logPath, install: in.run}
	s.ask = func(text string) bool { return messageBox(s.hwnd, t["title"], text, 0x4|0x30|0x100) == 6 }
	s.launch = func(path string, args ...string) error {
		cmd := exec.Command(path, args...)
		cmd.Dir = filepath.Dir(path)
		if err := cmd.Start(); err != nil {
			return err
		}
		return cmd.Process.Release()
	}
	s.license = func() (string, error) { return licenseText(in.payload) }
	return s
}

// active pencere yordamının ulaştığı tek penceredir.
var active *setup

var wndProc = syscall.NewCallback(func(hwnd, msg, wp, lp uintptr) uintptr {
	if s := active; s != nil && s.hwnd == hwnd {
		switch msg {
		case wmRun:
			s.drain()
			return 0
		case wmCommand:
			if wp>>16 == 0 { // BN_CLICKED; Enter ve Esc de böyle gelir
				s.command(int(wp & 0xFFFF))
			}
			return 0
		case wmClose:
			s.close(true)
			return 0
		case wmDestroy:
			procPostQuitMessage.Call(0)
			return 0
		}
	}
	r, _, _ := procDefWindowProc.Call(hwnd, msg, wp, lp)
	return r
})

// create pencereyi gizli kurar.
func (s *setup) create() error {
	icc := [2]uint32{8, 0x20 | 0x4000} // ilerleme çubuğu, standart denetimler
	procInitCommonControlsEx.Call(uintptr(unsafe.Pointer(&icc)))
	inst, _, _ := procGetModuleHandle.Call(0)
	icon, _, _ := procLoadIcon.Call(inst, 1)
	cursor, _, _ := procLoadCursor.Call(0, 32512)
	class := wndClassEx{proc: wndProc, inst: inst, icon: icon, cursor: cursor, brush: 16, className: utf16ptr("EchoinkSetup")}
	class.size = uint32(unsafe.Sizeof(class))
	procRegisterClassEx.Call(uintptr(unsafe.Pointer(&class))) // ikinci kayıt başarısız olur, sınıf kalır

	dpi, _, _ := procGetDpiForSystem.Call()
	px := func(n int) int { return n * int(dpi) / 96 }
	r := winRect{right: int32(px(winWidth)), bottom: int32(px(winHeight))}
	procAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&r)), uintptr(windowStyle), 0, 0)
	w, h := int(r.right-r.left), int(r.bottom-r.top)
	var work winRect
	procSystemParametersInfo.Call(0x30, 0, uintptr(unsafe.Pointer(&work)), 0) // SPI_GETWORKAREA
	x, y := int(work.left)+max(0, (int(work.right-work.left)-w)/2), int(work.top)+max(0, (int(work.bottom-work.top)-h)/2)
	var err error
	if s.hwnd, err = createWindow("EchoinkSetup", s.t["title"], windowStyle, x, y, w, h, 0, 0); err != nil {
		return err
	}
	active = s
	face := utf16ptr("Segoe UI")
	font, _, _ := procCreateFont.Call(uintptr(-px(14)), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(face)))

	for _, c := range []struct {
		id         int
		class      string
		text       string
		style      uint32
		x, y, w, h int
	}{
		{idIntro, "STATIC", "intro", ssNoPrefix, 20, 16, 520, 58},
		{idDictation, "BUTTON", "dictation", wsTabStop | bsAutoCheckBox, 20, 84, 520, 22},
		{idDictationDetail, "STATIC", "dictation.detail", ssNoPrefix, 38, 107, 502, 20},
		{idSpeech, "BUTTON", "speech", wsTabStop | bsAutoCheckBox, 20, 138, 520, 22},
		{idSpeechDetail, "STATIC", "speech.detail", ssNoPrefix, 38, 161, 502, 98},
		{idBar, "msctls_progress32", "", 0, 20, 272, 520, 14},
		{idStatus, "STATIC", "ready", ssNoPrefix, 20, 294, 520, 62},
		{idLicenses, "BUTTON", "licenses", wsTabStop, 20, 366, 154, 30},
		{idLog, "BUTTON", "log", wsTabStop, 180, 366, 160, 30},
		{idInstall, "BUTTON", "install", wsTabStop | bsDefPush, 354, 366, 104, 30},
		{idCancel, "BUTTON", "cancel", wsTabStop, 464, 366, 76, 30},
	} {
		if s.ctl[c.id], err = createWindow(c.class, s.t[c.text], wsChild|wsVisible|c.style, px(c.x), px(c.y), px(c.w), px(c.h), s.hwnd, uintptr(c.id)); err != nil {
			return err
		}
		send(s.ctl[c.id], wmSetFont, font, 0)
	}
	s.visible(idLog, false) // yalnız hatada görünür
	send(s.ctl[idDictation], bmSetCheck, 1, 0)
	return nil
}

// runWindow pencereyi gösterir ve kapanana kadar iletileri işler.
func runWindow(s *setup) error {
	runtime.LockOSThread()
	if err := s.create(); err != nil {
		return err
	}
	defer func() {
		if s.temp != "" {
			_ = os.RemoveAll(s.temp)
		}
	}()
	procShowWindow.Call(s.hwnd, 1)
	procSetFocus.Call(s.ctl[idInstall])
	var m message
	for {
		r, _, err := procGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if r == 0 {
			return nil
		}
		if int32(r) == -1 {
			return err
		}
		if ok, _, _ := procIsDialogMessage.Call(s.hwnd, uintptr(unsafe.Pointer(&m))); ok != 0 {
			continue
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// post işi arayüz iş parçacığına bırakır.
func (s *setup) post(f func()) {
	s.mu.Lock()
	s.queue = append(s.queue, f)
	s.mu.Unlock()
	procPostMessage.Call(s.hwnd, wmRun, 0, 0)
}

func (s *setup) drain() {
	s.mu.Lock()
	list := s.queue
	s.queue = nil
	s.mu.Unlock()
	for _, f := range list {
		f()
	}
}

func (s *setup) command(id int) {
	switch id {
	case idInstall:
		if s.state == finished {
			s.open()
		} else if s.state == idle {
			s.begin()
		}
	case idCancel:
		s.close(false)
	case idLicenses:
		s.showLicenses()
	case idLog:
		s.notepad(s.logPath)
	}
}

// close kurulum sürerken önce sorar. exit ise pencere de, alt süreçler kapandıktan
// sonra kapanır.
func (s *setup) close(exit bool) {
	if s.state != running {
		procDestroyWindow.Call(s.hwnd)
		return
	}
	if s.stopping {
		s.closing = s.closing || exit
		return
	}
	if !s.ask(s.t["confirm"]) || s.state != running { // soru açıkken bitmiş olabilir
		return
	}
	s.stopping, s.closing = true, exit
	s.status(s.t["canceling"])
	s.enable(idCancel, false)
	s.stop()
}

func (s *setup) begin() {
	o := s.options
	o.dictation = send(s.ctl[idDictation], bmGetCheck, 0, 0) == 1
	o.speech = send(s.ctl[idSpeech], bmGetCheck, 0, 0) == 1
	if !o.dictation && !o.speech {
		s.status(s.t["choose"])
		return
	}
	s.state = running
	ctx, stop := context.WithCancel(context.Background())
	s.stop = stop
	for _, id := range []int{idInstall, idDictation, idSpeech} {
		s.enable(id, false)
	}
	setText(s.ctl[idCancel], s.t["cancel"])
	procSetFocus.Call(s.ctl[idCancel])
	s.visible(idLog, false)
	s.progress(-1)
	go func() {
		res := s.install(ctx, o, func(p step) {
			s.post(func() {
				if ctx.Err() == nil && s.state == running {
					s.show(p)
				}
			})
		})
		s.post(func() { stop(); s.end(res) })
	}()
}

func (s *setup) show(p step) {
	text := s.t["prepare"]
	if p.phase != "prepare" {
		text = s.t["phase."+p.phase]
	}
	if p.file != "" {
		text = fmt.Sprintf(s.t["download"], text, p.file, p.percent)
	}
	s.status(text)
	s.progress(p.percent)
}

func (s *setup) end(res failure) {
	s.state, s.stopping = idle, false
	s.enable(idCancel, true)
	s.enable(idInstall, true)
	setText(s.ctl[idCancel], s.t["close"])
	if res == "" {
		s.state = finished
		s.progress(100)
		s.status(s.t["done"])
		setText(s.ctl[idInstall], s.t["open"])
	} else {
		s.progress(0)
		s.enable(idDictation, true)
		s.enable(idSpeech, true)
		s.status(s.t["fail."+string(res)])
		s.visible(idLog, res != failCanceled)
	}
	if s.closing {
		procDestroyWindow.Call(s.hwnd)
		return
	}
	procSetFocus.Call(s.ctl[idInstall])
}

func (s *setup) open() {
	if s.launch(filepath.Join(s.options.dir, "echoink-desktop.exe")) != nil {
		s.status(s.t["open.failed"])
		return
	}
	procDestroyWindow.Call(s.hwnd)
}

// showLicenses paketteki lisans metinlerini Not Defteri'nde açar.
func (s *setup) showLicenses() {
	text, err := s.license()
	if err == nil && s.temp == "" {
		s.temp, err = os.MkdirTemp("", "echoink-setup-")
	}
	if err != nil {
		s.status(s.t["file.failed"])
		return
	}
	path := filepath.Join(s.temp, "echoink-licenses.txt")
	if err := os.WriteFile(path, []byte("\ufeff"+text), 0o600); err != nil {
		s.status(s.t["file.failed"])
		return
	}
	s.notepad(path)
}

func (s *setup) notepad(path string) {
	if s.launch(system("notepad.exe"), path) != nil {
		s.status(s.t["file.failed"])
	}
}

func (s *setup) status(text string) { setText(s.ctl[idStatus], text) }

func (s *setup) enable(id int, on bool) {
	var v uintptr
	if on {
		v = 1
	}
	procEnableWindow.Call(s.ctl[id], v)
}

func (s *setup) visible(id int, on bool) {
	var v uintptr
	if on {
		v = 8 // SW_SHOWNA
	}
	procShowWindow.Call(s.ctl[id], v)
}

// progress yüzdeyi gösterir; -1 ise çubuk süre bilinmediğini belli edecek biçimde akar.
func (s *setup) progress(percent int) {
	bar := s.ctl[idBar]
	if on := percent < 0; on != s.marquee {
		s.marquee = on
		style, run := wsChild|wsVisible, uintptr(0)
		if on {
			style, run = style|0x8, 1 // PBS_MARQUEE
		}
		procSetWindowLongPtr.Call(bar, ^uintptr(15), uintptr(style)) // GWL_STYLE
		send(bar, pbmSetMarquee, run, 0)
	}
	if percent >= 0 {
		send(bar, pbmSetPos, uintptr(percent), 0)
	}
}

func utf16ptr(s string) *uint16 {
	u := append(utf16.Encode([]rune(strings.ReplaceAll(s, "\x00", ""))), 0)
	return &u[0]
}

func send(h uintptr, msg uint32, wp, lp uintptr) uintptr {
	r, _, _ := procSendMessage.Call(h, uintptr(msg), wp, lp)
	return r
}

func setText(h uintptr, text string) {
	p := utf16ptr(text)
	procSendMessage.Call(h, 0x000C /* WM_SETTEXT */, 0, uintptr(unsafe.Pointer(p)))
}

func createWindow(class, text string, style uint32, x, y, w, h int, parent, id uintptr) (uintptr, error) {
	inst, _, _ := procGetModuleHandle.Call(0)
	c, t := utf16ptr(class), utf16ptr(text)
	r, _, err := procCreateWindowEx.Call(0, uintptr(unsafe.Pointer(c)), uintptr(unsafe.Pointer(t)), uintptr(style),
		uintptr(x), uintptr(y), uintptr(w), uintptr(h), parent, id, inst, 0)
	if r == 0 {
		return 0, err
	}
	return r, nil
}

func messageBox(owner uintptr, title, text string, flags uintptr) uintptr {
	p, t := utf16ptr(text), utf16ptr(title)
	r, _, _ := procMessageBox.Call(owner, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(t)), flags)
	return r
}

// system Windows'un sistem klasöründeki dosyanın tam yoludur; PATH kullanılmaz.
func system(name string) string {
	var dir [260]uint16
	procGetSystemDirectory.Call(uintptr(unsafe.Pointer(&dir[0])), uintptr(len(dir)))
	return filepath.Join(syscall.UTF16ToString(dir[:]), name)
}
