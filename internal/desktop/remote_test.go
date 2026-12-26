package desktop

import (
	"context"
	"strings"
	"testing"
	"time"

	"echoink/internal/app"
	"echoink/internal/core"
	"echoink/internal/ipc"
	"echoink/internal/stt"
	"echoink/internal/winint"
)

// Testler gerçek boruyu kullanır; adı geçici veri köküne bağlı olduğundan açık
// uygulamaya ulaşmaz. Motor ve mikrofon yerine taklit vardır.

// gated işi gate kapanana veya iptal edilene kadar sürdüren servistir.
type gated struct {
	text       string
	started    chan string // çalışmaya başlayan iş
	gate       chan struct{}
	onCanceled func()
}

func newGated(text string) *gated {
	return &gated{text: text, started: make(chan string, 8), gate: make(chan struct{})}
}

func (g *gated) wait(ctx context.Context, name string) error {
	g.started <- name
	select {
	case <-g.gate:
		return nil
	case <-ctx.Done():
		if g.onCanceled != nil {
			g.onCanceled()
		}
		return core.ContextError(ctx)
	}
}

func (g *gated) CheckSTT(context.Context, app.STTRequest) error { return nil }

func (g *gated) Transcribe(ctx context.Context, _ app.STTRequest) (*app.STTResult, error) {
	if err := g.wait(ctx, "stt"); err != nil {
		return nil, err
	}
	return &app.STTResult{Transcript: stt.Transcript{Text: g.text}}, nil
}

func (g *gated) Speak(ctx context.Context, r app.TTSRequest) (*app.TTSResult, error) {
	r.Progress(app.Progress{Stage: app.StageGenerating, Chunk: 1, Chunks: 2})
	if err := g.wait(ctx, "tts"); err != nil {
		return nil, err
	}
	return &app.TTSResult{Output: r.Output}, nil
}

func (g *gated) Engines(context.Context) ([]app.EngineStatus, error) { return nil, nil }

