package audio

import (
	"context"
	"runtime"
	"time"
	"unsafe"

	"echoink/internal/core"
)

var (
	procPlaySound = winmm.NewProc("PlaySoundW")
	playing       = make(chan struct{}, 1) // PlaySound süreç başına tek ses çalar; sıra ctx ile bırakılabilir
)

const (
	sndAsync     = 0x1
	sndNoDefault = 0x2
	sndMemory    = 0x4
)

// Play WAV dosyasını varsayılan hoparlörde çalar ve bitmesini bekler. ctx iptali
// sesi keser.
func Play(ctx context.Context, path string) error {
	clip, data, err := LoadWAV(path)
	if err != nil {
		return err
	}
	if len(clip.Samples) == 0 {
		return core.Errorf(core.KindInput, "ses boş")
	}
	select {
	case playing <- struct{}{}:
		defer func() { <-playing }()
	case <-ctx.Done():
	}
	if ctx.Err() != nil {
		return core.ContextError(ctx)
	}
	var pin runtime.Pinner // Windows veriyi çağrı döndükten sonra da okur
	pin.Pin(&data[0])
	defer pin.Unpin()
	if ok, _, _ := procPlaySound.Call(uintptr(unsafe.Pointer(&data[0])), 0, sndMemory|sndAsync|sndNoDefault); ok == 0 {
		return core.Errorf(core.KindDevice, "ses çalınamadı; hoparlörü ve dosya biçimini denetleyin")
	}
	defer procPlaySound.Call(0, 0, 0) // çalan sesi durdurur; bellek bundan sonra bırakılır
	end := time.NewTimer(clip.Duration() + 300*time.Millisecond)
	defer end.Stop()
	select {
	case <-ctx.Done():
		return core.ContextError(ctx)
	case <-end.C:
		return nil
	}
}
