package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	service "echoink/internal/app"
	"echoink/internal/audio"
	"echoink/internal/core"
	"echoink/internal/ipc"
	"echoink/internal/stt"
)

const (
	usedApp   = "Açık Echoink uygulaması kullanılıyor."
	usedLocal = "iş bu komutta çalışıyor"
)

// openApp açık masaüstü uygulamasının taklididir; motor kullanmaz.
type openApp struct {
	speak func(context.Context, service.TTSRequest) (*service.TTSResult, error)
	stt   []service.STTRequest
}

func (o *openApp) CheckSTT(_ context.Context, r service.STTRequest) error {
	if r.Model == "yok" {
		return core.CodedErrorf(core.CodeModelUnknown, core.KindUsage, "bilinmeyen STT modeli")
	}
	return nil
}

func (o *openApp) Transcribe(_ context.Context, r service.STTRequest) (*service.STTResult, error) {
	o.stt = append(o.stt, r)
	return &service.STTResult{Transcript: stt.Transcript{Text: "çığ", Language: "tr"}, Model: "tiny", Audio: r.Audio.Duration()}, nil
}

func (o *openApp) Speak(ctx context.Context, r service.TTSRequest) (*service.TTSResult, error) {
	return o.speak(ctx, r)
}

func (o *openApp) Engines(context.Context) ([]service.EngineStatus, error) { return nil, nil }

