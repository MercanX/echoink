package main

import (
	"runtime"
	"syscall"
	"unsafe"

	"echoink/internal/winint"
)

var (
	user32              = syscall.NewLazyDLL("user32.dll")
	procCreateWindowExW = user32.NewProc("CreateWindowExW")
	procDestroyWindow   = user32.NewProc("DestroyWindow")
)

// copyText metni panoya koyar. Pano bir sahip pencere ister; konsol programının
// penceresi olmadığından görünmeyen, yalnız ileti alan bir pencere açılır.
func copyText(text string) error {
	runtime.LockOSThread() // pencere, açıldığı iş parçacığına aittir
	defer runtime.UnlockOSThread()
	class, err := syscall.UTF16PtrFromString("STATIC")
	if err != nil {
		return err
	}
	const messageOnly = ^uintptr(2) // HWND_MESSAGE (-3)
	owner, _, err := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 0, 0, messageOnly, 0, 0, 0)
	if owner == 0 {
		return err
	}
	defer procDestroyWindow.Call(owner)
	return winint.CopyText(owner, text)
}
