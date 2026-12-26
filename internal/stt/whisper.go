package stt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"echoink/internal/audio"
	"echoink/internal/core"
)

// Whisper, whisper.cpp komut satırı programını her çağrıda ayrı süreç olarak
// çalıştırır. Port açmaz; ağ bağlantısını yalnız Install kurar.
type Whisper struct {
	EngineDir string
	ModelDir  string
	TempDir   string
	Manifest  Manifest
	// Client yalnız Install kullanır; nil ise standart istemci kullanılır.
	Client *http.Client

	stall    time.Duration                // 0 ise installStall
	freeDisk func(string) (uint64, error) // nil ise core.FreeDisk
}

var _ Engine = (*Whisper)(nil)

// NewWhisper çalışma verisi kökündeki standart klasörleri kullanır.
func NewWhisper(home string) (*Whisper, error) {
	m, err := DefaultManifest()
	if err != nil {
		return nil, err
	}
	return &Whisper{
		EngineDir: filepath.Join(home, "engines", "whisper"),
		ModelDir:  filepath.Join(home, "models", "whisper"),
		TempDir:   filepath.Join(home, "temp"),
		Manifest:  m,
	}, nil
}

func (w *Whisper) verifyEngine(ctx context.Context) error {
	files := w.Manifest.Engine.Files
	if len(files) == 0 {
		return core.Errorf(core.KindNotReady, "whisper.cpp sürümü bu derlemede sabitlenmemiş")
	}
	for _, f := range files {
		if err := verifyFile(ctx, w.EngineDir, f); err != nil {
			return fmt.Errorf("whisper.cpp: %w", err)
		}
	}
	// Motor kendi klasöründeki DLL'leri adına göre arayıp yükler; listede
	// olmayan bir DLL doğrulanmadan çalışabilirdi.
	entries, err := os.ReadDir(w.EngineDir)
	if err != nil {
		return core.Errorf(core.KindNotReady, "motor klasörü okunamadı: %w", err)
	}
	for _, e := range entries {
		known := slices.ContainsFunc(files, func(f File) bool { return strings.EqualFold(f.Path, e.Name()) })
		if !known && strings.EqualFold(filepath.Ext(e.Name()), ".dll") {
			return core.Errorf(core.KindNotReady, "whisper.cpp: motor klasöründe listede olmayan DLL var: %s", e.Name())
		}
	}
	return nil
}

func (w *Whisper) exe() string { return filepath.Join(w.EngineDir, w.Manifest.Engine.Files[0].Path) }

// Health dosyaları doğrular ve programın bu bilgisayarda açıldığını dener.
func (w *Whisper) Health(ctx context.Context) Health {
	h := Health{Version: w.Manifest.Engine.Version}
	err := w.verifyEngine(ctx)
	if err == nil {
		_, err = core.Run(ctx, core.Command{Path: w.exe(), Args: []string{"--help"}, Dir: w.EngineDir, Timeout: 30 * time.Second})
	}
	if err != nil {
		h.Detail = err.Error()
		return h
	}
	h.Ready = true
	return h
}

// Load modelin sabitlenmiş, bozulmamış ve çok dilli olduğunu doğrular.
func (w *Whisper) Load(ctx context.Context, name string) error {
	m, ok := w.Manifest.model(name)
	if !ok {
		return core.CodedErrorf(core.CodeModelUnknown, core.KindNotReady, "model listede yok: %q", name)
	}
	if err := checkModelHeader(filepath.Join(w.ModelDir, m.Path)); err != nil {
		return err
	}
	err := verifyFile(ctx, w.ModelDir, m.File)
	if errors.Is(err, errMismatch) { // açılamayan veya okunamayan dosya bozuk sayılmaz
		return core.CodedErrorf(core.CodeModelCorrupt, core.KindNotReady, "%w", err)
	}
	return err
}

// Close süreç açık tutulmadığı için bir şey yapmaz.
func (w *Whisper) Close() error { return nil }

