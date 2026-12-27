package app

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"echoink/internal/audio"
	"echoink/internal/core"
	"echoink/internal/tts"
)

const fakeEnv = "ECHOINK_FAKE_WORKER" // değeri: yükleme isteği gelince oluşturulacak dosya

// Test ikilisi worker protokolünü taklit eden süreç olarak da çalışır; gerçek
// motorun ses ürettiğini göstermez.
func TestMain(m *testing.M) {
	if mark := os.Getenv(fakeEnv); mark != "" {
		fakeWorker(mark)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func fakeWorker(mark string) {
	say := func(v map[string]any) {
		b, _ := json.Marshal(v)
		fmt.Println(string(b))
	}
	say(map[string]any{"event": "ready", "protocol": 1})
	waiting := any(nil)
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		var m map[string]any
		if json.Unmarshal(in.Bytes(), &m) != nil {
			os.Exit(9)
		}
		id := m["id"]
		switch m["op"] {
		case "load":
			_ = os.WriteFile(mark, nil, 0o600)
			if m["device"] == "cpu" { // bu taklitte CPU yüklemesi hiç bitmez
				continue
			}
			say(map[string]any{"id": id, "ok": true, "device": m["device"]})
		case "synthesize":
			say(map[string]any{"event": "progress", "id": id, "chunk": 1, "chunks": 1})
			if m["text"] == "bekle" {
				waiting = id
				continue
			}
			_ = os.WriteFile(m["output"].(string), []byte("ses"), 0o600)
			say(map[string]any{"id": id, "ok": true, "chunks": 1, "elapsed_seconds": 0.5, "audio_seconds": 1.5, "sample_rate": 24000})
		case "cancel":
			say(map[string]any{"id": waiting, "ok": false, "error": map[string]any{"kind": "canceled", "message": "iptal"}})
			say(map[string]any{"id": id, "ok": true, "found": true})
		case "shutdown":
			return
		}
	}
}

// openWithWorker taklit worker'lı bir App açar; mark yükleme başlayınca oluşur.
func openWithWorker(t *testing.T) (a *App, dir, mark string) {
	t.Helper()
	a, dir = open(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	a.speech.Worker = filepath.Join(a.Home(), "workers", "worker.py")
	put(t, a.speech.Python, data)
	put(t, a.speech.Worker, nil)
	put(t, filepath.Join(a.Home(), "workers", "model.json"), []byte(`{"engine_version":"1.2","revision":"abc","files":[{"name":"m.bin","size":5}]}`))
	put(t, filepath.Join(a.speech.Models, "abc", "m.bin"), []byte("model"))
	put(t, filepath.Join(filepath.Dir(filepath.Dir(a.speech.Python)), "site-packages", "x"), nil)
	mark = filepath.Join(dir, "yükleniyor")
	t.Setenv(fakeEnv, mark)
	return a, dir, mark
}

func put(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o700); err != nil {
		t.Fatal(err)
	}
}

func wait(t *testing.T, what string, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(30 * time.Second):
		t.Fatalf("%s bitmedi", what)
		return nil
	}
}

func addVoice(t *testing.T, a *App, dir, name string) {
	t.Helper()
	if _, err := a.AddVoice(NewVoice{Name: name, Language: "tr", Sample: sample(t, dir, 6), Consent: true}); err != nil {
		t.Fatal(err)
	}
}

// "Model yükleniyor" yalnız model bellekte değilken bildirilir.
func TestSpeakReportsLoadingOnlyWhenModelLoads(t *testing.T) {
	a, dir, _ := openWithWorker(t)
	speak := func(when string, want ...Stage) {
		t.Helper()
		var got []Stage
		_, err := a.Speak(context.Background(), TTSRequest{
			Text: "Merhaba", Language: "tr", Voice: BuiltinVoice, Device: "cuda", Output: filepath.Join(dir, "ses.wav"),
			Progress: func(p Progress) {
				if p.Stage != StageGenerating {
					got = append(got, p.Stage)
				}
			},
		})
		if err != nil {
			t.Fatalf("%s: %v", when, err)
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s: aşamalar = %v, beklenen %v", when, got, want)
		}
	}
	speak("ilk üretim", "queued", "starting", "loading")
	speak("model bellekteyken", "queued", "starting")
	if err := a.UnloadSpeech(); err != nil {
		t.Fatal(err)
	}
	speak("bellekten atıldıktan sonra", "queued", "starting", "loading")
}

