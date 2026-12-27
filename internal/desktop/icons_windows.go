package desktop

import (
	"bytes"
	"embed"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"unsafe"

	"echoink/internal/winint"
)

// assets docs/design/logo.png'den türetilir: go run ./internal/logogen
//
//go:embed assets/*.ico assets/*.png
var assets embed.FS

var (
	procGetMetrics       = user32.NewProc("GetSystemMetricsForDpi")
	procGetSystemDpi     = user32.NewProc("GetDpiForSystem")
	procCreateIcon       = user32.NewProc("CreateIconFromResourceEx")
	procDestroyIcon      = user32.NewProc("DestroyIcon")
	procGetSysColor      = user32.NewProc("GetSysColor")
	procCreateDIBSection = gdi32.NewProc("CreateDIBSection")
)

const (
	wmSysColorChange = 0x0015
	wmSetIcon        = 0x0080
	stmSetImage      = 0x0172

	metricIcon, metricSmallIcon = 11, 49 // SM_CXICON, SM_CXSMICON
)

var iconFiles = map[winint.Icon]string{
	winint.IconIdle:      "assets/idle.ico",
	winint.IconRecording: "assets/recording.ico",
	winint.IconWorking:   "assets/working.ico",
}

// iconImage ico içinden istenen boyutu, yoksa bir büyüğünü, o da yoksa en
// büyüğünü verir: küçültmek büyütmekten daha okunaklıdır.
func iconImage(ico []byte, want int) ([]byte, int, error) {
	bad := errors.New("simge dosyası bozuk")
	if len(ico) < 6 || binary.LittleEndian.Uint16(ico[2:]) != 1 {
		return nil, 0, bad
	}
	var data []byte
	best := 0
	for i := range int(binary.LittleEndian.Uint16(ico[4:])) {
		at := 6 + 16*i
		if at+16 > len(ico) {
			return nil, 0, bad
		}
		size := int(ico[at])
		if size == 0 {
			size = 256
		}
		length, from := int(binary.LittleEndian.Uint32(ico[at+8:])), int(binary.LittleEndian.Uint32(ico[at+12:]))
		if from+length > len(ico) {
			return nil, 0, bad
		}
		if best == 0 || (size >= want && (best < want || size < best)) || (best < want && size > best) {
			data, best = ico[from:from+length], size
		}
	}
	if best == 0 {
		return nil, 0, bad
	}
	return data, best, nil
}

// loadIcon simgeyi size piksel olarak yükler; dönen tutamacı çağıran yok eder.
func loadIcon(icon winint.Icon, size int) (uintptr, error) {
	ico, err := assets.ReadFile(iconFiles[icon])
	if err != nil {
		return 0, err
	}
	data, _, err := iconImage(ico, size)
	if err != nil {
		return 0, err
	}
	h, _, err := procCreateIcon.Call(uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 1, 0x00030000, uintptr(size), uintptr(size), 0)
	if h == 0 {
		return 0, fmt.Errorf("CreateIconFromResourceEx: %w", err)
	}
	return h, nil
}

func metric(id uintptr, dpi int) int {
	r, _, _ := procGetMetrics.Call(id, uintptr(dpi))
	return int(r)
}

// trayIcons tepsinin üç durumunu yükler. Yüklenemeyen durumda Tray Windows'un
// hazır simgesini kullanır. Tepsi ana ekrandadır; boyutu sistem ölçeğindendir.
func trayIcons() map[winint.Icon]uintptr {
	dpi, _, _ := procGetSystemDpi.Call()
	icons := map[winint.Icon]uintptr{}
	for icon := range iconFiles {
		if h, err := loadIcon(icon, metric(metricSmallIcon, int(dpi))); err == nil {
			icons[icon] = h
		}
	}
	return icons
}

// setIcons pencerenin ve görev çubuğunun simgesini o anki ölçekte yükler.
// Yüklenemezse öncekiler kalır.
func (u *ui) setIcons() {
	for i, id := range []uintptr{metricSmallIcon, metricIcon} { // ICON_SMALL, ICON_BIG
		h, err := loadIcon(winint.IconIdle, metric(id, u.dpi))
		if err != nil {
			continue
		}
		send(u.hwnd, wmSetIcon, uintptr(i), h)
		if u.icons[i] != 0 {
			procDestroyIcon.Call(u.icons[i])
		}
		u.icons[i] = h
	}
}

