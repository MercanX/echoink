package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
	"unsafe"

	"echoink/internal/core"
)

// options kurulum betiğine verilecek seçimlerdir.
type options struct {
	dir        string // program klasörü, tam yol
	dictation  bool
	speech     bool
	noShortcut bool
}

// args betiğin argümanlarıdır; her biri ayrı verilir, kabuk metni kurulmaz.
func (o options) args(script string) []string {
	a := []string{"-NoLogo", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", script, "-InstallDir", o.dir}
	if o.dictation {
		a = append(a, "-Whisper", "-Models", "base")
	}
	if o.speech {
		a = append(a, "-Chatterbox")
	}
	if o.noShortcut {
		a = append(a, "-NoShortcut")
	}
	return a
}

// need seçimlerin istediği yaklaşık boş yerdir. Seslendirme değeri paket
// kılavuzundaki yaklaşık 9 GB'dır, yazıya çevirme değeri güvenlik payıdır.
func (o options) need() uint64 {
	var n uint64
	if o.dictation {
		n += 1 << 30
	}
	if o.speech {
		n += 9 << 30
	}
	return n
}

// failure sonucun arayüz metni anahtarıdır; boşsa kurulum bitti.
type failure string

const (
	failCanceled failure = "canceled"
	failNetwork  failure = "network"
	failDisk     failure = "disk"
	failRunning  failure = "running"
	failDamaged  failure = "damaged"
	failRuntime  failure = "runtime"
	failFolder   failure = "folder"
	failPackage  failure = "package"
	failUnknown  failure = "unknown"
)

// step kurulumun gösterilecek anıdır.
type step struct {
	phase   string // "prepare", "dictation", "speech"
	file    string // inen dosya; yoksa boş
	percent int    // -1 ise bilinmiyor
}

type installer struct {
	payload []byte
	shell   string // powershell.exe'nin tam yolu
	log     io.Writer
	free    func(dir string) (uint64, error)
}

// run paketi geçici klasöre açar ve içindeki install.ps1'i çalıştırır. İptalde
// bütün süreç ağacı sonlandırılır; geçici klasör her durumda silinir.
func (in *installer) run(ctx context.Context, o options, show func(step)) failure {
	fmt.Fprintf(in.log, "%s kurulum başladı; klasör: %s, yazıya çevirme: %t, seslendirme: %t\r\n",
		time.Now().Format(time.RFC3339), o.dir, o.dictation, o.speech)
	res := in.install(ctx, o, show)
	if res == "" {
		fmt.Fprintf(in.log, "kurulum bitti\r\n")
	} else {
		fmt.Fprintf(in.log, "kurulum bitmedi: %s\r\n", res)
	}
	return res
}

func (in *installer) install(ctx context.Context, o options, show func(step)) failure {
	fail := func(kind failure, err error) failure {
		if ctx.Err() != nil {
			return failCanceled
		}
		fmt.Fprintf(in.log, "hata: %v\r\n", err)
		return kind
	}
	show(step{phase: "prepare", percent: -1})
	if len(in.payload) == 0 {
		return fail(failPackage, fmt.Errorf("programda kurulum paketi yok"))
	}
	data, err := core.Home()
	if err != nil {
		return fail(failUnknown, err)
	}
	if free, err := in.free(existing(data)); err == nil && free < o.need() {
		return fail(failDisk, fmt.Errorf("boş yer %d bayt, gereken yaklaşık %d bayt", free, o.need()))
	}
	dir, err := os.MkdirTemp("", "echoink-setup-")
	if err != nil {
		return fail(failUnknown, err)
	}
	defer in.clean(dir)
	dir = longPath(dir)
	if err := extract(in.payload, dir); err != nil {
		if in.full(dir) {
			return fail(failDisk, err)
		}
		return fail(failPackage, err)
	}
	script := filepath.Join(dir, "install.ps1")
	if _, err := os.Stat(script); err != nil {
		return fail(failPackage, err)
	}

	out := &tracker{log: in.log, show: show, speechNext: o.speech}
	out.now = step{phase: "prepare", percent: -1}
	if out.download = "speech"; o.dictation {
		out.download = "dictation"
	}
	_, err = core.Run(ctx, core.Command{Path: in.shell, Args: o.args(script), Dir: dir, Output: out})
	out.flush()
	switch {
	case err == nil:
		return ""
	case ctx.Err() != nil:
		return failCanceled
	case in.full(data) || in.full(o.dir):
		return fail(failDisk, err)
	}
	return fail(explain(out.tail), err)
}

// full klasörün sürücüsünde neredeyse hiç yer kalmadığını söyler. Betiklerin disk
// hatası Windows'un dilinde yazıldığı için metinden tanınmaz.
func (in *installer) full(dir string) bool {
	free, err := in.free(existing(dir))
	return err == nil && free < 200<<20
}

// clean geçici klasörü siler; yeni sonlanan süreç dosyayı kısa süre tutabilir.
func (in *installer) clean(dir string) {
	var err error
	for range 20 {
		if err = os.RemoveAll(dir); err == nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	fmt.Fprintf(in.log, "geçici klasör silinemedi: %v\r\n", err)
}

// explain betiğin son çıktısındaki hatayı arayüzün anlatabileceği türe çevirir.
// PowerShell hata metnini satırlara böldüğü için karşılaştırma boşluksuzdur.
func explain(tail string) failure {
	squash := func(s string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) {
				return -1
			}
			return unicode.ToLower(r)
		}, s)
	}
	tail = squash(tail)
	for _, c := range []struct {
		text string
		kind failure
	}{
		{"once Echoink'i kapatin", failRunning},
		{"program klasoru kullanimda", failRunning},
		{"curl kodu 23)", failDisk},
		{"curl kodu ", failNetwork},
		{"SHA-256 uyusmuyor", failDamaged},
		{"paket dosyasi eksik veya bozuk", failPackage},
		{"eksik DLL", failRuntime},
		{"klasor bos degil ve Echoink kurulumu degil", failFolder},
		{"isaretsiz (elle kurulmus) klasor var", failFolder},
	} {
		if strings.Contains(tail, squash(c.text)) {
			return c.kind
		}
	}
	if strings.Contains(tail, squash("(uv kodu ")) {
		for _, s := range []string{"error sending request", "dns error", "failed to fetch", "failed to download", "timed out", "connection"} {
			if strings.Contains(tail, squash(s)) {
				return failNetwork
			}
		}
	}
	return failUnknown
}

