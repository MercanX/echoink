package ipc

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"math"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"echoink/internal/app"
	"echoink/internal/audio"
	"echoink/internal/core"
	"echoink/internal/stt"
)

// fake motorların yerine geçer; boru gerçektir. Beklenmeyen çağrı hata verir.
type fake struct {
	check      func(context.Context, app.STTRequest) error
	transcribe func(context.Context, app.STTRequest) (*app.STTResult, error)
	speak      func(context.Context, app.TTSRequest) (*app.TTSResult, error)
}

var errUnexpected = errors.New("beklenmeyen çağrı")

func (f fake) CheckSTT(ctx context.Context, r app.STTRequest) error {
	if f.check == nil {
		return errUnexpected
	}
	return f.check(ctx, r)
}

func (f fake) Transcribe(ctx context.Context, r app.STTRequest) (*app.STTResult, error) {
	if f.transcribe == nil {
		return nil, errUnexpected
	}
	return f.transcribe(ctx, r)
}

func (f fake) Speak(ctx context.Context, r app.TTSRequest) (*app.TTSResult, error) {
	if f.speak == nil {
		return nil, errUnexpected
	}
	return f.speak(ctx, r)
}

func (f fake) Engines(context.Context) ([]app.EngineStatus, error) {
	return []app.EngineStatus{{Name: "taklit", Kind: "tts", Ready: true}}, nil
}

func self(t *testing.T) identity {
	t.Helper()
	id, err := currentIdentity()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// start taklit servisle gerçek bir sunucu ve ona bağlanan istemci açar.
func start(t *testing.T, f fake, lim limits) (*Server, *Client) {
	t.Helper()
	id := self(t)
	name := pipeName(id, filepath.Join(t.TempDir(), "Veri Kökü ığüşöç"))
	s, err := serve(name, id, f, lim)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, &Client{name: name, id: id, lim: lim}
}

func alive(t *testing.T, c *Client) {
	t.Helper()
	s, err := c.Status(context.Background())
	if err != nil || len(s.Engines) != 1 || s.Engines[0].Name != "taklit" {
		t.Fatalf("sunucu yanıt vermiyor: %+v, %v", s, err)
	}
}

func signal(t *testing.T, c <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-c:
	case <-time.After(10 * time.Second):
		t.Fatal(what)
	}
}

func soon(p *pipe) stream { return stream{p, p.abort, time.Now().Add(10 * time.Second)} }

