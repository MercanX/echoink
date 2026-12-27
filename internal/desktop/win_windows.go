package desktop

import (
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	comctl32 = syscall.NewLazyDLL("comctl32.dll")
	comdlg32 = syscall.NewLazyDLL("comdlg32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")
	wtsapi32 = syscall.NewLazyDLL("wtsapi32.dll")

	procRegisterClassEx       = user32.NewProc("RegisterClassExW")
	procCreateWindowEx        = user32.NewProc("CreateWindowExW")
	procDefWindowProc         = user32.NewProc("DefWindowProcW")
	procDestroyWindow         = user32.NewProc("DestroyWindow")
	procShowWindow            = user32.NewProc("ShowWindow")
	procSetWindowPos          = user32.NewProc("SetWindowPos")
	procGetClientRect         = user32.NewProc("GetClientRect")
	procAdjustWindowRectEx    = user32.NewProc("AdjustWindowRectExForDpi")
	procSystemParametersInfo  = user32.NewProc("SystemParametersInfoW")
	procGetDpiForWindow       = user32.NewProc("GetDpiForWindow")
	procSetDpiContext         = user32.NewProc("SetProcessDpiAwarenessContext")
	procGetMessage            = user32.NewProc("GetMessageW")
	procTranslateMessage      = user32.NewProc("TranslateMessage")
	procDispatchMessage       = user32.NewProc("DispatchMessageW")
	procIsDialogMessage       = user32.NewProc("IsDialogMessageW")
	procPostMessage           = user32.NewProc("PostMessageW")
	procSendMessage           = user32.NewProc("SendMessageW")
	procPostQuitMessage       = user32.NewProc("PostQuitMessage")
	procSetFocus              = user32.NewProc("SetFocus")
	procGetFocus              = user32.NewProc("GetFocus")
	procGetNextDlgTabItem     = user32.NewProc("GetNextDlgTabItem")
	procEnableWindow          = user32.NewProc("EnableWindow")
	procIsWindowEnabled       = user32.NewProc("IsWindowEnabled")
	procIsWindowVisible       = user32.NewProc("IsWindowVisible")
	procSetForegroundWindow   = user32.NewProc("SetForegroundWindow")
	procSetTimer              = user32.NewProc("SetTimer")
	procKillTimer             = user32.NewProc("KillTimer")
	procInvalidateRect        = user32.NewProc("InvalidateRect")
	procMessageBox            = user32.NewProc("MessageBoxW")
	procLoadCursor            = user32.NewProc("LoadCursorW")
	procLoadIcon              = user32.NewProc("LoadIconW")
	procRegisterWindowMessage = user32.NewProc("RegisterWindowMessageW")
	procFindWindow            = user32.NewProc("FindWindowW")
	procGetKeyState           = user32.NewProc("GetKeyState")
	procGetModuleHandle       = kernel32.NewProc("GetModuleHandleW")
	procCreateMutex           = kernel32.NewProc("CreateMutexW")
	procGetSystemDirectory    = kernel32.NewProc("GetSystemDirectoryW")
	procCreateActCtx          = kernel32.NewProc("CreateActCtxW")
	procActivateActCtx        = kernel32.NewProc("ActivateActCtx")
	procRtlMoveMemory         = kernel32.NewProc("RtlMoveMemory")
	procCreateFont            = gdi32.NewProc("CreateFontW")
	procDeleteObject          = gdi32.NewProc("DeleteObject")
	procInitCommonControlsEx  = comctl32.NewProc("InitCommonControlsEx")
	procGetOpenFileName       = comdlg32.NewProc("GetOpenFileNameW")
	procGetSaveFileName       = comdlg32.NewProc("GetSaveFileNameW")
	procCoInitializeEx        = ole32.NewProc("CoInitializeEx")
	procIsIconic              = user32.NewProc("IsIconic")
	procWTSRegister           = wtsapi32.NewProc("WTSRegisterSessionNotification")
	procWTSUnregister         = wtsapi32.NewProc("WTSUnRegisterSessionNotification")
)

