package stt

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"echoink/internal/audio"
	"echoink/internal/core"
)

// Test ikilisi, whisper-cli'nin argüman ve çıktı biçimini taklit eden yardımcı
// süreç olarak da çalışır. Bu testler gerçek motorun doğruluğunu göstermez.
func TestMain(m *testing.M) {
	mode := os.Getenv("ECHOINK_FAKE_WHISPER")
	if mode == "" {
		os.Exit(m.Run())
	}
	if len(os.Args) == 2 && os.Args[1] == "--help" {
		os.Exit(0)
	}
	if mode == "own" { // iş sürdüren başka bir Echoink süreci; klasör yolunu yazar
		dir, _, err := (&Whisper{TempDir: os.Args[1]}).workDir()
		if err != nil {
			os.Exit(1)
		}
		_ = os.WriteFile(filepath.Join(dir, "input.wav"), []byte("ses"), 0o600)
		fmt.Println(dir)
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	fakeWhisper(mode)
}

func fakeWhisper(mode string) {
	lang, translate := "", "false"
	var files, outs []string
	for i := 1; i < len(os.Args); i++ {
		switch os.Args[i] {
		case "-m":
			i++
			if _, err := os.Stat(os.Args[i]); err != nil || !isASCII(os.Args[i]) {
				fmt.Fprintln(os.Stderr, "error: failed to open model")
				os.Exit(3)
			}
		case "-l":
			i++
			lang = os.Args[i]
		case "-f":
			i++
			files = append(files, os.Args[i])
		case "-of":
			i++
			outs = append(outs, os.Args[i])
		case "-t":
			i++
		case "--prompt":
			i++
			if os.Args[i] != "Python, GitHub" {
				os.Exit(5)
			}
		case "-ng", "-oj":
		case "-tr": // istenmeden verilirse çıktıdaki işaret yüzünden her test bozulur
			translate = "true"
		default: // beklenmeyen her seçenek hatadır
			fmt.Fprintln(os.Stderr, "error: unknown argument:", os.Args[i])
			os.Exit(1)
		}
	}
	switch mode {
	case "hang":
		time.Sleep(time.Minute)
	case "crash":
		fmt.Fprintln(os.Stderr, "gizli transkript satırı\nerror: failed to initialize whisper context\ngizli son satır")
		os.Exit(3)
	case "silent-fail":
		fmt.Fprintln(os.Stderr, "error: failed to read audio file")
		os.Exit(0)
	}
	text := `{"offsets":{"from":0,"to":900},"text":" Işık açık,"},{"offsets":{"from":900,"to":1500},"text":" çağrı bitti."}`
	switch mode {
	case "blank":
		text = `{"offsets":{"from":0,"to":900},"text":" [BLANK_AUDIO]"}`
	case "bell":
		text = `{"offsets":{"from":0,"to":900},"text":" [Bell] [Müzik çalıyor]"}`
	case "mixed":
		text = `{"offsets":{"from":0,"to":500},"text":" [Bell]"},{"offsets":{"from":500,"to":900},"text":" [Not] listeyi aç, dizi[0]."}`
	case "detect-de": // yalnız "-l auto" ile algılanan dili bildirir
		if lang == "auto" {
			lang = "de"
		}
	case "translate":
		translate = "true"
	case "no-translate":
		translate = "false"
	}
	time.Sleep(200 * time.Millisecond) // model yükleme
	for i := range files {
		if _, err := audio.ReadWAV(files[i]); err != nil {
			os.Exit(4)
		}
		if mode == "varies" && i == 1 {
			text = `{"offsets":{"from":0,"to":900},"text":" Başka metin."}`
		}
		time.Sleep(30 * time.Millisecond)
		os.WriteFile(outs[i]+".json", []byte(`{"params":{"translate":`+translate+`},"result":{"language":"`+lang+`"},"transcription":[`+text+`]}`), 0o600)
	}
	// Gerçek motor (b5907) süre satırlarını çağrı başına değil, sonda bir kez yazar.
	fmt.Fprintln(os.Stderr, "whisper_print_timings:     load time =   123.50 ms")
	os.Exit(0)
}

func sum(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

func modelBytes(vocab uint32) []byte {
	b := binary.LittleEndian.AppendUint32(nil, ggmlMagic)
	return append(binary.LittleEndian.AppendUint32(b, vocab), "gövde"...)
}

func setup(t *testing.T, mode string) *Whisper {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(t.TempDir(), "Işıl Öğün")
	w, err := NewWhisper(home)
	if err != nil {
		t.Fatal(err)
	}
	w.Manifest = Manifest{}
	w.Manifest.Engine.Files = []File{{Path: "fake.exe", SHA256: sum(data)}}
	write(t, filepath.Join(w.EngineDir, "fake.exe"), data)
	for name, vocab := range map[string]uint32{"tiny": 51865, "tiny.en": 51864} {
		b := modelBytes(vocab)
		write(t, filepath.Join(w.ModelDir, name+".bin"), b)
		w.Manifest.Models.Files = append(w.Manifest.Models.Files, Model{name, File{name + ".bin", sum(b)}})
	}
	t.Setenv("ECHOINK_FAKE_WHISPER", mode)
	return w
}

func write(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o700); err != nil {
		t.Fatal(err)
	}
}

func request() Request {
	s := make([]float32, audio.SampleRate)
	for i := range s {
		s[i] = float32(0.5 * math.Sin(float64(i)/10))
	}
	return Request{Audio: audio.Clip{Samples: s}, Model: "tiny", Language: "tr", Threads: 2, Runs: 1, Timeout: 30 * time.Second}
}

func assertTempEmpty(t *testing.T, w *Whisper) {
	t.Helper()
	if e, _ := os.ReadDir(w.TempDir); len(e) != 0 {
		t.Errorf("geçici dosya kaldı: %v", e)
	}
}

func TestTranscribe(t *testing.T) {
	w := setup(t, "ok")
	if h := w.Health(context.Background()); !h.Ready {
		t.Fatalf("motor hazır değil: %s", h.Detail)
	}
	req := request()
	req.Runs = 3
	res, err := w.Transcribe(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if res.Transcript.Text != "Işık açık, çağrı bitti." || res.Transcript.Language != "tr" || len(res.Transcript.Segments) != 2 {
		t.Errorf("transkript = %+v", res.Transcript)
	}
	if res.Load != 123500*time.Microsecond || res.PeakRAM == 0 {
		t.Errorf("yükleme %v, bellek %d", res.Load, res.PeakRAM)
	}
	if len(res.Runs) != 3 {
		t.Fatalf("çalıştırma sayısı %d", len(res.Runs))
	}
	var total time.Duration
	for i, d := range res.Runs {
		if d < 15*time.Millisecond {
			t.Errorf("çalıştırma %d = %v", i, d)
		}
		total += d
	}
	if res.Runs[0] < 200*time.Millisecond || total > res.Total {
		t.Errorf("soğuk çağrı yüklemeyi içermeli, toplam süreyi aşmamalı: %v (toplam %v)", res.Runs, res.Total)
	}
	if res.TextVaries {
		t.Error("aynı metinler farklı sayıldı")
	}
	assertTempEmpty(t, w)
}

func TestGermanChosenOrDetected(t *testing.T) {
	for _, lang := range []string{"de", "auto"} {
		req := request()
		req.Language = lang
		res, err := setup(t, "detect-de").Transcribe(context.Background(), req)
		if err != nil {
			t.Fatalf("%s: %v", lang, err)
		}
		if res.Transcript.Language != "de" {
			t.Errorf("%s: dil = %q", lang, res.Transcript.Language)
		}
	}
}

func TestTranslateOnlyWhenAsked(t *testing.T) {
	for _, c := range []struct {
		mode string
		ask  bool
		want core.Kind
	}{
		{"ok", true, ""},
		{"no-translate", true, core.KindEngine},
		{"translate", false, core.KindEngine},
	} {
		req := request()
		req.Translate = c.ask
		if _, err := setup(t, c.mode).Transcribe(context.Background(), req); core.KindOf(err) != c.want {
			t.Errorf("%s, istek %v: %v", c.mode, c.ask, err)
		}
	}
}

func TestTranscribeReportsDifferentTexts(t *testing.T) {
	w := setup(t, "varies")
	req := request()
	req.Runs = 2
	res, err := w.Transcribe(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if !res.TextVaries || res.Transcript.Text != "Işık açık, çağrı bitti." {
		t.Errorf("sonuç = %+v", res)
	}
}

func TestSoundTagsAreDroppedButSpeechStays(t *testing.T) {
	w := setup(t, "mixed")
	req := request()
	req.Prompt, _, _ = WordPrompt([]string{"Python", "ışık", "GitHub"})
	res, err := w.Transcribe(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if res.Transcript.Text != "[Not] listeyi aç, dizi[0]." {
		t.Errorf("metin = %q", res.Transcript.Text)
	}
}

func TestWordPromptKeepsWhatFits(t *testing.T) {
	long, big := strings.Repeat("a", 590), strings.Repeat("b", 601)
	prompt, unsupported, overflow := WordPrompt([]string{"ışık", long, big, "Python", "GitHub", "Go"})
	// 590 + ", " + "Python" = 598; "GitHub" ve "Go" artık sığmaz.
	if prompt != long+", Python" || !slices.Equal(unsupported, []string{"ışık"}) || !slices.Equal(overflow, []string{big, "GitHub", "Go"}) {
		t.Errorf("ipucu %q, desteklenmeyen %q, sığmayan %q", prompt, unsupported, overflow)
	}
	if w := WordWarnings(unsupported, overflow); len(w) != 2 || !strings.Contains(w[0], "ışık") || !strings.Contains(w[1], "GitHub") {
		t.Errorf("uyarılar = %q", w)
	}
	if prompt, _, _ := WordPrompt([]string{strings.Repeat("c", 600)}); len(prompt) != 600 {
		t.Errorf("sınırdaki kelime alınmadı: %d", len(prompt))
	}
	if w := WordWarnings(nil, nil); len(w) != 0 {
		t.Errorf("boş uyarı = %q", w)
	}
}

func TestCleanTempKeepsRecentAndForeignFolders(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a [b] ğ") // [ ] kalıp sayılmamalı
	w := &Whisper{TempDir: dir}
	w.CleanTemp() // klasör yokken sorun çıkarmaz ve oluşturmaz
	if _, err := os.Stat(dir); err == nil {
		t.Fatal("klasör oluştu")
	}
	old := time.Now().Add(-25 * time.Hour)
	for _, name := range []string{"stt-eski", "stt-yeni", "baska"} {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(p, 0o700); err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(p, "input.wav"), []byte("x"))
		if name != "stt-yeni" {
			if err := os.Chtimes(p, old, old); err != nil {
				t.Fatal(err)
			}
		}
	}
	w.CleanTemp()
	left, _ := os.ReadDir(dir)
	if len(left) != 2 || left[0].Name() != "baska" || left[1].Name() != "stt-yeni" {
		t.Errorf("kalan = %v", left)
	}
}

// Kilidi gerçekten başka bir süreç tutar; süreç öldürülünce klasör sahipsiz kalır.
func TestCleanTempRespectsOtherProcess(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	w := &Whisper{TempDir: filepath.Join(t.TempDir(), "geçici ğ")}
	cmd := exec.Command(exe, w.TempDir)
	cmd.Env = append(os.Environ(), "ECHOINK_FAKE_WHISPER=own")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	kill := sync.OnceFunc(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	defer kill()
	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	dir := strings.TrimSpace(line)
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(dir, old, old); err != nil {
		t.Fatal(err)
	}
	w.CleanTemp()
	if _, err := os.Stat(filepath.Join(dir, "input.wav")); err != nil {
		t.Fatalf("süren işin sesi silindi: %v", err)
	}
	kill()
	now := time.Now()
	if err := os.Chtimes(dir, now, now); err != nil {
		t.Fatal(err)
	}
	w.CleanTemp()
	assertTempEmpty(t, w)
}

func TestCleanTempKeepsRunningTranscription(t *testing.T) {
	w := setup(t, "hang")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := w.Transcribe(ctx, request()); done <- err }()
	find := func() []string {
		var found []string
		entries, _ := os.ReadDir(w.TempDir)
		for _, e := range entries {
			p := filepath.Join(w.TempDir, e.Name(), "input.wav")
			if _, err := os.Stat(p); err == nil {
				found = append(found, p)
			}
		}
		return found
	}
	for end := time.Now().Add(20 * time.Second); len(find()) == 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("iş başlamadı")
		}
	}
	(&Whisper{TempDir: w.TempDir}).CleanTemp()
	if len(find()) != 1 {
		t.Error("süren işin sesi silindi")
	}
	cancel()
	if err := <-done; core.KindOf(err) != core.KindCanceled {
		t.Errorf("err = %v", err)
	}
	assertTempEmpty(t, w)
}

func TestLoadCodes(t *testing.T) {
	w := setup(t, "ok")
	model := filepath.Join(w.ModelDir, "tiny.bin")
	check := func(name, want string) {
		t.Helper()
		if err := w.Load(context.Background(), "tiny"); core.CodeOf(err) != want {
			t.Errorf("%s: %v (%s), beklenen %q", name, err, core.CodeOf(err), want)
		}
	}
	check("sağlam", "")
	write(t, model, append(modelBytes(51865), 'x'))
	check("özeti tutmayan", "model_corrupt")
	write(t, model, []byte("yarım"))
	check("başlığı bozuk", "model_corrupt")
	// Başka programın kilitlediği dosya bozuk sayılmamalı; yeniden indirmek çözmez.
	unlock, err := core.LockFile(model, 0)
	if err != nil {
		t.Fatal(err)
	}
	check("kilitli", "not_ready")
	unlock() // dosyayı da siler
	check("eksik", "model_missing")
}

func TestUnlistedDLLBlocksEngine(t *testing.T) {
	w := setup(t, "ok")
	write(t, filepath.Join(w.EngineDir, "ggml-yabanci.DLL"), []byte("x"))
	if h := w.Health(context.Background()); h.Ready || !strings.Contains(h.Detail, "ggml-yabanci") {
		t.Errorf("health = %+v", h)
	}
}

func TestTranscribeEngineFailures(t *testing.T) {
	for mode, want := range map[string]core.Kind{
		"crash": core.KindEngine, "silent-fail": core.KindEngine,
		"translate": core.KindEngine, "blank": core.KindInput,
		"bell": core.KindInput,
	} {
		t.Run(mode, func(t *testing.T) {
			w := setup(t, mode)
			_, err := w.Transcribe(context.Background(), request())
			if core.KindOf(err) != want {
				t.Fatalf("err = %v (%s)", err, core.KindOf(err))
			}
			if strings.Contains(err.Error(), "gizli") {
				t.Errorf("hata iletisine transkript karıştı: %v", err)
			}
			if mode == "crash" && !strings.Contains(err.Error(), "failed to initialize") {
				t.Errorf("motorun nedeni kayboldu: %v", err)
			}
			assertTempEmpty(t, w)
		})
	}
}

func TestTranscribeCancelAndTimeout(t *testing.T) {
	w := setup(t, "hang")
	req := request()
	req.Timeout = 300 * time.Millisecond
	if _, err := w.Transcribe(context.Background(), req); core.KindOf(err) != core.KindTimeout {
		t.Errorf("zaman aşımı: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(300*time.Millisecond, cancel)
	if _, err := w.Transcribe(ctx, request()); core.KindOf(err) != core.KindCanceled {
		t.Errorf("iptal: %v", err)
	}
	assertTempEmpty(t, w)
}

func TestTranscribeRejectsBadModelsAndRequests(t *testing.T) {
	w := setup(t, "ok")
	model := filepath.Join(w.ModelDir, "tiny.bin")
	try := func(name string, want core.Kind, change func(*Request)) {
		t.Helper()
		req := request()
		change(&req)
		if _, err := w.Transcribe(context.Background(), req); core.KindOf(err) != want {
			t.Errorf("%s: err = %v (%s), beklenen %s", name, err, core.KindOf(err), want)
		}
	}
	try(".en modeli", core.KindNotReady, func(r *Request) { r.Model = "tiny.en" })
	try("listede olmayan model", core.KindNotReady, func(r *Request) { r.Model = "large" })
	try("desteklenmeyen dil", core.KindUsage, func(r *Request) { r.Language = "es" })
	try("sıfır iş parçacığı", core.KindUsage, func(r *Request) { r.Threads = 0 })
	try("sessiz ses", core.KindInput, func(r *Request) { r.Audio.Samples = make([]float32, 16000) })

	write(t, model, append(modelBytes(51865), 'x'))
	try("değişmiş model", core.KindNotReady, func(*Request) {})
	write(t, model, []byte("<html>indirme hatası</html>"))
	try("model olmayan dosya", core.KindNotReady, func(*Request) {})
	os.Remove(model)
	try("eksik model", core.KindNotReady, func(*Request) {})
}

func TestModifiedEngineIsNotStarted(t *testing.T) {
	w := setup(t, "ok")
	write(t, w.exe(), []byte("başka program"))
	if h := w.Health(context.Background()); h.Ready || !strings.Contains(h.Detail, "SHA-256") {
		t.Errorf("health = %+v", h)
	}
	if _, err := w.Transcribe(context.Background(), request()); core.KindOf(err) != core.KindNotReady {
		t.Errorf("err = %v", err)
	}
}

func TestASCIIPathLinksModelOutsideHome(t *testing.T) {
	root := t.TempDir()
	dir, target := filepath.Join(root, "is"), filepath.Join(root, "Çöğ", "m.bin")
	write(t, target, []byte("model"))
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	p, err := asciiPath(dir, target)
	if err != nil || !isASCII(p) {
		t.Fatalf("yol = %q, err = %v", p, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, p)); string(b) != "model" {
		t.Errorf("içerik = %q", b)
	}
}

func TestDefaultManifestIsWellFormed(t *testing.T) {
	m, err := DefaultManifest()
	if err != nil {
		t.Fatal(err)
	}
	files := append([]File{}, m.Engine.Files...)
	for _, x := range m.Models.Files {
		if strings.Contains(x.Path, ".en") {
			t.Errorf("İngilizce model sabitlenmiş: %s", x.Path)
		}
		files = append(files, x.File)
	}
	for _, f := range files {
		if b, err := hex.DecodeString(f.SHA256); err != nil || len(b) != 32 || !filepath.IsLocal(f.Path) {
			t.Errorf("geçersiz kayıt: %+v", f)
		}
	}
}