// dial istemci paketini kullanmadan bağlanır ve hello'yu okur.
func dial(t *testing.T, name string) *pipe {
	t.Helper()
	var p *pipe
	var err error
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if p, err = openPipe(name); err != errPipeBusy || time.Now().After(end) {
			break
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	data, err := readFrame(soon(p), maxHello)
	if err != nil || string(data) != `{"protocol":2}` {
		t.Fatalf("hello = %q, %v", data, err)
	}
	return p
}

func lastReply(p *pipe) (r reply, err error) {
	for !r.Done {
		r = reply{}
		data, err := readFrame(soon(p), maxReply)
		if err != nil {
			return r, err
		}
		if err := json.Unmarshal(data, &r); err != nil {
			return r, err
		}
	}
	return r, nil
}

func TestSpeak(t *testing.T) {
	seed := int64(7)
	want := &app.TTSResult{
		Output: `C:\çıktı.wav`, Device: "cpu", Voice: "Ayşe", Language: "tr", Audio: time.Second, Elapsed: 2 * time.Second, Chunks: 2,
		Warnings: []string{"uyarı"}, Notices: []core.Notice{{Code: "kod", Message: "uyarı"}},
	}
	var got app.TTSRequest
	_, c := start(t, fake{speak: func(_ context.Context, r app.TTSRequest) (*app.TTSResult, error) {
		got = r
		r.Progress(app.Progress{Stage: "x", Chunk: 1, Chunks: 2})
		r.Progress(app.Progress{Stage: "x", Chunk: 2, Chunks: 2})
		return want, nil
	}}, defaultLimits)
	connected := 0
	c.Connected = func() { connected++ }
	var steps []int
	res, err := c.Speak(context.Background(), app.TTSRequest{
		Text: "Işık \"söndü\"\n<b>&", Language: "tr", Voice: "Ayşe", Device: "cpu", Output: `alt klasör\ses ğ.wav`, Timeout: time.Minute, Seed: &seed,
		Progress: func(p app.Progress) { steps = append(steps, p.Chunk) },
	})
	if err != nil || !reflect.DeepEqual(res, want) {
		t.Fatalf("sonuç = %+v, %v", res, err)
	}
	abs, _ := filepath.Abs(`alt klasör\ses ğ.wav`)
	if got.Text != "Işık \"söndü\"\n<b>&" || got.Language != "tr" || got.Voice != "Ayşe" || got.Device != "cpu" ||
		got.Output != abs || got.Timeout != time.Minute || got.Seed == nil || *got.Seed != 7 {
		t.Errorf("servise giden istek = %+v", got)
	}
	if !reflect.DeepEqual(steps, []int{1, 2}) || connected != 1 {
		t.Errorf("ilerleme = %v, Connected %d kez", steps, connected)
	}
}

func TestTranscribe(t *testing.T) {
	want := &app.STTResult{
		Transcript: stt.Transcript{Text: "çığ düştü", Language: "tr", Segments: []stt.Segment{{EndMS: 900, Text: "çığ düştü"}}},
		Model:      "small", Audio: time.Second, Elapsed: time.Second,
	}
	var checked, got app.STTRequest
	_, c := start(t, fake{
		check:      func(_ context.Context, r app.STTRequest) error { checked = r; return nil },
		transcribe: func(_ context.Context, r app.STTRequest) (*app.STTResult, error) { got = r; return want, nil },
	}, defaultLimits)
	// Tek boru arabelleğine sığmayan ses parça parça gider.
	samples := make([]float32, 200_000)
	for i := range samples {
		samples[i] = float32(math.Sin(float64(i) / 9))
	}
	req := app.STTRequest{Audio: audio.Clip{Samples: samples}, Language: "tr", Model: "small", Threads: 1, Timeout: time.Minute, NoWords: true, Translate: true}
	if err := c.CheckSTT(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if len(checked.Audio.Samples) != 0 || checked.Model != "small" {
		t.Errorf("ön denetim isteği: %d örnek, model %q", len(checked.Audio.Samples), checked.Model)
	}
	res, err := c.Transcribe(context.Background(), req)
	if err != nil || !reflect.DeepEqual(res, want) {
		t.Fatalf("sonuç = %+v, %v", res, err)
	}
	if len(got.Audio.Samples) != len(samples) {
		t.Fatalf("%d örnek geldi, %d gönderildi", len(got.Audio.Samples), len(samples))
	}
	for i, v := range got.Audio.Samples {
		if math.Abs(float64(v-samples[i])) > 1e-3 {
			t.Fatalf("örnek %d = %v, beklenen %v", i, v, samples[i])
		}
	}
	got.Audio, req.Audio = audio.Clip{}, audio.Clip{}
	if !reflect.DeepEqual(got, req) {
		t.Errorf("servise giden istek = %+v", got)
	}
}

// Servisin hatası türü, kodu ve metniyle CLI'ya ulaşır; çıkış kodu değişmez.
func TestServiceError(t *testing.T) {
	for _, want := range []error{
		core.Errorf(core.KindInput, "metin boş"),
		core.CodedErrorf("ozel_kod", core.KindDevice, "aygıt yok"),
		core.Errorf(core.KindTimeout, "süre %%100 doldu"),
	} {
		_, c := start(t, fake{speak: func(context.Context, app.TTSRequest) (*app.TTSResult, error) { return nil, want }}, defaultLimits)
		res, err := c.Speak(context.Background(), app.TTSRequest{Text: "a"})
		if res != nil || err == nil || err.Error() != want.Error() || core.KindOf(err) != core.KindOf(want) || core.CodeOf(err) != core.CodeOf(want) || NotSent(err) {
			t.Errorf("hata = %v (%s, %s), beklenen %v", err, core.KindOf(err), core.CodeOf(err), want)
		}
	}
}

func TestNotRunning(t *testing.T) {
	c, err := NewClient(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c.Connected = func() { t.Error("Connected çağrıldı") }
	if _, err := c.Speak(context.Background(), app.TTSRequest{Text: "a"}); core.CodeOf(err) != CodeNotRunning || !NotSent(err) {
		t.Errorf("hata = %v", err)
	}
}

func TestBadMessages(t *testing.T) {
	_, c := start(t, fake{}, defaultLimits)
	frame := func(s string) []byte {
		return append(binary.LittleEndian.AppendUint32(nil, uint32(len(s))), s...)
	}
	size := func(n uint32) []byte { return binary.LittleEndian.AppendUint32(nil, n) }
	listen := func(size string) []byte {
		return frame(`{"protocol":2,"op":"transcribe","audio_bytes":` + size + `,"stt":{}}`)
	}
	output := func(path string) []byte {
		quoted, _ := json.Marshal(path)
		return frame(`{"protocol":2,"op":"speak","speak":{"text":"gizli","output":` + string(quoted) + `}}`)
	}
	for _, x := range []struct {
		name string
		send []byte
		kind core.Kind // boşsa istemci yanıt beklemeden kapatır
		code string
	}{
		{"boş ileti", frame(""), core.KindUsage, ""},
		{"JSON değil", frame("\x00\xff{{"), core.KindUsage, ""},
		{"başka tür", frame(`[1,2]`), core.KindUsage, ""},
		{"ardından veri", frame(`{"protocol":2,"op":"status"} {}`), core.KindUsage, ""},
		{"bilinmeyen alan", frame(`{"protocol":2,"op":"status","microphone":true}`), core.KindUsage, ""},
		{"büyük istek", size(maxRequest + 1), core.KindInput, ""},
		{"en büyük uzunluk", size(math.MaxUint32), core.KindInput, ""},
		{"büyük ses", listen("134217730"), core.KindInput, ""},
		{"tek sayıda bayt ses", listen("3"), core.KindUsage, ""},
		{"eksi ses", listen("-2"), core.KindUsage, ""},
		{"sesli durum isteği", frame(`{"protocol":2,"op":"status","audio_bytes":2}`), core.KindUsage, ""},
		{"sesli seslendirme", frame(`{"protocol":2,"op":"speak","audio_bytes":2,"speak":{"text":"gizli"}}`), core.KindUsage, ""},
		{"yarım uzunluk", []byte{1, 2}, "", ""},
		{"yarım istek", append(size(100), "{"...), "", ""},
		{"yarım ses", append(listen("100"), 1), "", ""},
		{"hiç istek yok", nil, "", ""},
		{"eski sürüm", frame(`{"protocol":0,"op":"status"}`), core.KindNotReady, CodeVersion},
		{"yeni sürüm, bilinmeyen alan", frame(`{"protocol":3,"yeni":1}`), core.KindNotReady, CodeVersion},
		{"alansız seslendirme", frame(`{"protocol":2,"op":"speak"}`), core.KindUsage, ""},
		{"göreli çıktı", frame(`{"protocol":2,"op":"speak","speak":{"text":"gizli","output":"a.wav"}}`), core.KindUsage, ""},
		{"sürücüye göreli çıktı", frame(`{"protocol":2,"op":"speak","speak":{"text":"gizli","output":"\\a.wav"}}`), core.KindUsage, ""},
		{"ağ çıktısı", output(`\\sunucu\paylaşım\a.wav`), core.KindUsage, ""},
		{"eğik çizgili ağ çıktısı", output(`//sunucu/paylaşım/a.wav`), core.KindUsage, ""},
		{"uzun ağ yolu", output(`\\?\UNC\sunucu\paylaşım\a.wav`), core.KindUsage, ""},
		{"aygıt çıktısı", output(`\\.\pipe\a`), core.KindUsage, ""},
		{"NT yolu", output(`\??\C:\a.wav`), core.KindUsage, ""},
		{"eksi iş parçacığı",frame(`{"protocol":2,"op":"transcribe","stt":{"threads":-1}}`), core.KindUsage, ""},
	} {
		t.Run(x.name, func(t *testing.T) {
			p := dial(t, c.name)
			if len(x.send) > 0 {
				if _, err := soon(p).Write(x.send); err != nil {
					t.Fatal(err)
				}
			}
			if x.kind != "" {
				r, err := lastReply(p)
				if err != nil || r.Error == nil || r.Error.Kind != string(x.kind) || x.code != "" && r.Error.Code != x.code {
					t.Errorf("yanıt = %+v, %v", r.Error, err)
				} else if strings.Contains(r.Error.Message, "gizli") {
					t.Errorf("hata iletisi içerik taşıyor: %s", r.Error.Message)
				}
			}
			p.close()
			alive(t, c)
		})
	}
}

func TestForbiddenOperations(t *testing.T) {
	_, c := start(t, fake{}, defaultLimits)
	for _, op := range []string{"", "record", "microphone", "voice_add", "voice_delete", "install", "settings", "run", "Speak"} {
		p := dial(t, c.name)
		if err := writeJSON(soon(p), request{Protocol: Protocol, Op: op}); err != nil {
			t.Fatal(err)
		}
		if r, err := lastReply(p); err != nil || r.Error == nil || r.Error.Kind != string(core.KindUsage) {
			t.Errorf("%q: yanıt = %+v, %v", op, r, err)
		}
		p.close()
	}
	alive(t, c)
}

// blocked ctx bitene kadar süren bir iştir.
func blocked() (f fake, started, ended chan struct{}) {
	started, ended = make(chan struct{}), make(chan struct{})
	f.speak = func(ctx context.Context, _ app.TTSRequest) (*app.TTSResult, error) {
		close(started)
		<-ctx.Done()
		close(ended)
		return nil, core.ContextError(ctx)
	}
	return f, started, ended
}

func TestCancel(t *testing.T) {
	f, started, ended := blocked()
	_, c := start(t, f, defaultLimits)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { <-started; cancel() }()
	if _, err := c.Speak(ctx, app.TTSRequest{Text: "a"}); core.KindOf(err) != core.KindCanceled || NotSent(err) {
		t.Errorf("hata = %v", err)
	}
	signal(t, ended, "istemci iptal edince sunucudaki iş sürdü")
	alive(t, c)
}

func TestClientDies(t *testing.T) {
	f, started, ended := blocked()
	_, c := start(t, f, defaultLimits)
	p := dial(t, c.name)
	if err := writeJSON(soon(p), request{Protocol: Protocol, Op: opSpeak, Speak: &speakArgs{Text: "a"}}); err != nil {
		t.Fatal(err)
	}
	signal(t, started, "iş başlamadı")
	p.close()
	signal(t, ended, "istemci kopunca sunucudaki iş sürdü")
	alive(t, c)
}

func TestClose(t *testing.T) {
	f, started, ended := blocked()
	s, c := start(t, f, defaultLimits)
	idle := dial(t, c.name) // istek göndermeyen istemci kapanışı bekletmez
	defer idle.close()
	result := make(chan error, 1)
	go func() { _, err := c.Speak(context.Background(), app.TTSRequest{Text: "a"}); result <- err }()
	signal(t, started, "iş başlamadı")
	closed := make(chan struct{})
	go func() { s.Close(); s.Close(); close(closed) }()
	signal(t, closed, "Close dönmedi")
	select {
	case <-ended:
	default:
		t.Error("Close iş bitmeden döndü")
	}
	if err := <-result; err == nil || NotSent(err) {
		t.Errorf("yarıda kalan işin hatası = %v", err)
	}
	if _, err := c.Status(context.Background()); core.CodeOf(err) != CodeNotRunning {
		t.Errorf("kapandıktan sonra: %v", err)
	}
	again, err := serve(c.name, self(t), fake{}, defaultLimits)
	if err != nil {
		t.Fatalf("yeniden açılamadı: %v", err)
	}
	again.Close()
}

// impostor boruyu Server kullanmadan açar ve tek istemciye do'yu uygular.
func impostor(t *testing.T, lim limits, do func(*pipe)) *Client {
	t.Helper()
	return impostorAs(t, self(t), lim, do)
}

// impostorAs boru nesnesini owner kimliğiyle etiketler; istemci bu süreçtir.
func impostorAs(t *testing.T, owner identity, lim limits, do func(*pipe)) *Client {
	t.Helper()
	id := self(t)
	c := &Client{name: pipeName(id, t.TempDir()), id: id, lim: lim}
	p, err := createPipe(c.name, owner, true)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		switch err := p.accept(p.abort); err {
		case nil, errNoData: // errNoData: istemci accept'ten önce bağlanıp ayrıldı
			do(p)
		case errAborted:
		default:
			t.Errorf("accept: %v", err)
		}
		p.disconnect()
	}()
	t.Cleanup(func() { p.interrupt(); <-done; p.close() })
	return c
}

// Sunucu beklemeye geçmeden bağlanıp ayrılan istemci ucu kullanılmaz bırakmaz.
func TestClientLeavesBeforeAccept(t *testing.T) {
	id := self(t)
	name := pipeName(id, t.TempDir())
	p, err := createPipe(name, id, true)
	if err != nil {
		t.Fatal(err)
	}
	defer p.close()
	c, err := openPipe(name)
	if err != nil {
		t.Fatal(err)
	}
	c.close()
	if err := p.accept(p.abort); err != errNoData {
		t.Fatalf("ayrılmış istemci: %v", err)
	}
	if n, err := soon(p).Read(make([]byte, 1)); n != 0 || err != io.EOF {
		t.Errorf("ayrılmış istemciden okuma = %d, %v", n, err)
	}
	p.disconnect()
	next := make(chan error, 1)
	go func() { next <- p.accept(p.abort) }()
	// Uç, accept yeniden çağrılana kadar meşgul görünür.
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
		if c, err = openPipe(name); err != errPipeBusy || time.Now().After(end) {
			break
		}
	}
	if err != nil {
		p.interrupt()
		<-next
		t.Fatalf("sonraki istemci bağlanamadı: %v", err)
	}
	defer c.close()
	if err := <-next; err != nil {
		t.Errorf("sonraki istemci: %v", err)
	}
}

// Uygulama işi aldıktan sonra çökerse iş yeniden çalıştırılabilir sayılmaz.
func TestServerDies(t *testing.T) {
	c := impostor(t, defaultLimits, func(p *pipe) {
		_ = writeJSON(soon(p), hello{Protocol})
		_, _ = readFrame(soon(p), maxRequest)
		_, _ = soon(p).Write([]byte{9, 0, 0, 0, '{'}) // yanıt yarıda kalır
	})
	if _, err := c.Speak(context.Background(), app.TTSRequest{Text: "a"}); core.CodeOf(err) != CodeLost || core.KindOf(err) != core.KindEngine || NotSent(err) {
		t.Errorf("hata = %v", err)
	}
}

func TestServerVersion(t *testing.T) {
	for name, first := range map[string]string{"yeni sürüm": `{"protocol":3,"yeni":[]}`, "bozuk": `x`} {
		t.Run(name, func(t *testing.T) {
			got := make(chan int, 1)
			c := impostor(t, defaultLimits, func(p *pipe) {
				_ = writeFrame(soon(p), []byte(first))
				n, _ := io.Copy(io.Discard, soon(p))
				got <- int(n)
			})
			c.Connected = func() { t.Error("Connected çağrıldı") }
			if _, err := c.Speak(context.Background(), app.TTSRequest{Text: "a"}); core.CodeOf(err) != CodeVersion || !NotSent(err) {
				t.Errorf("hata = %v", err)
			}
			if n := <-got; n != 0 {
				t.Errorf("sürümü farklı sunucuya %d bayt gitti", n)
			}
		})
	}
}

// Başka kullanıcının sunucusuna metin gitmez. Gerçek ikinci hesap yerine
// istemcinin beklediği kullanıcı değiştirilir.
func TestUntrustedServer(t *testing.T) {
	got := make(chan int, 1)
	c := impostor(t, defaultLimits, func(p *pipe) {
		n, _ := io.Copy(io.Discard, soon(p))
		got <- int(n)
	})
	c.id.user = "S-1-5-18"
	if _, err := c.Speak(context.Background(), app.TTSRequest{Text: "a"}); core.CodeOf(err) != CodeUntrusted || !NotSent(err) {
		t.Errorf("hata = %v", err)
	}
	if n := <-got; n != 0 {
		t.Errorf("güvenilmeyen sunucuya %d bayt gitti", n)
	}
}

func TestSilentServer(t *testing.T) {
	lim := defaultLimits
	lim.hello, lim.silence = 100*time.Millisecond, 100*time.Millisecond
	wait := func(p *pipe) { _, _ = io.Copy(io.Discard, soon(p)) }
	c := impostor(t, lim, wait)
	if _, err := c.Status(context.Background()); core.CodeOf(err) != CodeBusy || NotSent(err) {
		t.Errorf("hello yok: %v", err)
	}
	c = impostor(t, lim, func(p *pipe) { _ = writeJSON(soon(p), hello{Protocol}); wait(p) })
	if _, err := c.Status(context.Background()); core.CodeOf(err) != CodeLost {
		t.Errorf("yanıt yok: %v", err)
	}
}

// Yaşam iletileri uzun işte istemcinin vazgeçmesini önler.
func TestLongJob(t *testing.T) {
	lim := defaultLimits
	lim.beat, lim.silence = 50*time.Millisecond, 500*time.Millisecond
	_, c := start(t, fake{speak: func(ctx context.Context, _ app.TTSRequest) (*app.TTSResult, error) {
		select {
		case <-ctx.Done():
			return nil, core.ContextError(ctx)
		case <-time.After(1200 * time.Millisecond):
			return &app.TTSResult{Chunks: 1}, nil
		}
	}}, lim)
	if _, err := c.Speak(context.Background(), app.TTSRequest{Text: "a"}); err != nil {
		t.Error(err)
	}
}

func TestIdleClientsReleased(t *testing.T) {
	lim := defaultLimits
	lim.request, lim.connect = 300*time.Millisecond, 50*time.Millisecond
	_, c := start(t, fake{}, lim)
	for range maxConnections {
		defer dial(t, c.name).close()
	}
	if _, err := c.Status(context.Background()); core.CodeOf(err) != CodeBusy || NotSent(err) {
		t.Errorf("bütün bağlantılar doluyken: %v", err)
	}
	c.lim.connect = 10 * time.Second
	alive(t, c) // istek göndermeyenler süre dolunca koparılır
}

func TestParallelJobs(t *testing.T) {
	var together sync.WaitGroup
	together.Add(4)
	_, c := start(t, fake{speak: func(_ context.Context, r app.TTSRequest) (*app.TTSResult, error) {
		together.Done()
		together.Wait()
		return &app.TTSResult{Voice: r.Voice}, nil
	}}, defaultLimits)
	var wg sync.WaitGroup
	for _, v := range []string{"a", "b", "c", "d"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if r, err := c.Speak(context.Background(), app.TTSRequest{Text: "x", Voice: v}); err != nil || r.Voice != v {
				t.Errorf("%s: %+v, %v", v, r, err)
			}
		}()
	}
	wg.Wait()
}

