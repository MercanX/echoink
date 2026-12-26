package ipc

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"

	"echoink/internal/app"
	"echoink/internal/audio"
	"echoink/internal/core"
)

// Service borudan yapılabilen işlerdir; *app.App bunu karşılar. Metotlar aynı
// anda farklı goroutine'lerden çağrılır ve ctx bitince dönmelidir.
type Service interface {
	CheckSTT(ctx context.Context, req app.STTRequest) error
	Transcribe(ctx context.Context, req app.STTRequest) (*app.STTResult, error)
	Speak(ctx context.Context, req app.TTSRequest) (*app.TTSResult, error)
	Engines(ctx context.Context) ([]app.EngineStatus, error)
}

// Server açık uygulamanın dinleyen ucudur.
type Server struct {
	service Service
	lim     limits
	ctx     context.Context // Close'da biter
	cancel  context.CancelFunc
	closing syscall.Handle // ctx bitince işaretlenir; bekleyen boru işlemlerini keser
	work    sync.WaitGroup
	once    sync.Once
}

// Serve home veri kökü için gelen işleri arka planda service'e yaptırır. Aynı
// kök, kullanıcı ve oturum için ikinci sunucu veya adı kapmış başka bir süreç
// varsa hata döner; uygulama bu durumda iletmesiz çalışmayı sürdürebilir.
func Serve(home string, service Service) (*Server, error) {
	id, err := currentIdentity()
	if err != nil {
		return nil, core.Errorf(core.KindInternal, "kullanıcı kimliği okunamadı: %w", err)
	}
	return serve(pipeName(id, home), id, service, defaultLimits)
}

func serve(name string, id identity, service Service, lim limits) (*Server, error) {
	closing, err := newEvent()
	if err != nil {
		return nil, core.Errorf(core.KindInternal, "uygulama bağlantısı açılamadı: %w", err)
	}
	// Uçların hepsi baştan açılır ve kapanışa kadar tutulur; ad arada boşta
	// kalıp başkasınca kapılamaz.
	pipes := make([]*pipe, 0, maxConnections)
	for len(pipes) < maxConnections {
		p, err := createPipe(name, id, len(pipes) == 0)
		if err != nil {
			for _, p := range pipes {
				p.close()
			}
			_ = syscall.CloseHandle(closing)
			return nil, core.Errorf(core.KindInternal, "uygulama bağlantısı açılamadı; ad başka bir süreçte olabilir: %w", err)
		}
		pipes = append(pipes, p)
	}
	s := &Server{service: service, lim: lim, closing: closing}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	for _, p := range pipes {
		s.work.Add(1)
		go s.listen(p)
	}
	return s, nil
}

// Close yeni iş almayı bırakır, borudan gelen süren ve bekleyen işleri iptal eder
// ve bitmelerini bekler. App.Close'dan önce çağrılır; yeniden çağrılabilir.
func (s *Server) Close() error {
	s.once.Do(func() {
		s.cancel()
		procSetEvent.Call(uintptr(s.closing))
		s.work.Wait()
		_ = syscall.CloseHandle(s.closing)
	})
	return nil
}

func (s *Server) listen(p *pipe) {
	defer s.work.Done()
	defer p.close()
	for s.ctx.Err() == nil {
		switch err := p.accept(s.closing); err {
		case nil:
			s.handle(p)
		case errAborted:
		default: // istemci bağlanır bağlanmaz koptu; sürerse işlemciyi doldurmasın
			_, _ = syscall.WaitForSingleObject(s.closing, 50)
		}
		p.disconnect()
	}
}

// handle tek bağlantının işini yapar.
func (s *Server) handle(p *pipe) {
	broken := false
	send := func(v any) {
		if broken { // yarım kalmış iletinin ardına yazılamaz
			return
		}
		// Kapanışta da son yanıt gitsin diye closing ile kesilmez, süresi kısadır.
		broken = writeJSON(stream{p, p.abort, time.Now().Add(s.lim.write)}, v) != nil
	}
	send(hello{Protocol})
	req, clip, err := s.receive(p)
	if err != nil {
		var known *core.Error
		if errors.As(err, &known) {
			send(reply{Done: true, Error: newFailure(err)})
			// İstemci yanıtı okuyup kapatana kadar kalan verisi atılır.
			_, _ = io.Copy(io.Discard, stream{p, s.closing, time.Now().Add(s.lim.linger)})
		}
		return
	}

	ctx, cancel := context.WithCancel(s.ctx)
	defer cancel()
	gone := make(chan struct{})
	go func() { // istemci koparsa, ör. Ctrl+C, iş iptal olur
		defer close(gone)
		_, _ = stream{p: p, abort: p.abort}.Read(make([]byte, 1))
		cancel()
	}()
	progress, done := make(chan app.Progress, 64), make(chan reply, 1)
	go func() { done <- s.run(ctx, req, clip, progress) }()
	beat := time.NewTicker(s.lim.beat)
	defer beat.Stop()
	for running := true; running; {
		var r reply
		select {
		case v := <-progress:
			r.Progress = &v
		case <-beat.C:
		case r = <-done:
			running = false
			for len(progress) > 0 {
				v := <-progress
				send(reply{Progress: &v})
			}
		}
		if send(r); broken {
			cancel()
		}
	}
	select {
	case <-gone:
	case <-time.After(s.lim.linger):
	}
	p.interrupt()
	<-gone
}