// Süren ve sırada bekleyen üretim; kapatma, bellekten atma veya profil silme ile
// iptal hatası verir ve çıktı bırakmaz.
func TestSpeakIsCanceledFromOtherGoroutine(t *testing.T) {
	for name, tc := range map[string]struct {
		stop   func(*App) error
		queued bool // sırada bekleyen de kesilir
	}{
		"Close":        {(*App).Close, true},
		"UnloadSpeech": {(*App).UnloadSpeech, false},
		"RemoveVoice":  {func(a *App) error { return a.RemoveVoice("Ses") }, true},
	} {
		t.Run(name, func(t *testing.T) {
			a, dir, _ := openWithWorker(t)
			addVoice(t, a, dir, "Ses")
			speak := func(file string, stage Stage) (string, <-chan error) {
				out := filepath.Join(dir, file)
				reached, done := make(chan error, 1), make(chan error, 1)
				var once sync.Once
				go func() {
					_, err := a.Speak(context.Background(), TTSRequest{Text: "bekle", Voice: "Ses", Output: out, Progress: func(p Progress) {
						if p.Stage == stage {
							once.Do(func() { reached <- nil })
						}
					}})
					done <- err
				}()
				wait(t, "üretimin başlaması", reached)
				return out, done
			}
			first, firstDone := speak("ilk.wav", StageGenerating)
			outs, dones := []string{first}, []<-chan error{firstDone}
			if tc.queued {
				second, secondDone := speak("ikinci.wav", StageQueued)
				outs, dones = append(outs, second), append(dones, secondDone)
			}
			if err := tc.stop(a); err != nil {
				t.Errorf("%s: %v", name, err)
			}
			for i, done := range dones {
				if err := wait(t, "Speak", done); core.KindOf(err) != core.KindCanceled {
					t.Errorf("Speak %d = %v", i, err)
				}
				if _, err := os.Stat(outs[i]); !os.IsNotExist(err) {
					t.Errorf("çıktı kaldı: %s", outs[i])
				}
			}
			// Yalnız kapatılan App yeni iş almaz.
			_, err := a.Speak(context.Background(), TTSRequest{Text: "devam", Voice: BuiltinVoice, Output: filepath.Join(dir, "son.wav")})
			if closed := name == "Close"; closed && core.KindOf(err) != core.KindCanceled || !closed && err != nil {
				t.Errorf("sonraki Speak = %v", err)
			}
		})
	}
}

func TestUnloadSpeechDuringLoadIsCancel(t *testing.T) {
	a, dir, mark := openWithWorker(t)
	done := make(chan error, 1)
	go func() {
		_, err := a.Speak(context.Background(), TTSRequest{Text: "a", Device: tts.DeviceCPU, Output: filepath.Join(dir, "a.wav")})
		done <- err
	}()
	for end := time.Now().Add(30 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(mark); err == nil {
			break
		}
		if time.Now().After(end) {
			t.Fatal("yükleme başlamadı")
		}
	}
	if err := a.UnloadSpeech(); err != nil {
		t.Error(err)
	}
	if err := wait(t, "Speak", done); core.KindOf(err) != core.KindCanceled {
		t.Errorf("Speak = %v", err)
	}
}

func TestVoiceChangesWithBrokenSettings(t *testing.T) {
	a, dir := open(t)
	addVoice(t, a, dir, "Ses")
	file := filepath.Join(a.Home(), "config", "settings.json")
	put(t, file, []byte("{bozuk"))
	if p, warnings, err := a.RenameVoiceWithWarnings("Ses", "Yeni"); err != nil || p.Name != "Yeni" || len(warnings) != 1 {
		t.Errorf("ad değiştirme: %+v, %q, %v", p, warnings, err)
	}
	if warnings, err := a.RemoveVoiceWithWarnings("Yeni"); err != nil || len(warnings) != 1 {
		t.Errorf("silme: %q, %v", warnings, err)
	}
	if list, err := a.Voices(); err != nil || len(list) != 0 {
		t.Errorf("profil silinmedi: %+v, %v", list, err)
	}
	addVoice(t, a, dir, "Eski yol")
	if err := a.RemoveVoice("Eski yol"); err != nil {
		t.Errorf("yapılan silme hata döndü: %v", err)
	}
	if err := a.SaveSettings(Settings{Language: "tr", STTModel: "base", TTSDevice: "cpu"}); core.KindOf(err) != core.KindInput {
		t.Errorf("SaveSettings = %v", err)
	}
	if b, _ := os.ReadFile(file); string(b) != "{bozuk" {
		t.Errorf("bozuk dosya ezildi: %q", b)
	}
	if _, backup, err := a.ResetSettings(); err != nil || backup == "" {
		t.Errorf("sıfırlama: %q, %v", backup, err)
	}
	if _, err := a.Settings(); err != nil {
		t.Errorf("sıfırlama sonrası: %v", err)
	}
}