func TestUnsendable(t *testing.T) {
	_, c := start(t, fake{}, defaultLimits)
	for name, text := range map[string]string{"büyük": strings.Repeat("a", maxRequest), "bozuk UTF-8": "a\xff"} {
		if _, err := c.Speak(context.Background(), app.TTSRequest{Text: text}); core.CodeOf(err) != CodeUnsendable || !NotSent(err) {
			t.Errorf("%s: %v", name, err)
		}
	}
	c.Connected = func() { t.Error("ağ veya aygıt yolu için uygulamaya bağlanıldı") }
	for _, output := range []string{`\\sunucu\paylaşım\a.wav`, `//sunucu/paylaşım/a.wav`, `\\?\C:\a.wav`, `\\.\pipe\a`, `NUL`} {
		if _, err := c.Speak(context.Background(), app.TTSRequest{Text: "a", Output: output}); core.CodeOf(err) != CodeUnsendable || !NotSent(err) {
			t.Errorf("%s: %v", output, err)
		}
	}
}

func TestDrivePath(t *testing.T) {
	for path, want := range map[string]bool{
		`C:\a.wav`: true, `z:/klasör ğ/ses 1.wav`: true,
		``: false, `a.wav`: false, `C:a.wav`: false, `C:\`: false, `\a.wav`: false, `1:\a.wav`: false,
		`\\sunucu\p\a.wav`: false, `//sunucu/p/a.wav`: false, `/\sunucu\p\a.wav`: false,
		`\\?\C:\a.wav`: false, `\\.\C:\a.wav`: false, `//?/C:/a.wav`: false, `\??\C:\a.wav`: false,
		`C:\NUL`: false, `C:\a.wav:akış`: false, `C:\\sunucu\a.wav`: false, `C:\..\a.wav`: false,
	} {
		if got := drivePath(path); got != want {
			t.Errorf("drivePath(%q) = %v", path, got)
		}
	}
}

