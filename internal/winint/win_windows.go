package winint

import (
	"errors"
	"fmt"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")

	procRegisterHotKey   = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey = user32.NewProc("UnregisterHotKey")
	procGetAsyncKeyState = user32.NewProc("GetAsyncKeyState")
	procRtlMoveMemory    = kernel32.NewProc("RtlMoveMemory")
)

const (
	modNoRepeat        = 0x4000 // tuş basılı kaldıkça yeniden tetiklenmez
	errHotkeyInUse     = syscall.Errno(1409)
	hotkeyID           = 1
	vkShift, vkControl = 0x10, 0x11
	vkMenu             = 0x12
	vkLWin, vkRWin     = 0x5B, 0x5C
)

// utf16z sıfırla biten UTF-16 metindir; metindeki sıfır karakterleri atılır.
func utf16z(s string) []uint16 {
	return append(utf16.Encode([]rune(strings.ReplaceAll(s, "\x00", ""))), 0)
}

func winErr(name string, err error) error {
	if errno, ok := err.(syscall.Errno); ok && errno == 0 {
		return fmt.Errorf("%s başarısız", name)
	}
	return fmt.Errorf("%s: %w", name, err)
}

// RegisterHotkey kısayolu hwnd'ye bağlar; pencerenin iş parçacığından çağrılır.
// Kısayola basılınca pencereye WM_HOTKEY gelir.
func RegisterHotkey(hwnd uintptr, h Hotkey) error {
	r, _, err := procRegisterHotKey.Call(hwnd, hotkeyID, uintptr(h.Mods|modNoRepeat), uintptr(h.Key))
	if r != 0 {
		return nil
	}
	if errors.Is(err, errHotkeyInUse) {
		return ErrHotkeyTaken
	}
	return winErr("RegisterHotKey", err)
}

// UnregisterHotkey kısayolu bırakır.
func UnregisterHotkey(hwnd uintptr) { procUnregisterHotKey.Call(hwnd, hotkeyID) }

// KeyDown tuşun şu anda basılı olup olmadığıdır.
func KeyDown(vk uint32) bool {
	r, _, _ := procGetAsyncKeyState.Call(uintptr(vk))
	return r&0x8000 != 0
}

// copyFrom Windows'un verdiği adresten dst'ye kopyalar.
func copyFrom(dst []byte, src uintptr) {
	if len(dst) > 0 {
		procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&dst[0])), src, uintptr(len(dst)))
	}
}

func copyTo(dst uintptr, src []byte) {
	if len(src) > 0 {
		procRtlMoveMemory.Call(dst, uintptr(unsafe.Pointer(&src[0])), uintptr(len(src)))
	}
}
