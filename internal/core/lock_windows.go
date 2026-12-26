package core

import (
	"errors"
	"os"
	"syscall"
	"time"
)

const (
	accessDelete          = 0x00010000
	fileFlagDeleteOnClose = 0x04000000
	errSharingViolation   = syscall.Errno(32)
)

// busy dosyanın o anda başka bir işlemce kullanıldığını gösteren hatadır.
func busy(err error) bool {
	return errors.Is(err, errSharingViolation) || errors.Is(err, syscall.ERROR_ACCESS_DENIED)
}

// LockFile aynı dosyayı değiştiren süreçleri sıraya koyar: path paylaşımsız
// açılır, kilit başkasındaysa en çok wait kadar beklenir. Süreç ölürse kilidi ve
// dosyayı işletim sistemi kaldırır. Klasör var olmalıdır.
func LockFile(path string, wait time.Duration) (unlock func(), err error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, Errorf(KindInternal, "kilit yolu geçersiz: %w", err)
	}
	for end := time.Now().Add(wait); ; time.Sleep(20 * time.Millisecond) {
		h, err := syscall.CreateFile(name, syscall.GENERIC_WRITE|accessDelete, 0, nil,
			syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL|fileFlagDeleteOnClose, 0)
		if err == nil {
			return func() { _ = syscall.CloseHandle(h) }, nil
		}
		if !busy(err) {
			return nil, Errorf(KindInternal, "kilit alınamadı: %w", err)
		}
		if !time.Now().Before(end) {
			return nil, Errorf(KindTimeout, "dosya başka bir Echoink işlemince kullanılıyor; yeniden deneyin: %w", err)
		}
	}
}

// Rename dosyayı o anda okuyan başka bir işlem varsa kısa süre yeniden dener.
func Rename(from, to string) error {
	return retryBusy(func() error { return os.Rename(from, to) })
}

// ReadFile dosya o anda WriteFileAtomic ile değiştiriliyorsa kısa süre yeniden dener.
func ReadFile(path string) (data []byte, err error) {
	err = retryBusy(func() error { data, err = os.ReadFile(path); return err })
	return data, err
}

func retryBusy(fn func() error) error {
	for try := 0; ; try++ {
		err := fn()
		if err == nil || try == 20 || !busy(err) {
			return err
		}
		time.Sleep(10 * time.Millisecond)
	}
}