// setLogo yazılı logoyu denetimin boyutunda ve pencerenin zemin renginde çizer.
// Çizilemezse alan boş kalır; uygulama etkilenmez.
func (u *ui) setLogo() {
	var r winRect
	procGetClientRect.Call(u.ctl[idLogo], uintptr(unsafe.Pointer(&r)))
	c, _, _ := procGetSysColor.Call(15) // COLOR_BTNFACE: pencerenin zemini
	img, err := logoImage(int(r.right), int(r.bottom), color.RGBA{uint8(c), uint8(c >> 8), uint8(c >> 16), 255})
	if err != nil {
		return
	}
	h := bitmap(img)
	if h == 0 {
		return
	}
	send(u.ctl[idLogo], stmSetImage, 0, h)
	if u.logo != 0 {
		procDeleteObject.Call(u.logo)
	}
	u.logo = h
}

// freeImages pencere kapanırken simgeleri ve logoyu bırakır.
func (u *ui) freeImages() {
	for i, h := range u.icons {
		if h != 0 {
			procDestroyIcon.Call(h)
		}
		u.icons[i] = 0
	}
	if u.logo != 0 {
		procDeleteObject.Call(u.logo)
		u.logo = 0
	}
}

func darkColor(c color.RGBA) bool {
	return 299*int(c.R)+587*int(c.G)+114*int(c.B) < 128*1000
}

// logoImage logoyu oranını koruyarak w×h alana ortalar. Koyu zeminde açık
// renkli logo kullanılır. Sonuç saydam değildir.
func logoImage(w, h int, back color.RGBA) (*image.RGBA, error) {
	if w <= 0 || h <= 0 {
		return nil, errors.New("logo alanı boş")
	}
	name := "assets/logo-light.png"
	if darkColor(back) {
		name = "assets/logo-dark.png"
	}
	data, err := assets.ReadFile(name)
	if err != nil {
		return nil, err
	}
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	b := decoded.Bounds()
	src := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy())) // alfa ile çarpılmış: ortalaması doğru
	draw.Draw(src, src.Rect, decoded, b.Min, draw.Src)

	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Rect, image.NewUniform(back), image.Point{}, draw.Src)
	lw, lh := w, w*b.Dy()/b.Dx()
	if lh > h {
		lw, lh = h*b.Dx()/b.Dy(), h
	}
	if lw < 1 || lh < 1 {
		return dst, nil
	}
	left, top := (w-lw)/2, (h-lh)/2
	small := image.NewRGBA(image.Rect(left, top, left+lw, top+lh))
	for y := range lh {
		for x := range lw {
			x0, x1 := span(x, lw, b.Dx())
			y0, y1 := span(y, lh, b.Dy())
			var sum [4]int
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					p := src.PixOffset(sx, sy)
					for i := range sum {
						sum[i] += int(src.Pix[p+i])
					}
				}
			}
			n := (x1 - x0) * (y1 - y0)
			p := small.PixOffset(left+x, top+y)
			for i := range sum {
				small.Pix[p+i] = uint8((sum[i] + n/2) / n)
			}
		}
	}
	draw.Draw(dst, small.Rect, small, small.Rect.Min, draw.Over)
	return dst, nil
}

// span küçük resmin i. pikseline düşen kaynak aralığıdır; en az bir pikseldir.
func span(i, small, large int) (int, int) {
	from := i * large / small
	return from, max((i+1)*large/small, from+1)
}

// bitmap resmi GDI bitmap'ine çevirir. Alfa sıfır bırakılır: doluysa STATIC
// denetimi kendi kopyasını çıkarır ve o kopyayı kimse silmez.
func bitmap(img *image.RGBA) uintptr {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	info := struct {
		size          uint32
		width, height int32
		planes, bits  uint16
		rest          [6]uint32
	}{size: 40, width: int32(w), height: int32(-h), planes: 1, bits: 32} // eksi: üstten alta
	var bits uintptr
	bmp, _, _ := procCreateDIBSection.Call(0, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 {
		return 0
	}
	pix := make([]byte, 4*w*h)
	for i := 0; i < len(pix); i += 4 {
		pix[i], pix[i+1], pix[i+2] = img.Pix[i+2], img.Pix[i+1], img.Pix[i]
	}
	procRtlMoveMemory.Call(bits, uintptr(unsafe.Pointer(&pix[0])), uintptr(len(pix)))
	return bmp
}