const (
	wmDestroy       = 0x0002
	wmSize          = 0x0005
	wmSetText       = 0x000C
	wmGetText       = 0x000D
	wmGetTextLength = 0x000E
	wmClose         = 0x0010
	wmEndSession    = 0x0016
	wmGetMinMaxInfo = 0x0024
	wmSetFont       = 0x0030
	wmNotify        = 0x004E
	wmKeyDown       = 0x0100
	wmCommand       = 0x0111
	wmTimer         = 0x0113
	wmHotkey        = 0x0312
	wmDpiChanged    = 0x02E0
	wmApp           = 0x8000
	wmRun           = wmApp + 1 // başka goroutine'in arayüz işi
	wmTray          = wmApp + 2

	wmPowerBroadcast = 0x0218
	wmSessionChange  = 0x02B1 // WM_WTSSESSION_CHANGE
	pbtSuspend       = 4

	wtsConsoleDisconnect = 2 // kullanıcı değiştirme
	wtsRemoteDisconnect  = 4
	wtsSessionLogoff     = 6
	wtsSessionLock       = 7

	wmLButtonUp = 0x0202
	wmRButtonUp = 0x0205

	wsChild       = 0x40000000
	wsVisible     = 0x10000000
	wsPopup       = 0x80000000
	wsBorder      = 0x00800000
	wsVScroll     = 0x00200000
	wsTabStop     = 0x00010000
	wsOverlapped  = 0x00CF0000 // WS_OVERLAPPEDWINDOW
	wsClip        = 0x02000000 // WS_CLIPCHILDREN
	exClientEdge  = 0x200
	exControlPar  = 0x10000
	exNoActivate  = 0x08000088 // NOACTIVATE | TOOLWINDOW | TOPMOST
	swpNoZOrder   = 0x4
	swpNoActivate = 0x10
	swpNoMoveSize = 0x3

	vkTab, vkEscape, vkCtrl, vkShift = 0x09, 0x1B, 0x11, 0x10
)

