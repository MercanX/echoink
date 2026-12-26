package main

import (
	"errors"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

var (
	wtsapi32 = syscall.NewLazyDLL("wtsapi32.dll")

	procRegisterClassEx = user32.NewProc("RegisterClassExW")
	procDefWindowProc   = user32.NewProc("DefWindowProcW")
	procGetMessage      = user32.NewProc("GetMessageW")
	procDispatchMessage = user32.NewProc("DispatchMessageW")
	procPostMessage     = user32.NewProc("PostMessageW")
	procPostQuitMessage = user32.NewProc("PostQuitMessage")
	procGetModuleHandle = syscall.NewLazyDLL("kernel32.dll").NewProc("GetModuleHandleW")
	procWTSRegister     = wtsapi32.NewProc("WTSRegisterSessionNotification")
	procWTSUnregister   = wtsapi32.NewProc("WTSUnRegisterSessionNotification")
)

const (
	wmDestroy        = 0x0002
	wmClose          = 0x0010
	wmEndSession     = 0x0016
	wmPowerBroadcast = 0x0218
	wmSessionChange  = 0x02B1

	pbtSuspend = 4

	wtsConsoleDisconnect = 2 // hızlı kullanıcı değişimi
	wtsRemoteDisconnect  = 4
	wtsSessionLogoff     = 6
	wtsSessionLock       = 7
)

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

// sessionEnds iletinin kullanıcının bilgisayar başından ayrıldığını bildirip
// bildirmediğidir: kilit, kullanıcı değişimi, uzak kopma, oturum kapatma, uyku.
func sessionEnds(msg uint32, wp uintptr) bool {
	switch msg {
	case wmSessionChange:
		return wp == wtsSessionLock || wp == wtsConsoleDisconnect || wp == wtsRemoteDisconnect || wp == wtsSessionLogoff
	case wmPowerBroadcast:
		return wp == pbtSuspend
	case wmEndSession:
		return wp != 0
	}
	return false
}

// watchers pencere tanıtıcısından (uintptr) olay işlevine (func()) gider.
var watchers sync.Map

var sessionProc = syscall.NewCallback(func(hwnd, msg, wp, lp uintptr) uintptr {
	if sessionEnds(uint32(msg), wp) {
		if event, ok := watchers.Load(hwnd); ok {
			event.(func())()
		}
	}
	switch msg {
	case wmPowerBroadcast:
		return 1
	case wmDestroy:
		procWTSUnregister.Call(hwnd)
		procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProc.Call(hwnd, msg, wp, lp)
	return r
})

var sessionClass = sync.OnceValues(func() (*uint16, error) {
	name, err := syscall.UTF16PtrFromString("EchoinkCLISession")
	if err != nil {
		return nil, err
	}
	inst, _, _ := procGetModuleHandle.Call(0)
	wc := wndClassEx{proc: sessionProc, inst: inst, className: name}
	wc.size = uint32(unsafe.Sizeof(wc))
	if r, _, err := procRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return nil, err
	}
	return name, nil
})

// watchSession sessionEnds olaylarında event'i çağırır. Windows uykuya geçmeden
// event'in dönmesini kısa bir süre bekler. Hata yoksa stop çağrılmalıdır; stop,
// süren event bittikten sonra döner.
func watchSession(event func()) (stop func(), err error) {
	type opened struct {
		hwnd uintptr
		err  error
	}
	ready, done := make(chan opened, 1), make(chan struct{})
	go func() {
		defer close(done)
		// Pencere iletileri açan iş parçacığına gelir. Kilit bırakılmaz; iş parçacığı
		// kuyruğunda kalabilecek iletilerle birlikte burada biter.
		runtime.LockOSThread()
		hwnd, err := openSessionWindow()
		if err != nil {
			ready <- opened{err: err}
			return
		}
		watchers.Store(hwnd, event)
		defer watchers.Delete(hwnd)
		ready <- opened{hwnd: hwnd}
		var m message
		for {
			r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				return
			}
			procDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
		}
	}()
	w := <-ready
	if w.err != nil {
		<-done
		return nil, w.err
	}
	return func() {
		procPostMessage.Call(w.hwnd, wmClose, 0, 0)
		<-done
	}, nil
}

// openSessionWindow gizli bir üst düzey pencere açar; yalnız ileti alan
// (HWND_MESSAGE) pencereye uyku bildirimi gelmez.
func openSessionWindow() (uintptr, error) {
	if err := errors.Join(procWTSRegister.Find(), procWTSUnregister.Find()); err != nil {
		return 0, err
	}
	class, err := sessionClass()
	if err != nil {
		return 0, err
	}
	inst, _, _ := procGetModuleHandle.Call(0)
	hwnd, _, err := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 0, 0, 0, 0, inst, 0)
	if hwnd == 0 {
		return 0, err
	}
	if r, _, err := procWTSRegister.Call(hwnd, 0 /* NOTIFY_FOR_THIS_SESSION */); r == 0 {
		procDestroyWindow.Call(hwnd)
		return 0, err
	}
	return hwnd, nil
}