// Transcribe sesi yazıya çevirir. İngilizceye çeviri seçeneği motora yalnız
// Req.Translate ile verilir.
// Req.Timeout yalnız motor sürecini kapsar; dosya doğrulaması buna girmez.
func (w *Whisper) Transcribe(ctx context.Context, req Request) (*Result, error) {
	if err := req.validate(); err != nil {
		return nil, err
	}
	if err := w.verifyEngine(ctx); err != nil {
		return nil, err
	}
	if err := w.Load(ctx, req.Model); err != nil {
		return nil, err
	}
	dir, release, err := w.workDir()
	if err != nil {
		return nil, err
	}
	defer release() // ses ve metin hata ve iptalde de silinir

	const input = "input.wav"
	if err := os.WriteFile(filepath.Join(dir, input), audio.EncodeWAV(req.Audio), 0o600); err != nil {
		return nil, core.Errorf(core.KindInternal, "geçici ses yazılamadı: %w", err)
	}
	m, _ := w.Manifest.model(req.Model)
	model, err := asciiPath(dir, filepath.Join(w.ModelDir, m.Path))
	if err != nil {
		return nil, err
	}
	args := []string{"-m", model, "-l", req.Language, "-t", strconv.Itoa(req.Threads), "-ng", "-oj"}
	if req.Translate {
		args = append(args, "-tr")
	}
	if req.Prompt != "" {
		args = append(args, "--prompt", req.Prompt)
	}
	for i := 0; i < req.Runs; i++ {
		args = append(args, "-f", input, "-of", outName(i))
	}
	proc, err := core.Run(ctx, core.Command{Path: w.exe(), Args: args, Dir: dir, Timeout: req.Timeout})
	if err != nil {
		if proc != nil && core.KindOf(err) == core.KindEngine {
			if line := lastErrorLine(proc.Stderr); line != "" {
				err = core.Errorf(core.KindEngine, "%w; motor: %s", err, line)
			}
		}
		return nil, err
	}

	res := &Result{Total: proc.Duration, Load: loadTime(proc.Stderr), CPU: proc.CPU, PeakRAM: proc.PeakRAM}
	// Motor her çağrının çıktı dosyasını o çağrı bitince yazar; dosyaların son
	// yazılma anları soğuk ve sıcak çağrıları ayırır.
	prev := proc.Started
	for i := 0; i < req.Runs; i++ {
		st, err := os.Stat(filepath.Join(dir, outName(i)+".json"))
		if err != nil {
			return nil, core.Errorf(core.KindEngine, "motor çıktı üretmedi; motor: %s", lastErrorLine(proc.Stderr))
		}
		res.Runs = append(res.Runs, max(0, st.ModTime().Sub(prev)))
		prev = st.ModTime()
	}
	for i := 0; i < req.Runs; i++ {
		t, err := readTranscript(filepath.Join(dir, outName(i)+".json"), req.Translate)
		if err != nil {
			return nil, err
		}
		if i == 0 {
			res.Transcript = t
		} else if t.Text != res.Transcript.Text {
			res.TextVaries = true
		}
	}
	if res.Transcript.Text == "" {
		return nil, core.CodedErrorf(core.CodeNoSpeech, core.KindInput, "seste konuşma bulunamadı")
	}
	return res, nil
}

func outName(i int) string { return "out" + strconv.Itoa(i) }

const (
	workPrefix = "stt-"
	// Bu önekli klasörün sahibi, iş sürerken yanındaki ".lock" dosyasını kilitli
	// tutar. Önek ayrıdır, çünkü kilit bilmeyen eski sürümün klasörü boşta sanılmamalı.
	ownedPrefix = workPrefix + "kilit-"
)

func workLock(dir string) string { return dir + ".lock" }

// workDir bu çağrıya özel boş klasör açar; çökme sonrası kalan klasörleri siler.
// release klasörü siler ve kilidi bırakır. Kilit klasörden önce alınır, sonra
// bırakılır; başka bir süreç klasörü hiçbir an sahipsiz görmez.
func (w *Whisper) workDir() (dir string, release func(), err error) {
	if err := os.MkdirAll(w.TempDir, 0o700); err != nil {
		return "", nil, core.Errorf(core.KindInternal, "geçici klasör açılamadı: %w", err)
	}
	w.CleanTemp()
	dir = filepath.Join(w.TempDir, ownedPrefix+core.NewID())
	unlock, err := core.LockFile(workLock(dir), 0)
	if err != nil {
		return "", nil, core.Errorf(core.KindInternal, "geçici klasör kilitlenemedi: %w", err)
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		unlock()
		return "", nil, core.Errorf(core.KindInternal, "geçici klasör açılamadı: %w", err)
	}
	return dir, func() { _ = os.RemoveAll(dir); unlock() }, nil
}