// released sunucunun ayırdığı bütün ses payını geri verdiğini doğrular.
func released(t *testing.T, s *Server, after string) {
	t.Helper()
	free := 0
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		s.audio.mu.Lock()
		free = s.audio.free
		s.audio.mu.Unlock()
		if free == maxAudioTotal {
			return
		}
	}
	t.Fatalf("%s: %d baytlık pay geri verilmedi", after, maxAudioTotal-free)
}

func fill(t *testing.T, s *Server) {
	t.Helper()
	if s.audio.take(maxAudioTotal) != nil {
		t.Fatal("ses payı baştan boş değil")
	}
}

var clip = app.STTRequest{Audio: audio.Clip{Samples: make([]float32, 1000)}}

// Bellekte yer yokken istemci sesi göndermeden bekler, yer açılınca iş biter.
func TestAudioWaitsForRoom(t *testing.T) {
	lim := defaultLimits
	lim.beat, lim.silence = 50*time.Millisecond, 700*time.Millisecond
	s, c := start(t, fake{transcribe: func(_ context.Context, r app.STTRequest) (*app.STTResult, error) {
		return &app.STTResult{Audio: r.Audio.Duration()}, nil
	}}, lim)
	fill(t, s)
	result := make(chan error, 1)
	go func() { _, err := c.Transcribe(context.Background(), clip); result <- err }()
	select {
	case err := <-result:
		t.Fatalf("yer yokken iş bitti: %v", err)
	case <-time.After(1500 * time.Millisecond): // yaşam iletileri istemciyi tutar
	}
	alive(t, c)
	s.audio.give(maxAudioTotal)
	if err := <-result; err != nil {
		t.Error(err)
	}
	released(t, s, "bekleyen iş")
}