func serveApp(t *testing.T, home string, o *openApp) *ipc.Server {
	t.Helper()
	s, err := ipc.Serve(home, o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestTTSUsesOpenApp(t *testing.T) {
	home := emptyHome(t)
	var got service.TTSRequest
	serveApp(t, home, &openApp{speak: func(_ context.Context, r service.TTSRequest) (*service.TTSResult, error) {
		got = r
		r.Progress(service.Progress{Stage: service.StageQueued})
		r.Progress(service.Progress{Stage: service.StageStarting})
		if r.Text == "yükle" {
			r.Progress(service.Progress{Stage: service.StageLoading})
		}
		r.Progress(service.Progress{Stage: service.StageGenerating, Chunk: 1, Chunks: 1})
		return &service.TTSResult{Output: r.Output, Device: "cpu", Chunks: 1, Warnings: []string{"dikkat"}}, nil
	}})
	abs, _ := filepath.Abs("ses ğ.wav")
	code, out, errOut := run(t, "tts", "--json", "--text", "Merhaba", "--output", "ses ğ.wav")
	var v map[string]any
	if err := json.Unmarshal([]byte(out), &v); code != 0 || err != nil || v["output"] != abs {
		t.Fatalf("kod=%d %v stdout=%s stderr=%s", code, err, out, errOut)
	}
	if got.Text != "Merhaba" || got.Output != abs {
		t.Errorf("istek = %+v", got)
	}
	if !strings.Contains(errOut, usedApp) || !strings.Contains(errOut, "Üretiliyor: 1/1") || !strings.Contains(errOut, "Uyarı: dikkat") {
		t.Errorf("stderr = %s", errOut)
	}
	if strings.Contains(errOut, "Model yükleniyor") {
		t.Errorf("model yüklenmeden yükleniyor yazıldı: %s", errOut)
	}
	if _, _, errOut := run(t, "tts", "--text", "yükle", "--output", "ses ğ.wav"); strings.Count(errOut, "Model yükleniyor") != 1 {
		t.Errorf("yükleme bildirilmedi: %s", errOut)
	}
	if code, out, _ := run(t, "tts", "--text", "Merhaba","--output", "ses ğ.wav"); code != 0 || out != abs+"\n" {
		t.Errorf("kod=%d stdout=%q", code, out)
	}
	// Motor kurulu olmadığından yerelde çalışan komut 3 ile çıkar.
	if code, out, errOut := run(t, "tts", "--local", "--text", "a", "--output", "a.wav"); code != 3 || out != "" || strings.Contains(errOut, usedApp) || !strings.Contains(errOut, "--local") {
		t.Errorf("--local: kod=%d stdout=%q stderr=%s", code, out, errOut)
	}
}

func TestSTTUsesOpenApp(t *testing.T) {
	home := emptyHome(t)
	o := &openApp{}
	serveApp(t, home, o)
	file := filepath.Join(t.TempDir(), "ses ğ.wav")
	if err := os.WriteFile(file, audio.EncodeWAV(audio.Clip{Samples: make([]float32, audio.SampleRate)}), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := run(t, "stt", "--file", file, "--lang", "tr")
	if code != 0 || out != "çığ\n" || strings.Count(errOut, usedApp) != 1 {
		t.Fatalf("kod=%d stdout=%q stderr=%s", code, out, errOut)
	}
	if len(o.stt) != 1 || o.stt[0].Language != "tr" || o.stt[0].Audio.Duration() != time.Second {
		t.Errorf("istekler = %+v", len(o.stt))
	}
	code, out, _ = run(t, "stt", "--json", "--file", file, "--model", "yok")
	if code != 2 || !strings.Contains(out, core.CodeModelUnknown) || len(o.stt) != 1 {
		t.Errorf("uygulamanın hatası: kod=%d stdout=%s", code, out)
	}
}

func TestAppNotRunning(t *testing.T) {
	emptyHome(t)
	serveApp(t, t.TempDir(), &openApp{}) // başka veri köküyle açık
	code, out, errOut := run(t, "tts", "--text", "a", "--output", "a.wav")
	if code != 3 || out != "" || !strings.Contains(errOut, "açık değil; "+usedLocal) {
		t.Errorf("kod=%d stdout=%q stderr=%s", code, out, errOut)
	}
}

// Uygulama iş sürerken kapanırsa iş bu süreçte yeniden başlamaz.
func TestNoSilentRerun(t *testing.T) {
	home := emptyHome(t)
	var s *ipc.Server
	calls := 0
	s = serveApp(t, home, &openApp{speak: func(ctx context.Context, _ service.TTSRequest) (*service.TTSResult, error) {
		calls++
		go s.Close()
		<-ctx.Done()
		return nil, core.ContextError(ctx)
	}})
	code, out, errOut := run(t, "tts", "--text", "a", "--output", "a.wav")
	if code != 7 || out != "" || calls != 1 || strings.Contains(errOut, usedLocal) {
		t.Errorf("kod=%d çağrı=%d stdout=%q stderr=%s", code, calls, out, errOut)
	}
}

func TestUnsendableRunsLocally(t *testing.T) {
	home := emptyHome(t)
	serveApp(t, home, &openApp{speak: func(context.Context, service.TTSRequest) (*service.TTSResult, error) {
		t.Error("uygulamaya iş gitti")
		return nil, core.Errorf(core.KindInternal, "beklenmeyen")
	}})
	var out, errOut bytes.Buffer
	a := &app{in: strings.NewReader(strings.Repeat("a", 1<<20)), out: &out, err: &errOut}
	code := a.main(context.Background(), []string{"tts", "--input", "-", "--output", "a.wav"})
	if code == 0 || out.Len() != 0 || !strings.Contains(errOut.String(), "Uyarı: ") || !strings.Contains(errOut.String(), usedLocal) {
		t.Errorf("kod=%d stderr=%.300s", code, errOut.String())
	}
	// Aygıt yolu, ağ yolu gibi iletilmez; yerelde motor kurulu olmadığından 3 döner.
	device := `\\?\` + filepath.Join(t.TempDir(), "a.wav")
	if code, stdout, stderr := run(t, "tts", "--text", "a", "--output", device); code != 3 || stdout != "" || !strings.Contains(stderr, "Uyarı: ") || !strings.Contains(stderr, usedLocal) {
		t.Errorf("aygıt yolu: kod=%d stdout=%q stderr=%s", code, stdout, stderr)
	}
}

// Yanıt vermeyen uygulama yeni kaydı kaybettirmez; başlamış olabilecek iş ise
// kayıtta da yeniden çalışmaz. Komutun kendisi mikrofon açacağından karar sınanır.
func TestRecordingSurvivesBusyApp(t *testing.T) {
	for _, x := range []struct {
		code     string
		recorded bool
		calls    int
	}{
		{ipc.CodeBusy, true, 2},
		{ipc.CodeBusy, false, 1},
		{ipc.CodeLost, true, 1},
		{ipc.CodeNotRunning, true, 2},
	} {
		remote, err := ipc.NewClient(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		var errOut bytes.Buffer
		f := &forwarder{a: &app{err: &errOut}, remote: remote, recorded: x.recorded}
		calls := 0
		err = f.do(func(e engine) error {
			if calls++; e == engine(remote) {
				return core.CodedErrorf(x.code, core.KindTimeout, "bağlantı hatası")
			}
			return nil
		})
		local := x.calls == 2
		if calls != x.calls || (err == nil) != local || strings.Contains(errOut.String(), usedLocal) != local {
			t.Errorf("%s, kayıt=%v: %d çağrı, %v, stderr=%s", x.code, x.recorded, calls, err, errOut.String())
		}
	}
}
