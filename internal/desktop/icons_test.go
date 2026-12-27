package desktop

import (
	"debug/pe"
	"encoding/binary"
	"image/color"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"unsafe"

	"echoink/internal/winint"
)

func TestIconSizes(t *testing.T) {
	seen := map[string]winint.Icon{}
	for icon, file := range iconFiles {
		ico, err := assets.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		// Windows'un %100–%250 ölçekte istediği boyutlar birebir bulunmalı.
		for _, want := range []int{16, 20, 24, 32, 40, 48, 64, 256} {
			data, size, err := iconImage(ico, want)
			if err != nil || size != want {
				t.Errorf("%s: %d istendi, %d geldi: %v", file, want, size, err)
				continue
			}
			if want == 256 {
				continue // PNG
			}
			corner := data[40+3] // ilk pikselin alfası (alt sol köşe)
			middle := data[40+4*(want*(want/2)+want/2)+3]
			if corner != 0 || middle == 0 {
				t.Errorf("%s %d: köşe alfası %d, orta alfası %d", file, want, corner, middle)
			}
			if want == 16 {
				if other, ok := seen[string(data)]; ok {
					t.Errorf("%d ve %d durumlarının simgesi aynı", icon, other)
				}
				seen[string(data)] = icon
			}
		}
		if _, size, _ := iconImage(ico, 28); size != 32 {
			t.Errorf("28 için bir büyüğü yerine %d seçildi", size)
		}
		if _, size, _ := iconImage(ico, 300); size != 256 {
			t.Errorf("300 için en büyüğü yerine %d seçildi", size)
		}
		if _, _, err := iconImage(ico[:40], 16); err == nil {
			t.Error("yarım dosya kabul edildi")
		}
		h, err := loadIcon(icon, 28)
		if err != nil {
			t.Fatalf("%s yüklenemedi: %v", file, err)
		}
		procDestroyIcon.Call(h)
	}
}

func TestTrayIconsAllLoad(t *testing.T) {
	icons := trayIcons()
	for icon := range iconFiles {
		if icons[icon] == 0 {
			t.Errorf("tepsi simgesi %d yüklenmedi", icon)
		}
	}
	for _, h := range icons {
		procDestroyIcon.Call(h)
	}
}

func TestLogoReadableOnLightAndDark(t *testing.T) {
	light := func(c color.RGBA) int { return (299*int(c.R) + 587*int(c.G) + 114*int(c.B)) / 1000 }
	for _, back := range []color.RGBA{{240, 240, 240, 255}, {255, 255, 255, 255}, {32, 32, 32, 255}, {0, 0, 0, 255}} {
		for _, size := range [][2]int{{130, 40}, {195, 60}, {325, 100}} {
			img, err := logoImage(size[0], size[1], back)
			if err != nil {
				t.Fatal(err)
			}
			if img.RGBAAt(0, 0) != back {
				t.Errorf("köşe zemin renginde değil: %v", img.RGBAAt(0, 0))
			}
			far := 0
			for y := range size[1] {
				for x := range size[0] {
					c := img.RGBAAt(x, y)
					if c.A != 255 {
						t.Fatal("logo saydam piksel içeriyor")
					}
					if d := light(c) - light(back); max(d, -d) > 100 {
						far++
					}
				}
			}
			if far*100 < 3*size[0]*size[1] {
				t.Errorf("zemin %v, %v: zeminden belirgin ayrılan piksel az (%d)", back, size, far)
			}
		}
	}
	if _, err := logoImage(0, 40, color.RGBA{}); err == nil {
		t.Error("boş alan kabul edildi")
	}
}

func TestWindowIconAndLogo(t *testing.T) {
	u, _ := hiddenUI(t, fakeSTT{})
	check := func(when string) {
		t.Helper()
		for i := range 2 {
			if h := send(u.hwnd, 0x7F /* WM_GETICON */, uintptr(i), 0); h == 0 || h != u.icons[i] {
				t.Errorf("%s: pencere simgesi %d yok", when, i)
			}
		}
		h := send(u.ctl[idLogo], 0x173 /* STM_GETIMAGE */, 0, 0)
		if h == 0 || h != u.logo {
			t.Fatalf("%s: logo yok", when)
		}
		var bm struct {
			kind, w, h, stride int32
			planes, bits       uint16
			data               uintptr
		}
		if r, _, _ := gdi32.NewProc("GetObjectW").Call(h, unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm))); r == 0 {
			t.Fatal("logo bitmap'i okunamadı")
		}
		if int(bm.w) != u.px(130) || int(bm.h) != u.px(40) {
			t.Errorf("%s: logo %dx%d, beklenen %dx%d", when, bm.w, bm.h, u.px(130), u.px(40))
		}
	}
	check("açılış")
	for _, dpi := range []uintptr{144, 192, 96} {
		r := winRect{right: 1400, bottom: 1100}
		u.handle(u.hwnd, wmDpiChanged, dpi|dpi<<16, uintptr(unsafe.Pointer(&r)))
		check("ölçek değişimi")
	}
	u.handle(u.hwnd, wmSysColorChange, 0, 0)
	check("renk değişimi")
}

// TestExeHasIcon CLAUDE.md'deki derleme komutunun simgeyi exe'ye koyduğunu denetler.
func TestExeHasIcon(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "echoink-desktop.exe")
	if out, err := exec.Command("go", "build", "-ldflags", "-H windowsgui", "-o", exe, "echoink/cmd/echoink-desktop").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	f, err := pe.Open(exe)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s := f.Section(".rsrc")
	if s == nil {
		t.Fatal("exe'de kaynak bölümü yok")
	}
	data, err := s.Data()
	if err != nil {
		t.Fatal(err)
	}
	var kinds []uint32
	for i := range int(binary.LittleEndian.Uint16(data[12:])) + int(binary.LittleEndian.Uint16(data[14:])) {
		kinds = append(kinds, binary.LittleEndian.Uint32(data[16+8*i:]))
	}
	if !slices.Contains(kinds, 3) || !slices.Contains(kinds, 14) { // RT_ICON, RT_GROUP_ICON
		t.Errorf("exe'de simge yok: %v", kinds)
	}
}