// receive isteği okur ve denetler. İstemciye bildirilecek hatalar *core.Error
// türündedir; kopma ve süre aşımı değildir.
func (s *Server) receive(p *pipe) (req request, clip audio.Clip, err error) {
	bad := func() (request, audio.Clip, error) {
		return request{}, audio.Clip{}, core.Errorf(core.KindUsage, "uygulama isteği anlamadı")
	}
	large := func(err error) (request, audio.Clip, error) {
		if err == errTooLarge {
			err = core.Errorf(core.KindInput, "istek uygulamanın boyut sınırını aşıyor")
		}
		return request{}, audio.Clip{}, err
	}
	data, err := readFrame(stream{p, s.closing, time.Now().Add(s.lim.request)}, maxRequest)
	if err != nil {
		return large(err)
	}
	var version hello
	if json.Unmarshal(data, &version) != nil {
		return bad()
	}
	if version.Protocol != Protocol {
		return req, clip, core.CodedErrorf(CodeVersion, core.KindNotReady, "bağlantı sürümü farklı (uygulama %d, komut %d)", Protocol, version.Protocol)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&req) != nil || dec.More() {
		return bad()
	}
	switch req.Op {
	case opSpeak:
		if req.Speak == nil || req.STT != nil {
			return bad()
		}
		// Göreli yol uygulamanın klasörüne göre çözülürdü.
		if o := req.Speak.Output; o != "" && !filepath.IsAbs(o) {
			return req, clip, core.Errorf(core.KindUsage, "çıktı yolu tam yol olmalı")
		}
	case opTranscribe, opStatus:
		if req.Speak != nil || req.Op == opTranscribe && req.STT == nil {
			return bad()
		}
		if a := req.STT; a != nil && (a.Threads < 0 || a.Threads > runtime.NumCPU() || a.Timeout < 0) {
			return req, clip, core.Errorf(core.KindUsage, "iş parçacığı sayısı veya zaman aşımı geçersiz")
		}
	default:
		return req, clip, core.Errorf(core.KindUsage, "bu işlem uygulama bağlantısından yapılamaz")
	}
	if req.Op == opTranscribe {
		pcm, err := readFrame(stream{p, s.closing, time.Now().Add(s.lim.audio)}, maxAudio)
		if err != nil {
			return large(err)
		}
		if len(pcm)%2 != 0 {
			return bad()
		}
		clip.Samples = make([]float32, len(pcm)/2)
		for i := range clip.Samples {
			clip.Samples[i] = float32(int16(binary.LittleEndian.Uint16(pcm[2*i:]))) / (1 << 15)
		}
	}
	return req, clip, nil
}

func (s *Server) run(ctx context.Context, req request, clip audio.Clip, progress chan<- app.Progress) reply {
	r := reply{Done: true}
	var err error
	switch {
	case req.Op == opSpeak:
		a := req.Speak
		r.Speech, err = s.service.Speak(ctx, app.TTSRequest{
			Text: a.Text, Language: a.Language, Voice: a.Voice, Device: a.Device, Output: a.Output, Timeout: a.Timeout, Seed: a.Seed,
			Progress: func(p app.Progress) {
				select {
				case progress <- p:
				default: // yavaş istemci üretimi bekletmesin
				}
			},
		})
	case req.Op == opTranscribe:
		r.Text, err = s.service.Transcribe(ctx, req.STT.request(clip))
	case req.STT != nil:
		r.Status, err = &Status{}, s.service.CheckSTT(ctx, req.STT.request(clip))
	default:
		r.Status = &Status{}
		r.Status.Engines, err = s.service.Engines(ctx)
	}
	if err == nil {
		if data, jsonErr := json.Marshal(r); jsonErr != nil || len(data) > maxReply {
			err = core.Errorf(core.KindInternal, "sonuç uygulama bağlantısının boyut sınırını aşıyor; komutu --local ile çalıştırın")
		}
	}
	if err != nil {
		return reply{Done: true, Error: newFailure(err)}
	}
	return r
}

func (a sttArgs) request(clip audio.Clip) app.STTRequest {
	return app.STTRequest{
		Audio: clip, Language: a.Language, Model: a.Model, Threads: a.Threads, Timeout: a.Timeout, NoWords: a.NoWords, Translate: a.Translate,
	}
}

func newFailure(err error) *failure {
	return &failure{Kind: string(core.KindOf(err)), Code: core.CodeOf(err), Message: err.Error()}
}