// tracker betiğin çıktısını günlüğe yazar ve ilerlemeyi çıkarır.
type tracker struct {
	log        io.Writer
	show       func(step)
	speechNext bool
	download   string // sıradaki indirmenin ait olduğu bölüm
	line       []byte
	tail       string
	now        step
}

func (t *tracker) Write(p []byte) (int, error) {
	n := len(p)
	for {
		i := bytes.IndexAny(p, "\r\n") // curl ilerlemeyi yalnız \r ile yeniler
		if i < 0 {
			break
		}
		t.line = append(t.line, p[:i]...)
		t.flush()
		p = p[i+1:]
	}
	if len(t.line)+len(p) < 1<<20 {
		t.line = append(t.line, p...)
	}
	return n, nil
}

// curlLine curl'ün ilerleme satırıdır: yüzde, toplam, yüzde, alınan…
var curlLine = regexp.MustCompile(`^\s*(\d{1,3})\s+[\d.]+[kMGT]?\s+\d{1,3}\s+[\d.]+[kMGT]?\s+\d`)

func (t *tracker) flush() {
	s := strings.TrimRight(decode(t.line), " ")
	t.line = t.line[:0]
	if s == "" {
		return
	}
	next := t.now
	if m := curlLine.FindStringSubmatch(s); m != nil {
		// Toplam boyut bilinmeden yazılan ilk satırlar 0 gösterir.
		if n, _ := strconv.Atoi(m[1]); next.file != "" && n <= 100 {
			next.percent = n
		}
	} else {
		fmt.Fprintf(t.log, "%s\r\n", s)
		if t.tail += s + "\n"; len(t.tail) > 32<<10 {
			t.tail = strings.ToValidUTF8(t.tail[len(t.tail)-16<<10:], "")
		}
		if url, ok := strings.CutPrefix(s, "indiriliyor: "); ok {
			next = step{phase: t.download, file: path.Base(url)}
		} else if strings.HasPrefix(s, "whisper hazir") && t.speechNext {
			t.download = "speech"
			next = step{phase: "speech", percent: -1}
		}
	}
	if next.percent == 100 { // dosya indi; denetim ve açma sürüyor
		next.file, next.percent = "", -1
	}
	if next != t.now {
		t.now = next
		t.show(next)
	}
}

var (
	kernel32                = syscall.NewLazyDLL("kernel32.dll")
	procMultiByteToWideChar = kernel32.NewProc("MultiByteToWideChar")
)

// decode PowerShell 5.1'in konsol kod sayfasındaki satırını çözer; UTF-8 yazan
// araçların satırı olduğu gibi kalır.
func decode(b []byte) string {
	if len(b) == 0 || utf8.Valid(b) {
		return string(b)
	}
	buf := make([]uint16, len(b))
	n, _, _ := procMultiByteToWideChar.Call(1 /* CP_OEMCP */, 0, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf[:n])
}

// existing yolun var olan en yakın üst klasörüdür.
func existing(dir string) string {
	for {
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			return dir
		}
		up := filepath.Dir(dir)
		if up == dir {
			return dir
		}
		dir = up
	}
}

// longPath 8.3 kısa adlı yolu (ör. TEMP) uzun ada çevirir; betik yolları karşılaştırır.
func longPath(p string) string {
	in, err := syscall.UTF16PtrFromString(p)
	if err != nil {
		return p
	}
	buf := make([]uint16, 32768)
	n, err := syscall.GetLongPathName(in, &buf[0], uint32(len(buf)))
	if err != nil || n == 0 || int(n) >= len(buf) {
		return p
	}
	return syscall.UTF16ToString(buf[:n])
}