func (g *gated) begun(t *testing.T, want string) {
	t.Helper()
	select {
	case got := <-g.started:
		if got != want {
			t.Fatalf("başlayan iş %q, beklenen %q", got, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("%s işi başlamadı", want)
	}
}

type cliResult struct {
	text string
	err  error
}

func cliClient(t *testing.T, u *ui) *ipc.Client {
	t.Helper()
	c, err := ipc.NewClient(u.app.Home())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// cliTranscribe komutun yapacağı isteği arka planda gönderir.
func cliTranscribe(c *ipc.Client) <-chan cliResult {
	out := make(chan cliResult, 1)
	go func() {
		res, err := c.Transcribe(context.Background(), app.STTRequest{Audio: loud(1)})
		if err != nil {
			out <- cliResult{err: err}
			return
		}
		out <- cliResult{text: res.Transcript.Text}
	}()
	return out
}

func receive[T any](t *testing.T, what string, c <-chan T) T {
	t.Helper()
	select {
	case v := <-c:
		return v
	case <-time.After(10 * time.Second):
		t.Fatal("beklenen olmadı: " + what)
		panic("ulaşılmaz")
	}
}

func served(t *testing.T, s fakeSTT, service ipc.Service) (*ui, *rig) {
	t.Helper()
	u, r := hiddenUI(t, s)
	u.startServer(service)
	if u.srv == nil {
		t.Fatalf("sunucu açılmadı: %q", getText(u.ctl[idStatus]))
	}
	return u, r
}

// dictateUntil kaydı başlatıp bitirir ve istenen duruma gelmesini bekler.
func dictateUntil(t *testing.T, u *ui, want state) {
	t.Helper()
	if !u.startDictation(&winint.Target{Window: 1}) {
		t.Fatal("kayıt başlamadı")
	}
	eventually(t, "kayıt", func() bool { return u.dict.current() == recording })
	u.dict.stop()
	eventually(t, "beklenen durum", func() bool { return u.dict.current() == want })
	u.runPosted()
}

func TestCLIJobsStayOutOfWindow(t *testing.T) {
	const secret = "komutun gizli metni"
	cli := newGated(secret)
	u, r := served(t, fakeSTT{}, cli)
	setText(u.ctl[idPreview], "kullanıcının metni")
	status := getText(u.ctl[idStatus])
	check := func(when string) {
		t.Helper()
		u.runPosted()
		if getText(u.ctl[idPreview]) != "kullanıcının metni" || getText(u.ctl[idStatus]) != status || len(r.sent) != 0 || u.spoken != "" {
			t.Errorf("%s pencere değişti: %q, %q, gönderilen %q, ses %q", when, getText(u.ctl[idPreview]), getText(u.ctl[idStatus]), r.sent, u.spoken)
		}
	}

	c := cliClient(t, u)
	text := cliTranscribe(c)
	cli.begun(t, "stt")
	check("yazıya çevirme sürerken")
	speech, progress := make(chan error, 1), make(chan app.Progress, 8)
	go func() {
		_, err := c.Speak(context.Background(), app.TTSRequest{Text: secret, Output: `C:\yok\ses.wav`, Progress: func(p app.Progress) { progress <- p }})
		speech <- err
	}()
	cli.begun(t, "tts") // iki motorun işi birbirini beklemez
	if p := receive(t, "ilerleme", progress); p.Chunks != 2 {
		t.Errorf("ilerleme komuta gelmedi: %+v", p)
	}
	check("seslendirme sürerken")

	close(cli.gate)
	if got := receive(t, "metin", text); got.err != nil || got.text != secret {
		t.Errorf("komutun sonucu: %+v", got)
	}
	if err := receive(t, "ses", speech); err != nil {
		t.Error(err)
	}
	check("işler bitince")
}

func TestDictationWaitsForCLIJob(t *testing.T) {
	cli := newGated("komutun metni")
	u, r := served(t, fakeSTT{text: "pencerenin metni"}, cli)
	text := cliTranscribe(cliClient(t, u))
	cli.begun(t, "stt")

	dictateUntil(t, u, waiting)
	if got := getText(u.ctl[idStatus]); got != u.t("status.stt_queued") {
		t.Errorf("beklerken durum: %q", got)
	}
	u.dict.cancel()
	eventually(t, "bekleyen kaydın iptali", func() bool { return u.dict.current() == idle })
	u.dict.wg.Wait()
	u.runPosted()
	if got := getText(u.ctl[idStatus]); got != u.t("status.canceled") {
		t.Errorf("iptalden sonra durum: %q", got)
	}

	dictateUntil(t, u, waiting)
	select {
	case got := <-text:
		t.Fatalf("penceredeki iptal komutun işini bitirdi: %+v", got)
	default:
	}
	close(cli.gate)
	if got := receive(t, "metin", text); got.err != nil || got.text != "komutun metni" {
		t.Errorf("komutun sonucu: %+v", got)
	}
	u.dict.wg.Wait()
	u.runPosted()
	if getText(u.ctl[idPreview]) != "pencerenin metni" || strings.Join(r.sent, "|") != "pencerenin metni" {
		t.Errorf("önizleme %q, gönderilen %q", getText(u.ctl[idPreview]), r.sent)
	}
}

func TestCLIJobWaitsForDictation(t *testing.T) {
	cli, window := newGated("komutun metni"), newGated("pencerenin metni")
	u, r := served(t, fakeSTT{}, cli)
	u.dict.stt = window
	dictateUntil(t, u, transcribing)
	window.begun(t, "stt")

	c, connected := cliClient(t, u), make(chan struct{})
	c.Connected = func() { close(connected) }
	text := cliTranscribe(c)
	receive(t, "bağlantı", connected)
	time.Sleep(100 * time.Millisecond) // isteğin sıraya girmesi için
	u.runPosted()
	if len(cli.started) != 0 {
		t.Error("komutun işi pencerenin işini beklemedi")
	}
	if u.dict.current() != transcribing || getText(u.ctl[idStatus]) != u.t("status.transcribing") {
		t.Errorf("pencerenin işi etkilendi: %v, %q", u.dict.current(), getText(u.ctl[idStatus]))
	}

	close(window.gate)
	cli.begun(t, "stt")
	u.dict.wg.Wait()
	u.runPosted()
	if strings.Join(r.sent, "|") != "pencerenin metni" {
		t.Errorf("gönderilen %q", r.sent)
	}
	close(cli.gate)
	if got := receive(t, "metin", text); got.err != nil || got.text != "komutun metni" {
		t.Errorf("komutun sonucu: %+v", got)
	}
}

func TestServerFailureIsShownAndAppWorks(t *testing.T) {
	for _, lang := range []string{"tr", "en"} {
		t.Run(lang, func(t *testing.T) {
			u, r := hiddenUI(t, fakeSTT{text: "metin"})
			u.texts = mustLoad(t, lang)
			first, err := ipc.Serve(u.app.Home(), newGated(""))
			if err != nil {
				t.Fatal(err)
			}
			defer first.Close()
			u.status("önceki uyarı")
			u.startServer(newGated(""))
			want := mustLoad(t, lang)["status.no_cli"]
			if got := getText(u.ctl[idStatus]); u.srv != nil || got != "önceki uyarı\n"+want {
				t.Errorf("uyarı: %q", got)
			}
			dictateUntil(t, u, idle)
			u.dict.wg.Wait()
			u.runPosted()
			if strings.Join(r.sent, "|") != "metin" {
				t.Errorf("iletme yokken dikte çalışmadı: %q", r.sent)
			}
		})
	}
}

func TestQuitCancelsCLIJobBeforeApp(t *testing.T) {
	cli := newGated("x")
	u, _ := served(t, fakeSTT{}, cli)
	appErr := make(chan error, 1)
	cli.onCanceled = func() {
		time.Sleep(500 * time.Millisecond) // App erken kapansaydı bu sürede kapanırdı
		_, err := u.app.Engines(context.Background())
		appErr <- err
	}
	text := cliTranscribe(cliClient(t, u))
	cli.begun(t, "stt")

	start := time.Now()
	u.quit()
	if d := time.Since(start); d > 400*time.Millisecond {
		t.Errorf("çıkış arayüzü %v bekletti", d)
	}
	if err := receive(t, "işin iptali", appErr); err != nil {
		t.Errorf("App, gelen iş bitmeden kapandı: %v", err)
	}
	if got := receive(t, "komutun yanıtı", text); core.KindOf(got.err) != core.KindCanceled {
		t.Errorf("komut iptali öğrenmedi: %+v", got)
	}
	isWindow := user32.NewProc("IsWindow")
	eventually(t, "pencerenin kapanması", func() bool {
		u.runPosted()
		r, _, _ := isWindow.Call(u.hwnd)
		return r == 0
	})
	if _, err := u.app.Engines(context.Background()); err == nil {
		t.Error("App açık kaldı")
	}
}

func TestSessionEndClosesServer(t *testing.T) {
	u, _ := served(t, fakeSTT{}, newGated("x"))
	c := cliClient(t, u)
	if _, err := c.Status(context.Background()); err != nil {
		t.Fatal(err)
	}
	u.handle(u.hwnd, wmEndSession, 0, 0) // kapanıştan vazgeçildi
	if _, err := c.Status(context.Background()); err != nil {
		t.Errorf("vazgeçilen kapanış bağlantıyı kesti: %v", err)
	}
	u.handle(u.hwnd, wmEndSession, 1, 0)
	if _, err := c.Status(context.Background()); core.CodeOf(err) != ipc.CodeNotRunning {
		t.Errorf("oturum kapanınca bağlantı açık kaldı: %v", err)
	}
}