// Beklerken vazgeçen istemciler yer açılmasa da bağlantıları bırakır.
func TestCancelWhileWaitingForRoom(t *testing.T) {
	lim := defaultLimits
	lim.beat = 50 * time.Millisecond
	s, c := start(t, fake{}, lim)
	fill(t, s)
	for range maxConnections {
		ctx, cancel := context.WithCancel(context.Background())
		c.Connected = func() { time.AfterFunc(100*time.Millisecond, cancel) }
		if _, err := c.Transcribe(ctx, clip); core.KindOf(err) != core.KindCanceled {
			t.Errorf("hata = %v", err)
		}
		cancel()
	}
	c.Connected = nil
	alive(t, c)
	s.audio.give(maxAudioTotal)
	released(t, s, "vazgeçen istemciler")
}

func TestCloseWhileWaitingForRoom(t *testing.T) {
	s, c := start(t, fake{}, defaultLimits)
	fill(t, s)
	c.Connected = func() { time.AfterFunc(200*time.Millisecond, func() { s.Close() }) }
	if _, err := c.Transcribe(context.Background(), clip); core.CodeOf(err) != CodeNotRunning || !NotSent(err) {
		t.Errorf("hata = %v", err)
	}
	s.Close()
}

func TestAudioRoomReturned(t *testing.T) {
	started := make(chan struct{})
	s, c := start(t, fake{transcribe: func(ctx context.Context, r app.STTRequest) (*app.STTResult, error) {
		switch r.Model {
		case "hata":
			return nil, core.Errorf(core.KindEngine, "motor hatası")
		case "uzun":
			close(started)
			<-ctx.Done()
			return nil, core.ContextError(ctx)
		}
		return &app.STTResult{}, nil
	}}, defaultLimits)
	req := clip
	if _, err := c.Transcribe(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	released(t, s, "başarı")
	req.Model = "hata"
	if _, err := c.Transcribe(context.Background(), req); core.KindOf(err) != core.KindEngine {
		t.Errorf("hata = %v", err)
	}
	released(t, s, "motor hatası")
	req.Model = "uzun"
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { <-started; cancel() }()
	if _, err := c.Transcribe(ctx, req); core.KindOf(err) != core.KindCanceled {
		t.Errorf("hata = %v", err)
	}
	released(t, s, "iptal")

	p := dial(t, c.name)
	if err := writeJSON(soon(p), request{Protocol: Protocol, Op: opTranscribe, STT: &sttArgs{}, Audio: 100}); err != nil {
		t.Fatal(err)
	}
	var r reply
	if data, err := readFrame(soon(p), maxReply); err != nil || json.Unmarshal(data, &r) != nil || !r.Ready {
		t.Fatalf("hazır yanıtı = %+v, %v", r, err)
	}
	s.audio.mu.Lock()
	held := maxAudioTotal - s.audio.free
	s.audio.mu.Unlock()
	if held != 100 {
		t.Errorf("ayrılan pay = %d", held)
	}
	_, _ = soon(p).Write([]byte{1})
	p.close()
	released(t, s, "yarım ses")
}

// Yazıya çevirme ses gitmeden başlamaz; hata kodu bunu ayırt ettirir.
func TestTranscribeStarted(t *testing.T) {
	lim := defaultLimits
	lim.silence = 200 * time.Millisecond
	accept := func(p *pipe) {
		_ = writeJSON(soon(p), hello{Protocol})
		_, _ = readFrame(soon(p), maxRequest)
	}
	for _, x := range []struct {
		name, code string
		notSent    bool
		do         func(*pipe)
	}{
		{"hazır demeden sustu", CodeBusy, false, func(p *pipe) { accept(p); _, _ = io.Copy(io.Discard, soon(p)) }},
		{"hazır demeden koptu", CodeNotRunning, true, accept},
		{"sesi alıp koptu", CodeLost, false, func(p *pipe) {
			accept(p)
			_ = writeJSON(soon(p), reply{Ready: true})
			_, _ = io.ReadFull(soon(p), make([]byte, 2000))
		}},
		{"sesi alıp sustu", CodeLost, false, func(p *pipe) {
			accept(p)
			_ = writeJSON(soon(p), reply{Ready: true})
			_, _ = io.Copy(io.Discard, soon(p))
		}},
	} {
		t.Run(x.name, func(t *testing.T) {
			c := impostor(t, lim, x.do)
			if _, err := c.Transcribe(context.Background(), clip); core.CodeOf(err) != x.code || NotSent(err) != x.notSent {
				t.Errorf("hata = %v (%s)", err, core.CodeOf(err))
			}
		})
	}
}

// Duraklatılmış konsol gibi yavaş geri çağrılar biten işi kopmuş göstermez.
func TestSlowCallbacks(t *testing.T) {
	lim := defaultLimits
	lim.linger, lim.request = 100*time.Millisecond, 200*time.Millisecond
	_, c := start(t, fake{speak: func(_ context.Context, r app.TTSRequest) (*app.TTSResult, error) {
		r.Progress(app.Progress{Chunk: 1, Chunks: 1})
		return &app.TTSResult{Chunks: 1}, nil
	}}, lim)
	connected, steps := 0, 0
	c.Connected = func() { time.Sleep(600 * time.Millisecond); connected++ }
	res, err := c.Speak(context.Background(), app.TTSRequest{
		Text: "a", Progress: func(app.Progress) { time.Sleep(600 * time.Millisecond); steps++ },
	})
	if err != nil || res.Chunks != 1 {
		t.Fatalf("sonuç = %+v, %v", res, err)
	}
	if connected != 1 || steps != 1 { // metot dönmeden çağrılmış olmalı
		t.Errorf("Connected %d, ilerleme %d kez", connected, steps)
	}
}

func TestPipeName(t *testing.T) {
	id, home := identity{user: "S-1-5-21-1", session: 1}, filepath.Join(t.TempDir(), "Echoink")
	base := pipeName(id, home)
	other := id
	other.user = "S-1-5-21-2"
	session := id
	session.session = 2
	for name, n := range map[string]string{
		"kullanıcı": pipeName(other, home), "oturum": pipeName(session, home), "veri kökü": pipeName(id, home+"2"),
	} {
		if n == base {
			t.Errorf("%s adı ayırmıyor", name)
		}
	}
	for _, same := range []string{strings.ToUpper(home), home + `\`, filepath.Join(home, "a", "..")} {
		if pipeName(id, same) != base {
			t.Errorf("%s aynı kök sayılmadı", same)
		}
	}
	if len(base) != len(`\\.\pipe\echoink-`)+32 || strings.Contains(base, "S-1") {
		t.Errorf("ad yalnız özet taşımalı: %s", base)
	}
}

func TestOtherHome(t *testing.T) {
	home := t.TempDir()
	s, err := Serve(filepath.Join(home, "bir"), fake{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for dir, running := range map[string]bool{"bir": true, "BIR": true, "iki": false} {
		c, err := NewClient(filepath.Join(home, dir))
		if err != nil {
			t.Fatal(err)
		}
		if running {
			alive(t, c)
		} else if _, err := c.Status(context.Background()); core.CodeOf(err) != CodeNotRunning {
			t.Errorf("%s: %v", dir, err)
		}
	}
}

func TestNameTaken(t *testing.T) {
	_, c := start(t, fake{}, defaultLimits)
	if s, err := serve(c.name, self(t), fake{}, defaultLimits); err == nil {
		s.Close()
		t.Error("aynı adla ikinci sunucu açıldı")
	}
	alive(t, c)
}

// TestSecurity çekirdeğin boruya gerçekten uyguladığı güvenlik tanımını okur.
func TestSecurity(t *testing.T) {
	id := self(t)
	p, err := createPipe(pipeName(id, t.TempDir()), id, true)
	if err != nil {
		t.Fatal(err)
	}
	defer p.close()
	const kernelObject, ownerDACLLabel = 6, 0x1 | 0x4 | 0x10
	var sd uintptr
	if r, _, _ := advapi32.NewProc("GetSecurityInfo").Call(uintptr(p.h), kernelObject, ownerDACLLabel, 0, 0, 0, 0, uintptr(unsafe.Pointer(&sd))); r != 0 {
		t.Fatal(syscall.Errno(r))
	}
	defer syscall.LocalFree(syscall.Handle(sd))
	var text *uint16
	var n uint32
	if r, _, err := advapi32.NewProc("ConvertSecurityDescriptorToStringSecurityDescriptorW").Call(sd, 1, ownerDACLLabel, uintptr(unsafe.Pointer(&text)), uintptr(unsafe.Pointer(&n))); r == 0 {
		t.Fatal(err)
	}
	defer syscall.LocalFree(syscall.Handle(unsafe.Pointer(text)))
	got := syscall.UTF16ToString(unsafe.Slice(text, n))
	// Tek izin geçerli kullanıcınındır; devralınan izin yoktur (P).
	if want := "O:" + id.user + "D:P(A;;FA;;;" + id.user + ")S:"; !strings.HasPrefix(got, want) {
		t.Errorf("güvenlik tanımı = %s\nbeklenen baş = %s", got, want)
	}
	if !strings.Contains(got, "(ML;;") {
		t.Errorf("bütünlük etiketi yok: %s", got)
	}
	var flags uint32
	if r, _, err := kernel32.NewProc("GetNamedPipeInfo").Call(uintptr(p.h), uintptr(unsafe.Pointer(&flags)), 0, 0, 0); r == 0 {
		t.Fatal(err)
	}
	if flags&pipeRejectRemote == 0 {
		t.Errorf("uzak istemciler reddedilmiyor: bayraklar %#x", flags)
	}
}