type wndClassEx struct {
	size, style                uint32
	proc                       uintptr
	clsExtra, wndExtra         int32
	inst, icon, cursor, brush  uintptr
	menuName, className        *uint16
	iconSm                     uintptr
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

type openFileName struct {
	size                    uint32
	owner, inst             uintptr
	filter, customFilter    *uint16
	maxCustom, filterIndex  uint32
	file                    *uint16
	maxFile                 uint32
	fileTitle               *uint16
	maxFileTitle            uint32
	initialDir, title       *uint16
	flags                   uint32
	fileOffset, extOffset   uint16
	defExt                  *uint16
	custData, hook          uintptr
	template                *uint16
	reserved                uintptr
	reservedDW, flagsEx     uint32
}

type actCtx struct {
	size, flags      uint32
	source           *uint16
	arch, lang       uint16
	assemblyDir      *uint16
	resource         uintptr
	appName          *uint16
	module           uintptr
}

func wide(s string) *uint16 {
	u := append(utf16.Encode([]rune(strings.ReplaceAll(s, "\x00", ""))), 0)
	return &u[0]
}

func send(h uintptr, msg uint32, wp, lp uintptr) uintptr {
	r, _, _ := procSendMessage.Call(h, uintptr(msg), wp, lp)
	return r
}

func sendText(h uintptr, msg uint32, wp uintptr, s string) uintptr {
	p := wide(s)
	r, _, _ := procSendMessage.Call(h, uintptr(msg), wp, uintptr(unsafe.Pointer(p)))
	return r
}

func setText(h uintptr, s string) {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")
	sendText(h, wmSetText, 0, s)
}

func getText(h uintptr) string {
	buf := make([]uint16, send(h, wmGetTextLength, 0, 0)+1)
	n, _, _ := procSendMessage.Call(h, wmGetText, uintptr(len(buf)), uintptr(unsafe.Pointer(&buf[0])))
	return strings.ReplaceAll(syscall.UTF16ToString(buf[:n]), "\r\n", "\n")
}

func createWindow(ex uint32, class, text string, style uint32, x, y, w, h int, parent, id uintptr) (uintptr, error) {
	inst, _, _ := procGetModuleHandle.Call(0)
	c, t := wide(class), wide(text)
	r, _, err := procCreateWindowEx.Call(uintptr(ex), uintptr(unsafe.Pointer(c)), uintptr(unsafe.Pointer(t)), uintptr(style),
		uintptr(x), uintptr(y), uintptr(w), uintptr(h), parent, id, inst, 0)
	if r == 0 {
		return 0, err
	}
	return r, nil
}

func showCmd(on bool) uintptr {
	if on {
		return 8 // SW_SHOWNA: etkin pencereyi değiştirmez
	}
	return 0 // SW_HIDE
}

// showWindow pencere içindeki denetimler içindir; ana pencere ve gösterge
// ui.showTop kullanır.
func showWindow(h uintptr, on bool) { procShowWindow.Call(h, showCmd(on)) }

// registerSession pencereye kendi oturumunun kilit ve kopma iletilerini getirir.
func registerSession(hwnd uintptr) error {
	if err := procWTSRegister.Find(); err != nil {
		return err
	}
	if r, _, err := procWTSRegister.Call(hwnd, 0 /* NOTIFY_FOR_THIS_SESSION */); r == 0 {
		return err
	}
	return nil
}

func messageBox(owner uintptr, title, text string, flags uintptr) uintptr {
	r, _, _ := procMessageBox.Call(owner, uintptr(unsafe.Pointer(wide(text))), uintptr(unsafe.Pointer(wide(title))), flags)
	return r
}

// themeControls düğmelere Windows'un güncel görünümünü verir. Exe'ye
// yalnız simge gömülür, bildirim (manifest) gömülmez; shell32'nin hazır
// bildirimi kullanılır. Başarısız olursa yalnız klasik görünüm kalır.
func themeControls() {
	var dir [260]uint16
	n, _, _ := procGetSystemDirectory.Call(uintptr(unsafe.Pointer(&dir[0])), uintptr(len(dir)))
	if n == 0 || int(n) >= len(dir) {
		return
	}
	c := actCtx{flags: 0x4 | 0x8, source: wide("shell32.dll"), assemblyDir: &dir[0], resource: 124}
	c.size = uint32(unsafe.Sizeof(c))
	h, _, _ := procCreateActCtx.Call(uintptr(unsafe.Pointer(&c)))
	if h == ^uintptr(0) {
		return
	}
	var cookie uintptr
	procActivateActCtx.Call(h, uintptr(unsafe.Pointer(&cookie)))
}

// chooseFile dosya penceresini açar; vazgeçilirse boş döner.
func chooseFile(owner uintptr, save bool, ext, name string) string {
	buf := make([]uint16, 32768)
	copy(buf, utf16.Encode([]rune(name)))
	filter := append(utf16.Encode([]rune("*."+ext+"\x00*."+ext+"\x00")), 0)
	o := openFileName{owner: owner, filter: &filter[0], file: &buf[0], maxFile: uint32(len(buf)), defExt: wide(ext)}
	o.size = uint32(unsafe.Sizeof(o))
	o.flags = 0x80000 | 0x8 | 0x800 | 0x4 // EXPLORER, NOCHANGEDIR, PATHMUSTEXIST, HIDEREADONLY
	proc := procGetOpenFileName
	if save {
		proc = procGetSaveFileName
		o.flags |= 0x2 // OVERWRITEPROMPT
	} else {
		o.flags |= 0x1000 // FILEMUSTEXIST
	}
	if r, _, _ := proc.Call(uintptr(unsafe.Pointer(&o))); r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}