// CleanTemp çökme sonrası kalan, ses ve metin içerebilen çalışma klasörlerini
// siler. Kilidi tutulan klasör süren bir işindir, yaşı ne olursa olsun ona
// dokunmaz. Sahibi kilitten anlaşılamayan klasörü ancak bir günden eskiyse siler.
func (w *Whisper) CleanTemp() {
	entries, _ := os.ReadDir(w.TempDir)
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), workPrefix) {
			continue
		}
		dir := filepath.Join(w.TempDir, e.Name())
		if strings.HasPrefix(e.Name(), ownedPrefix) {
			unlock, err := core.LockFile(workLock(dir), 0)
			if err == nil {
				_ = os.RemoveAll(dir)
				unlock()
				continue
			}
			if core.KindOf(err) == core.KindTimeout {
				continue
			}
		}
		if st, err := e.Info(); err == nil && time.Since(st.ModTime()) > 24*time.Hour {
			_ = os.RemoveAll(dir)
		}
	}
}

// asciiPath modelin, çalışma klasörüne göre yalnız ASCII harf içeren yolunu
// verir. whisper.cpp argümanları sistem kod sayfasıyla okuduğundan kullanıcı
// adındaki Türkçe harfler bozulabilir; göreli yol bunu önler.
func asciiPath(dir, target string) (string, error) {
	if rel, err := filepath.Rel(dir, target); err == nil && isASCII(rel) {
		return rel, nil
	}
	const link = "model.bin"
	if err := os.Link(target, filepath.Join(dir, link)); err != nil {
		return "", core.Errorf(core.KindNotReady, "model yolu motora verilemiyor; modeli yalnız İngilizce harfli bir klasöre koyun: %w", err)
	}
	return link, nil
}

func isASCII(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return r > 127 }) < 0
}

var loadTimeRE = regexp.MustCompile(`load time\s*=\s*([0-9.]+)\s*ms`)

func loadTime(stderr []byte) time.Duration {
	m := loadTimeRE.FindSubmatch(stderr)
	if m == nil {
		return 0
	}
	ms, err := strconv.ParseFloat(string(m[1]), 64)
	if err != nil {
		return 0
	}
	return time.Duration(ms * float64(time.Millisecond))
}

// lastErrorLine motorun son hata satırını bulur. Yalnız hata bildiren satırlar
// alınır; böylece transkript hata iletisine karışmaz.
func lastErrorLine(stderr []byte) string {
	lines := strings.Split(strings.ToValidUTF8(string(stderr), "?"), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		l := strings.TrimSpace(lines[i])
		low := strings.ToLower(l)
		if strings.Contains(low, "error") || strings.Contains(low, "failed") || strings.Contains(low, "invalid") {
			if r := []rune(l); len(r) > 300 {
				l = string(r[:300])
			}
			return l
		}
	}
	return ""
}

// soundTagRE yalnız "[Bell]", "[BLANK_AUDIO]" gibi ses etiketlerinden oluşan
// parçayı bulur. Yanında başka metin olan parça gerçek konuşma olabileceğinden
// olduğu gibi kalır; harf içermeyen köşeli parantez ("[0]") etiket sayılmaz.
var soundTagRE = regexp.MustCompile(`^\s*(\[[^\[\]]*\p{L}[^\[\]]*\]\s*)+$`)

func readTranscript(path string, translate bool) (Transcript, error) {
	fail := func(err error) (Transcript, error) {
		return Transcript{}, core.Errorf(core.KindEngine, "motor çıktısı okunamadı: %w", err)
	}
	f, err := os.Open(path)
	if err != nil {
		return fail(err)
	}
	defer f.Close()
	var out struct {
		Params struct {
			Translate bool `json:"translate"`
		} `json:"params"`
		Result struct {
			Language string `json:"language"`
		} `json:"result"`
		Transcription []struct {
			Offsets struct {
				From int64 `json:"from"`
				To   int64 `json:"to"`
			} `json:"offsets"`
			Text string `json:"text"`
		} `json:"transcription"`
	}
	if err := json.NewDecoder(io.LimitReader(f, 64<<20)).Decode(&out); err != nil {
		return fail(err)
	}
	if out.Params.Translate && !translate {
		return Transcript{}, core.Errorf(core.KindEngine, "motor istenmeden çeviri yaptı; sonuç kullanılmadı")
	}
	if translate && !out.Params.Translate {
		return Transcript{}, core.Errorf(core.KindEngine, "motor istenen çeviriyi yapmadı; sonuç kullanılmadı")
	}
	t := Transcript{Language: out.Result.Language, Segments: []Segment{}}
	var b strings.Builder
	for _, s := range out.Transcription {
		if soundTagRE.MatchString(s.Text) {
			continue
		}
		b.WriteString(s.Text)
		t.Segments = append(t.Segments, Segment{StartMS: s.Offsets.From, EndMS: s.Offsets.To, Text: strings.TrimSpace(s.Text)})
	}
	t.Text = strings.TrimSpace(b.String())
	return t, nil
}
