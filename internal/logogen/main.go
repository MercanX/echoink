// logogen docs/design/logo.png'den programın simgelerini ve yazılı logolarını
// üretir. Kaynak değişince depo kökünde çalıştırılır; çıktılar depoya girer:
//
//	go run ./internal/logogen
//
// -preview dosya.png verilirse sonuçların açık ve koyu zemindeki görünümü de yazılır.
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

const (
	source = "docs/design/logo.png"
	assets = "internal/desktop/assets"
	syso   = "cmd/echoink-desktop/rsrc_windows_amd64.syso" // go build kendiliğinden bağlar
	setup  = "cmd/echoink-setup/rsrc_windows_amd64.syso"
)

// setupManifest kurulum programının bildirimidir: yönetici izni istemez, Windows'un
// güncel denetim görünümünü ve sistem ölçeğini kullanır.
const setupManifest = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
<dependency><dependentAssembly><assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0" processorArchitecture="*" publicKeyToken="6595b64144ccf1df" language="*"/></dependentAssembly></dependency>
<trustInfo xmlns="urn:schemas-microsoft-com:asm.v3"><security><requestedPrivileges><requestedExecutionLevel level="asInvoker" uiAccess="false"/></requestedPrivileges></security></trustInfo>
<compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1"><application><supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/></application></compatibility>
<application xmlns="urn:schemas-microsoft-com:asm.v3"><windowsSettings><dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true</dpiAware></windowsSettings></application>
</assembly>
`

var (
	navy  = rgb{0, 32, 74}
	teal  = rgb{0, 162, 140}
	white = rgb{255, 255, 255}
	pale  = rgb{236, 242, 250} // koyu zeminde lacivertin yerine
	red   = rgb{224, 30, 45}
	amber = rgb{245, 150, 0}
)

// iconSizes %100, %125, %150 ve %200 ölçeklerin küçük ve büyük simgeleridir.
var iconSizes = []int{16, 20, 24, 32, 40, 48, 64, 256}

type rgb [3]float64

// part logonun bitişik bir parçasıdır.
type part struct {
	box  image.Rectangle
	teal bool
}

// art ayrıştırılmış logodur: her nokta için örtme oranı ve parça numarası (0 zemin).
type art struct {
	w, h  int
	alpha []float64
	owner []int
	parts []part // parts[0] kullanılmaz
}

func main() {
	preview := flag.String("preview", "", "görünümün yazılacağı PNG")
	flag.Parse()
	if err := run(*preview); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(preview string) error {
	f, err := os.Open(source)
	if err != nil {
		return err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return err
	}
	a := split(img)
	if err := os.MkdirAll(assets, 0o755); err != nil {
		return err
	}
	all := func(int) bool { return true }
	sheet := image.NewRGBA(image.Rect(0, 0, 1400, 1000))
	draw.Draw(sheet, image.Rect(0, 0, 1400, 500), image.NewUniform(color.Gray{243}), image.Point{}, draw.Src)
	draw.Draw(sheet, image.Rect(0, 500, 1400, 1000), image.NewUniform(color.Gray{26}), image.Point{}, draw.Src)
	for i, name := range []string{"logo-light.png", "logo-dark.png"} { // adlar zeminindir
		logo := a.wordmark(800, all, []rgb{navy, pale}[i])
		if err := writePNG(filepath.Join(assets, name), logo); err != nil {
			return err
		}
		show(sheet, logo, 880, 500*i+280, 1)
	}
	for row, state := range []string{"idle", "recording", "working"} {
		var images [][]byte
		x := 10
		for _, n := range iconSizes {
			icon := a.icon(n, state)
			if n < 256 || row == 0 {
				for _, y := range []int{10 + 165*row, 510 + 165*row} {
					show(sheet, icon, x, y, 1)
					if n <= 32 { // yanında büyütülmüşü
						show(sheet, icon, x+n+6, y, 5)
					}
				}
			}
			if x += n + 10; n <= 32 {
				x += 5*n + 6
			}
			data := dib(icon)
			if n == 256 {
				var b bytes.Buffer
				if err := png.Encode(&b, icon); err != nil {
					return err
				}
				data = b.Bytes()
			}
			images = append(images, data)
		}
		if err := os.WriteFile(filepath.Join(assets, state+".ico"), ico(images), 0o644); err != nil {
			return err
		}
		if state == "idle" {
			if err := os.WriteFile(syso, object(images, ""), 0o644); err != nil {
				return err
			}
			if err := os.WriteFile(setup, object(images, setupManifest), 0o644); err != nil {
				return err
			}
		}
	}
	if preview != "" {
		return writePNG(preview, sheet)
	}
	return nil
}

func show(sheet *image.RGBA, img *image.NRGBA, x, y, zoom int) {
	b := img.Rect
	big := image.NewNRGBA(image.Rect(0, 0, b.Dx()*zoom, b.Dy()*zoom))
	for i := range big.Rect.Dx() * big.Rect.Dy() {
		px, py := i%big.Rect.Dx(), i/big.Rect.Dx()
		big.SetNRGBA(px, py, img.NRGBAAt(px/zoom, py/zoom))
	}
	draw.Draw(sheet, big.Rect.Add(image.Pt(x, y)), big, image.Point{}, draw.Over)
}

func writePNG(path string, img image.Image) error {
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return err
	}
	return os.WriteFile(path, b.Bytes(), 0o644)
}

// split beyaza yakın zemini ayırır ve bitişik parçaları numaralar.
func split(img image.Image) *art {
	b := img.Bounds()
	a := &art{w: b.Dx(), h: b.Dy(), parts: make([]part, 1)}
	a.alpha, a.owner = make([]float64, a.w*a.h), make([]int, a.w*a.h)
	isTeal := make([]bool, a.w*a.h)
	for i := range a.alpha {
		r, g, bl, _ := img.At(b.Min.X+i%a.w, b.Min.Y+i/a.w).RGBA()
		p := rgb{float64(r) / 257, float64(g) / 257, float64(bl) / 257}
		an, en := cover(p, navy)
		at, et := cover(p, teal)
		if isTeal[i] = et < en; isTeal[i] {
			an = at
		}
		// Kaynağın zemini ve dolguları hafif gürültülüdür.
		a.alpha[i] = min(1, max(0, (an-0.1)/0.8))
	}
	for i := range a.alpha {
		if a.alpha[i] > 0.5 && a.owner[i] == 0 {
			a.flood(i, isTeal)
		}
	}
	// Yumuşak kenar noktaları en yakın parçaya katılır; uzaktaki lekeler atılır.
	for range 3 {
		next := append([]int(nil), a.owner...)
		for i, v := range a.owner {
			if x, y := i%a.w, i/a.w; v == 0 && a.alpha[i] > 0 && x > 0 && y > 0 && x < a.w-1 && y < a.h-1 {
				for _, d := range []int{-1, 1, -a.w, a.w} {
					if a.owner[i+d] != 0 {
						next[i] = a.owner[i+d]
					}
				}
			}
		}
		a.owner = next
	}
	return a
}

// cover noktanın beyaz üstünde c renginin yüzde kaçı olduğunu ve sapmasını verir.
func cover(p, c rgb) (alpha, miss float64) {
	var dot, norm float64
	for k := range p {
		dot += (255 - p[k]) * (255 - c[k])
		norm += (255 - c[k]) * (255 - c[k])
	}
	alpha = dot / norm
	for k := range p {
		d := 255 - alpha*(255-c[k]) - p[k]
		miss += d * d
	}
	return alpha, miss
}

func (a *art) flood(start int, isTeal []bool) {
	id, count, teals := len(a.parts), 0, 0
	box := image.Rectangle{}
	a.owner[start] = id
	for stack := []int{start}; len(stack) > 0; {
		i := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		x, y := i%a.w, i/a.w
		box = box.Union(image.Rect(x, y, x+1, y+1))
		count++
		if isTeal[i] {
			teals++
		}
		for _, q := range [][2]int{{x - 1, y}, {x + 1, y}, {x, y - 1}, {x, y + 1}} {
			if j := q[1]*a.w + q[0]; q[0] >= 0 && q[0] < a.w && q[1] >= 0 && q[1] < a.h && a.owner[j] == 0 && a.alpha[j] > 0.5 {
				a.owner[j] = id
				stack = append(stack, j)
			}
		}
	}
	if count < 100 { // leke
		box = image.Rectangle{}
	}
	a.parts = append(a.parts, part{box, teals*2 > count})
}

func (a *art) bounds(use func(id int) bool) image.Rectangle {
	var r image.Rectangle
	for id, p := range a.parts {
		if id > 0 && use(id) {
			r = r.Union(p.box)
		}
	}
	return r
}

// sample kaynağın [x0,x1)x[y0,y1) alanındaki örtme oranlarının ortalamasıdır.
func (a *art) sample(use func(int) bool, x0, y0, x1, y1 float64) (dark, green float64) {
	for y := int(math.Floor(y0)); float64(y) < y1; y++ {
		for x := int(math.Floor(x0)); float64(x) < x1; x++ {
			if x < 0 || y < 0 || x >= a.w || y >= a.h {
				continue
			}
			i := y*a.w + x
			id := a.owner[i]
			if id == 0 || a.parts[id].box.Empty() || !use(id) {
				continue
			}
			v := a.alpha[i] * (min(x1, float64(x+1)) - max(x0, float64(x))) * (min(y1, float64(y+1)) - max(y0, float64(y)))
			if a.parts[id].teal {
				green += v
			} else {
				dark += v
			}
		}
	}
	area := (x1 - x0) * (y1 - y0)
	return dark / area, green / area
}

// wordmark sembol ve yazıyı w genişliğinde, saydam zeminde çizer.
func (a *art) wordmark(w int, use func(int) bool, dark rgb) *image.NRGBA {
	box := a.bounds(use)
	step := float64(box.Dx()) / float64(w)
	out := image.NewNRGBA(image.Rect(0, 0, w, int(math.Ceil(float64(box.Dy())/step))))
	for y := range out.Rect.Dy() {
		for x := range w {
			x0, y0 := float64(box.Min.X)+float64(x)*step, float64(box.Min.Y)+float64(y)*step
			d, g := a.sample(use, x0, y0, x0+step, y0+step)
			var p pixel
			p.over(dark, d)
			p.add(teal, g)
			out.SetNRGBA(x, y, p.color())
		}
	}
	return out
}

// icon sembolü n x n saydam simge olarak çizer. İnce beyaz kenar ve beyaz iç,
// lacivertin koyu görev çubuğunda da görünmesi içindir. Küçük boyutta ayrıntı azaltılır.
func (a *art) icon(n int, state string) *image.NRGBA {
	use := a.symbol(n)
	ss := 8 // nokta başına alt örnek
	if n > 64 {
		ss = 2
	}
	halo := max(0.8, float64(n)/40) // çıktı noktası
	box := a.bounds(use)
	step := float64(max(box.Dx(), box.Dy())) / ((float64(n) - 2*halo) * float64(ss))
	m := n * ss
	left := float64(box.Min.X+box.Max.X)/2 - step*float64(m)/2
	top := float64(box.Min.Y+box.Max.Y)/2 - step*float64(m)/2
	dark, green, ring := make([]float64, m*m), make([]float64, m*m), make([]float64, m*m)
	radius := int(math.Round(halo * float64(ss)))
	for i := range dark {
		x0, y0 := left+float64(i%m)*step, top+float64(i/m)*step
		dark[i], green[i] = a.sample(use, x0, y0, x0+step, y0+step)
		if dark[i]+green[i] < 0.5 {
			continue
		}
		for dy := -radius; dy <= radius; dy++ {
			for dx := -radius; dx <= radius; dx++ {
				if x, y := i%m+dx, i/m+dy; dx*dx+dy*dy <= radius*radius && x >= 0 && y >= 0 && x < m && y < m {
					ring[y*m+x] = 1
				}
			}
		}
	}
	for x := range m { // sembolün üst ve alt çizgileri arası beyazdır; dışı saydam kalır
		first, last := -1, -1
		for y := range m {
			if ring[y*m+x] > 0 {
				if last = y; first < 0 {
					first = y
				}
			}
		}
		for y := first; first >= 0 && y <= last; y++ {
			ring[y*m+x] = 1
		}
	}
	out := image.NewNRGBA(image.Rect(0, 0, n, n))
	for i := range n * n {
		var sum pixel
		for j := range ss * ss {
			x, y := i%n*ss+j%ss, i/n*ss+j/ss
			var p pixel
			p.over(white, ring[y*m+x])
			p.over(navy, dark[y*m+x])
			p.over(teal, green[y*m+x])
			p.badge(state, (float64(x)+0.5)/float64(m), (float64(y)+0.5)/float64(m))
			for k := range sum {
				sum[k] += p[k] / float64(ss*ss)
			}
		}
		out.SetNRGBA(i%n, i/n, sum.color())
	}
	return out
}

// symbol n boyutlu simgede çizilecek parçaları seçer: büyükte sembolün tamamı,
// küçükte dış yaylar, en küçükte ses dalgasının ara çubukları da bırakılır.
func (a *art) symbol(n int) func(int) bool {
	word := 0 // yazının ilk harfi: sembolün sağında başlayan en soldaki parça
	for id, p := range a.parts {
		if id > 0 && p.box.Min.X > a.w*33/100 && !p.box.Empty() && (word == 0 || p.box.Min.X < a.parts[word].box.Min.X) {
			word = id
		}
	}
	var bars []int
	for id, p := range a.parts {
		if id > 0 && p.teal && p.box.Max.X < a.parts[word].box.Min.X && p.box.Dx() < 60 && !p.box.Empty() {
			bars = append(bars, id)
		}
	}
	tall := 0
	for _, id := range bars {
		if tall == 0 || a.parts[id].box.Dy() > a.parts[tall].box.Dy() {
			tall = id
		}
	}
	return func(id int) bool {
		p := a.parts[id]
		if p.box.Empty() || p.box.Min.X >= a.parts[word].box.Min.X {
			return false
		}
		if !p.teal || n > 48 {
			return true
		}
		if p.box.Dx() >= 60 {
			return false // yay
		}
		if n > 32 {
			return true
		}
		// En uzun çubuk ve ondan birer atlayarak iki yanındakiler kalır.
		gap := float64(p.box.Min.X+p.box.Max.X-a.parts[tall].box.Min.X-a.parts[tall].box.Max.X) / 2
		return id == tall || math.Abs(gap) > 75 && math.Abs(gap) < 120
	}
}

// pixel önceden çarpılmış RGBA'dır (0-1).
type pixel [4]float64

func (p *pixel) over(c rgb, alpha float64) {
	alpha = min(1, alpha)
	for k := range c {
		p[k] = c[k]/255*alpha + p[k]*(1-alpha)
	}
	p[3] = alpha + p[3]*(1-alpha)
}

// add yan yana duran rengi üst üste bindirmeden ekler.
func (p *pixel) add(c rgb, alpha float64) {
	alpha = min(alpha, 1-p[3])
	for k := range c {
		p[k] += c[k] / 255 * alpha
	}
	p[3] += alpha
}

// badge sağ alta durumu çizer: kayıtta dolu kırmızı daire, işlemde ortası beyaz
// turuncu kare. Şekiller de farklıdır; ayrım yalnız renge kalmaz.
func (p *pixel) badge(state string, x, y float64) {
	const c, r = 0.73, 0.27
	dx, dy := math.Abs(x-c), math.Abs(y-c)
	switch d := math.Hypot(dx, dy); {
	case state == "recording" && d < r:
		p.over(white, 1)
		if d < r-0.055 {
			p.over(red, 1)
		}
	case state == "working" && max(dx, dy) < r:
		p.over(white, 1)
		if m := max(dx, dy); m < r-0.055 && m > 0.085 {
			p.over(amber, 1)
		}
	}
}

func (p pixel) color() color.NRGBA {
	if p[3] < 1.0/512 {
		return color.NRGBA{}
	}
	b := func(v float64) uint8 { return uint8(math.Round(255 * min(1, v))) }
	return color.NRGBA{b(p[0] / p[3]), b(p[1] / p[3]), b(p[2] / p[3]), b(p[3])}
}

// --- Dosya biçimleri ---

func pack(parts ...any) []byte {
	var b bytes.Buffer
	for _, p := range parts {
		if err := binary.Write(&b, binary.LittleEndian, p); err != nil {
			panic(err) // yalnız sabit boyutlu türler verilir
		}
	}
	return b.Bytes()
}

// dib simge görüntüsünü 32 bit BMP olarak yazar (alttan üste, ardından boş maske).
func dib(img *image.NRGBA) []byte {
	n := img.Rect.Dx()
	out := pack(uint32(40), int32(n), int32(2*n), uint16(1), uint16(32), [6]uint32{})
	for y := n - 1; y >= 0; y-- {
		for x := range n {
			c := img.NRGBAAt(x, y)
			out = append(out, c.B, c.G, c.R, c.A)
		}
	}
	return append(out, make([]byte, (n+31)/32*4*n)...)
}

func entry(n, size int) []byte { // 256 bayta sığmaz, 0 yazılır
	return pack(uint8(n), uint8(n), uint16(0), uint16(1), uint16(32), uint32(size))
}

func ico(images [][]byte) []byte {
	out := pack(uint16(0), uint16(1), uint16(len(images)))
	at := 6 + 16*len(images)
	for i, img := range images {
		out = append(out, entry(iconSizes[i], len(img))...)
		out = append(out, pack(uint32(at))...)
		at += len(img)
	}
	return append(out, bytes.Join(images, nil)...)
}

// object simgeyi exe'ye bağlanacak COFF nesnesi olarak yazar: tek .rsrc bölümü,
// içinde RT_ICON görüntüleri, 1 numaralı RT_GROUP_ICON ve verilirse RT_MANIFEST.
func object(images [][]byte, manifest string) []byte {
	n := len(images)
	group := pack(uint16(0), uint16(1), uint16(n))
	for i, img := range images {
		group = append(group, entry(iconSizes[i], len(img))...)
		group = append(group, pack(uint16(i+1))...)
	}
	blobs := append(append([][]byte(nil), images...), group)
	types := [][2]int{{3, n}, {14, 1}} // tür ve o türdeki kaynak sayısı
	if manifest != "" {
		blobs = append(blobs, []byte(manifest))
		types = append(types, [2]int{24, 1})
	}

	const dir, item, sub = 16, 8, 0x80000000
	header := func(ids int) []byte { return pack([3]uint32{}, uint16(0), uint16(ids)) }
	next := dir + len(types)*item                    // sıradaki türün kimlik dizini
	langs := next + len(types)*dir + len(blobs)*item // her blob için dil dizini
	datas := langs + len(blobs)*(dir+item)           // veri tanımları
	at := (datas + len(blobs)*16 + 7) &^ 7           // veriler
	sec, ids, lang := header(len(types)), []byte(nil), langs
	for _, t := range types {
		sec = append(sec, pack(uint32(t[0]), uint32(sub|next))...)
		next += dir + t[1]*item
		ids = append(ids, header(t[1])...)
		for i := range t[1] {
			ids = append(ids, pack(uint32(i+1), uint32(sub|lang))...)
			lang += dir + item
		}
	}
	sec = append(sec, ids...)
	for i := range blobs {
		sec = append(sec, header(1)...)
		sec = append(sec, pack(uint32(0), uint32(datas+i*16))...)
	}
	var relocs, body []byte
	for i, b := range blobs {
		relocs = append(relocs, pack(uint32(datas+i*16), uint32(0), uint16(3))...) // IMAGE_REL_AMD64_ADDR32NB
		sec = append(sec, pack(uint32(at+len(body)), uint32(len(b)), [2]uint32{})...)
		body = append(body, b...)
		body = append(body, make([]byte, -len(body)&7)...)
	}
	sec = append(sec, make([]byte, at-len(sec))...)
	sec = append(sec, body...)

	name := [8]byte{'.', 'r', 's', 'r', 'c'}
	const start = 20 + 40
	out := pack(uint16(0x8664), uint16(1), uint32(0), uint32(start+len(sec)+len(relocs)), uint32(1), uint16(0), uint16(0))
	out = append(out, pack(name, uint32(0), uint32(0), uint32(len(sec)), uint32(start), uint32(start+len(sec)),
		uint32(0), uint16(len(blobs)), uint16(0), uint32(0x40000040))...)
	out = append(append(out, sec...), relocs...)
	out = append(out, pack(name, uint32(0), int16(1), uint16(0), uint8(3), uint8(0))...) // .rsrc simgesi
	return append(out, pack(uint32(4))...)                                               // boş metin tablosu
}