func TestConcurrentCalls(t *testing.T) {
	a, dir := open(t)
	addVoice(t, a, dir, "Ses")
	var wg sync.WaitGroup
	run := func(f func() error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := f(); err != nil {
				t.Error(err)
			}
		}()
	}
	for range 5 {
		run(func() error { _, err := a.UpdateSettings(func(s *Settings) { s.Language = "fr" }); return err })
		run(func() error { _, err := a.UpdateSettings(func(s *Settings) { s.TTSDevice = "cpu" }); return err })
		run(func() error { _, err := a.UpdateSettings(func(s *Settings) { s.STTModel = "tiny" }); return err })
		run(func() error { _, err := a.Settings(); return err })
		run(func() error { _, err := a.Voices(); return err })
	}
	run(func() error { _, err := a.RenameVoice("Ses", "Yeni"); return err })
	wg.Wait()
	if s, err := a.Settings(); err != nil || s != (Settings{Language: "fr", TTSDevice: "cpu", STTModel: "tiny"}) {
		t.Errorf("kayıp değişiklik: %+v, %v", s, err)
	}
}

func TestLongWordListOnlyWarns(t *testing.T) {
	a, _ := open(t)
	var words []string
	for i := range 300 {
		words = append(words, fmt.Sprintf("Kelime%d", i))
	}
	if err := a.SaveWords(words); err != nil {
		t.Fatal(err)
	}
	r, out, err := a.sttRequest(STTRequest{})
	if err != nil || len(out.Warnings) != 1 || len(r.Prompt) > 600 || !strings.Contains(r.Prompt, "Kelime0") {
		t.Errorf("ipucu %d karakter, uyarılar %q, %v", len(r.Prompt), out.Warnings, err)
	}
}

