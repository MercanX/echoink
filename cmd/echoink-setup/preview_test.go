package main

import (
	"flag"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
	"unsafe"
)

var preview = flag.String("preview", "", "pencere görünümlerinin yazılacağı var olan klasör")

func ptr(b []uint16) uintptr { return uintptr(unsafe.Pointer(&b[0])) }

// TestPreview pencereyi ekranın dışında çizip PNG yazar:
//
//	go test -run TestPreview ./cmd/echoink-setup -args -preview C:\klasor
func TestPreview(t *testing.T) {
	if *preview == "" {
		t.Skip("-preview verilmedi")
	}
	for _, lang := range []string{"tr", "en"} {
		s := hidden(t, lang)
		user32.NewProc("SetWindowPos").Call(s.hwnd, 0, ^uintptr(19999), 0, 0, 0, 0x1|0x4|0x10)
		procShowWindow.Call(s.hwnd, 4) // etkinleştirmeden
		shot := func(name string) {
			for range 30 { // bekleyen çizimler
				var m message
				for {
					if r, _, _ := user32.NewProc("PeekMessageW").Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1); r == 0 {
						break
					}
					procDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
				}
				time.Sleep(20 * time.Millisecond)
			}
			s.capture(t, filepath.Join(*preview, "setup-"+lang+"-"+name+".png"))
		}
		shot("1-ilk")
		s.show(step{"dictation", "ggml-base.bin", 42})
		shot("2-indirme")
		s.end(failRuntime)
		shot("3-hata")
		s.end("")
		shot("4-bitti")
	}
}

func (s *setup) capture(t *testing.T, path string) {
	t.Helper()
	var r winRect
	user32.NewProc("GetWindowRect").Call(s.hwnd, uintptr(unsafe.Pointer(&r)))
	w, h := int(r.right-r.left), int(r.bottom-r.top)
	head := struct {
		size                   uint32
		w, h                   int32
		planes, bits           uint16
		compression, imageSize uint32
		rest                   [4]uint32
	}{size: 40, w: int32(w), h: int32(-h), planes: 1, bits: 32}
	dc, _, _ := gdi32.NewProc("CreateCompatibleDC").Call(0)
	defer gdi32.NewProc("DeleteDC").Call(dc)
	var bits unsafe.Pointer // piksel belleğini Windows ayırır; GetDIBits Go belleğine ara sıra yazmıyor
	bmp, _, err := gdi32.NewProc("CreateDIBSection").Call(dc, uintptr(unsafe.Pointer(&head)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		t.Fatal(err)
	}
	defer gdi32.NewProc("DeleteObject").Call(bmp)
	old, _, _ := gdi32.NewProc("SelectObject").Call(dc, bmp)
	user32.NewProc("PrintWindow").Call(s.hwnd, dc, 0) // ekran dışında DWM yüzeyi boş kalır; pencereye çizdirilir
	gdi32.NewProc("SelectObject").Call(dc, old)
	gdi32.NewProc("GdiFlush").Call()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	copy(img.Pix, unsafe.Slice((*byte)(bits), len(img.Pix)))
	if !slices.ContainsFunc(img.Pix, func(b byte) bool { return b != 0 }) {
		t.Errorf("boş görüntü: %s", path)
	}
	for i := 0; i < len(img.Pix); i += 4 { // BGRX
		img.Pix[i], img.Pix[i+2], img.Pix[i+3] = img.Pix[i+2], img.Pix[i], 255
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}