func open(t *testing.T) (*App, string) {
	t.Helper()
	dir := t.TempDir()
	a, err := OpenAt(filepath.Join(dir, "Veri ğ"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	return a, dir
}

// sample yapay bir tondur; kimsenin sesi değildir.
func sample(t *testing.T, dir string, seconds int) string {
	t.Helper()
	s := make([]float32, seconds*audio.SampleRate)
	for i := range s {
		s[i] = float32(0.5 * math.Sin(float64(i)/10))
	}
	path := filepath.Join(dir, "örnek.wav")
	if err := os.WriteFile(path, audio.EncodeWAV(audio.Clip{Samples: s}), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestVoiceLifecycle(t *testing.T) {
	a, dir := open(t)
	v := NewVoice{Name: "Işıl Sesi", Language: "tr", Sample: sample(t, dir, 6)}
	if _, err := a.AddVoice(v); core.KindOf(err) != core.KindUsage {
		t.Fatalf("izinsiz ekleme: %v", err)
	}
	if _, err := os.Stat(a.Home()); !os.IsNotExist(err) {
		t.Error("izinsiz ekleme dosya yazdı")
	}
	v.Consent = true
	p, err := a.AddVoice(v)
	if err != nil {
		t.Fatal(err)
	}
	if p.Consent.Statement != ConsentStatement || p.Consent.ConfirmedAt.IsZero() || p.SampleMS != 6000 {
		t.Errorf("profil = %+v", p)
	}
	if _, err := a.AddVoice(v); core.KindOf(err) != core.KindInput {
		t.Errorf("aynı ad: %v", err)
	}
	for _, name := range []string{"", ".", "..", `a\b`, "a/b", "C:x", " a", "-", "a\n"} {
		bad := v
		bad.Name = name
		if _, err := a.AddVoice(bad); core.KindOf(err) != core.KindUsage {
			t.Errorf("ad %q: %v", name, err)
		}
	}
	s, _ := a.Settings()
	s.Voice = p.Name
	if err := a.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	if _, err := a.RenameVoice(p.Name, "Yeni ad"); err != nil {
		t.Fatal(err)
	}
	if s, _ = a.Settings(); s.Voice != "Yeni ad" {
		t.Errorf("ayar eski adda kaldı: %q", s.Voice)
	}
	// Eklendikten sonra değiştirilen örnek kullanılmaz.
	file := filepath.Join(a.Home(), "voices", p.ID, "sample.wav")
	if err := os.WriteFile(file, []byte("başka"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Speak(context.Background(), TTSRequest{Text: "a", Output: filepath.Join(dir, "a.wav")}); core.KindOf(err) != core.KindInput {
		t.Errorf("değişmiş örnek: %v", err)
	}
	if err := a.RemoveVoice("yeni AD"); err != nil {
		t.Fatal(err)
	}
	if s, _ = a.Settings(); s.Voice != "" {
		t.Errorf("silinen profil ayarda kaldı: %q", s.Voice)
	}
	if e, _ := os.ReadDir(filepath.Join(a.Home(), "voices")); len(e) != 0 {
		t.Errorf("dosya kaldı: %v", e)
	}
}

func TestShortSampleAndBrokenProfile(t *testing.T) {
	a, dir := open(t)
	if _, err := a.AddVoice(NewVoice{Name: "Kısa", Language: "tr", Sample: sample(t, dir, 2), Consent: true}); core.KindOf(err) != core.KindInput {
		t.Errorf("kısa örnek: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(a.Home(), "voices", "bozuk"), 0o700); err != nil {
		t.Fatal(err)
	}
	list, err := a.Voices()
	if err != nil || len(list) != 1 || list[0].Problem == "" {
		t.Fatalf("liste = %+v, %v", list, err)
	}
	if err := a.RemoveVoice(list[0].Name); err != nil {
		t.Errorf("bozuk kayıt silinemedi: %v", err)
	}
}

func TestSettingsAndWords(t *testing.T) {
	a, _ := open(t)
	if s, err := a.Settings(); err != nil || s.STTModel != "base" || s.Language != "tr" {
		t.Errorf("varsayılan = %+v, %v", s, err)
	}
	if err := a.SaveWords([]string{"Python", " GitHub ", ""}); err != nil {
		t.Fatal(err)
	}
	if w, err := a.Words(); err != nil || len(w) != 2 || w[1] != "GitHub" {
		t.Errorf("kelimeler = %q, %v", w, err)
	}
	if err := os.WriteFile(filepath.Join(a.Home(), "config", "settings.json"), []byte("{bozuk"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Settings(); core.KindOf(err) != core.KindInput {
		t.Errorf("bozuk ayar sessizce geçildi: %v", err)
	}
}

func TestClosedAppRejectsWork(t *testing.T) {
	a, dir := open(t)
	addVoice(t, a, dir, "Ses")
	wav := filepath.Join(dir, "örnek.wav")
	a.Close()
	ctx := context.Background()
	for name, call := range map[string]func() error{
		"Speak": func() error {
			_, err := a.Speak(ctx, TTSRequest{Text: "a", Output: filepath.Join(dir, "a.wav")})
			return err
		},
		"Transcribe":   func() error { _, err := a.Transcribe(ctx, STTRequest{}); return err },
		"CheckSTT":     func() error { return a.CheckSTT(ctx, STTRequest{}) },
		"Engines":      func() error { _, err := a.Engines(ctx); return err },
		"Models":       func() error { _, err := a.Models(ctx); return err },
		"PlayVoice":    func() error { return a.PlayVoice(ctx, "Ses") },
		"PlayFile":     func() error { return a.PlayFile(ctx, wav) },
		"Record":       func() error { _, err := a.Record(ctx, nil, time.Second); return err },
		"InstallModel": func() error { return a.InstallModel(ctx, "base", nil) },
	} {
		if err := call(); core.KindOf(err) != core.KindCanceled {
			t.Errorf("%s = %v", name, err)
		}
	}
	if err := a.Close(); err != nil {
		t.Errorf("ikinci Close: %v", err)
	}
}
