package ipc

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"syscall"
	"time"
	"unicode/utf8"

	"echoink/internal/app"
	"echoink/internal/audio"
	"echoink/internal/core"
)

// Bağlantı hatalarının kararlı kodları (bkz. core.CodeOf).
const (
	CodeNotRunning = "app_not_running"
	CodeUntrusted  = "app_untrusted"
	CodeVersion    = "app_version"
	CodeUnsendable = "app_unsendable"
	CodeBusy       = "app_busy"            // açık ama yanıt vermiyor; iş başlamadı
	CodeLost       = "app_connection_lost" // iş gönderildikten sonra koptu
)

// NotSent işin uygulamada başlamadığını ve kendiliğinden başka yerde
// çalıştırılabileceğini bildirir. Yanıt vermeyen uygulamada (CodeBusy) yanlıştır:
// iş başlamamıştır ama modelin ikinci kez yüklenmesi çağırana bırakılır.
func NotSent(err error) bool {
	switch core.CodeOf(err) {
	case CodeNotRunning, CodeUntrusted, CodeVersion, CodeUnsendable:
		return true
	}
	return false
}

// Client işleri açık uygulamaya yaptırır. Metotları app.App'tekilerle aynı
// sonucu ve hataları verir; her çağrı ayrı bağlantı kurar.
type Client struct {
	// Connected nil değilse uygulama doğrulanınca çağrılır. O ve ilerleme işlevi
	// sırayla, ayrı bir goroutine'den ve metot dönmeden önce çağrılır; yavaş
	// olmaları (ör. duraklatılmış konsol) bağlantıyı bekletmez.
	Connected func()

	name string
	id   identity
	lim  limits
}

// NewClient home veri köküyle açılmış uygulamayı arar; henüz bağlanmaz.
func NewClient(home string) (*Client, error) {
	id, err := currentIdentity()
	if err != nil {
		return nil, core.Errorf(core.KindInternal, "kullanıcı kimliği okunamadı: %w", err)
	}
	return &Client{name: pipeName(id, home), id: id, lim: defaultLimits}, nil
}

// Status uygulamanın motor durumunu verir.
func (c *Client) Status(ctx context.Context) (*Status, error) {
	r, err := c.call(ctx, request{Op: opStatus}, nil, nil)
	if err == nil && r.Status == nil {
		err = lost()
	}
	return r.Status, err
}

// CheckSTT bkz. app.App.CheckSTT.
func (c *Client) CheckSTT(ctx context.Context, req app.STTRequest) error {
	_, err := c.call(ctx, request{Op: opStatus, STT: newSTTArgs(req)}, nil, nil)
	return err
}

// Transcribe bkz. app.App.Transcribe.
func (c *Client) Transcribe(ctx context.Context, req app.STTRequest) (*app.STTResult, error) {
	const header = 44 // EncodeWAV başlığı; sunucuya yalnız örnekler gider
	r, err := c.call(ctx, request{Op: opTranscribe, STT: newSTTArgs(req)}, audio.EncodeWAV(req.Audio)[header:], nil)
	if err == nil && r.Text == nil {
		err = lost()
	}
	return r.Text, err
}

// Speak bkz. app.App.Speak. Göreli çıktı yolu bu sürecin klasörüne göre çözülür.
func (c *Client) Speak(ctx context.Context, req app.TTSRequest) (*app.TTSResult, error) {
	a := &speakArgs{
		Text: req.Text, Language: req.Language, Voice: req.Voice, Device: req.Device, Output: req.Output, Timeout: req.Timeout, Seed: req.Seed,
	}
	if a.Output != "" {
		var err error
		if a.Output, err = filepath.Abs(a.Output); err != nil {
			return nil, core.Errorf(core.KindInput, "çıktı yolu geçersiz: %w", err)
		}
		if !drivePath(a.Output) {
			return nil, core.CodedErrorf(CodeUnsendable, core.KindInput, "ağ, aygıt veya özel çıktı yolu açık uygulamaya iletilmez")
		}
	}
	r, err := c.call(ctx, request{Op: opSpeak, Speak: a}, nil, req.Progress)
	if err == nil && r.Speech == nil {
		err = lost()
	}
	return r.Speech, err
}

func newSTTArgs(r app.STTRequest) *sttArgs {
	return &sttArgs{Language: r.Language, Model: r.Model, Threads: r.Threads, Timeout: r.Timeout, NoWords: r.NoWords, Translate: r.Translate}
}

func lost() error {
	return core.CodedErrorf(CodeLost, core.KindEngine, "açık uygulamayla bağlantı koptu; iş yarıda kalmış olabilir, yeniden başlatılmadı")
}

func notAnswering() error {
	return core.CodedErrorf(CodeBusy, core.KindTimeout, "açık uygulama yanıt vermiyor; uygulamayı kapatın veya komutu --local ile çalıştırın")
}

// call isteği gönderir ve son yanıtı bekler. pcm yalnız transcribe'da, sunucu
// hazır olunca gider.
func (c *Client) call(ctx context.Context, req request, pcm []byte, progress func(app.Progress)) (reply, error) {
	req.Protocol, req.Audio = Protocol, len(pcm)
	data, err := json.Marshal(req)
	if err != nil {
		return reply{}, core.Errorf(core.KindInternal, "istek hazırlanamadı: %w", err)
	}
	if len(data) > maxRequest || len(pcm) > maxAudio || !validText(req) {
		return reply{}, core.CodedErrorf(CodeUnsendable, core.KindInput, "iş açık uygulamaya iletilemeyecek kadar büyük veya metni UTF-8 değil")
	}
	calls, called := make(chan func(), 64), make(chan struct{})
	go func() {
		defer close(called)
		for f := range calls {
			f()
		}
	}()
	defer func() { close(calls); <-called }() // p kapandıktan sonra
	p, err := c.connect(ctx)
	if err != nil {
		return reply{}, err
	}
	defer p.close()
	finished := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { p.interrupt(); close(finished) })
	defer func() {
		if !stop() {
			<-finished // p kapanmadan önce
		}
	}()
	within := func(d time.Duration) stream { return stream{p, p.abort, time.Now().Add(d)} }

	first, err := readFrame(within(c.lim.hello), maxHello)
	switch {
	case ctx.Err() != nil:
		return reply{}, core.ContextError(ctx)
	case err == errDeadline:
		return reply{}, notAnswering()
	case errors.Is(err, io.EOF):
		return reply{}, notRunning() // tam kapanırken bağlanıldı
	}
	var server hello
	if err != nil || json.Unmarshal(first, &server) != nil || server.Protocol != Protocol {
		return reply{}, core.CodedErrorf(CodeVersion, core.KindNotReady, "açık uygulamanın bağlantı sürümü farklı (uygulama %d, komut %d)", server.Protocol, Protocol)
	}
	if c.Connected != nil {
		calls <- c.Connected
	}

	started := req.Op != opTranscribe // iş başlamış olabilir
	err = writeFrame(within(c.lim.request), data)
	for err == nil {
		var r reply
		if data, err = readFrame(within(c.lim.silence), maxReply); err != nil {
			break
		}
		if err = json.Unmarshal(data, &r); err != nil {
			break
		}
		if r.Ready && !started {
			started = true
			_, err = within(c.lim.audio).Write(pcm)
			continue
		}
		if r.Progress != nil && progress != nil {
			select {
			case calls <- func() { progress(*r.Progress) }:
			default: // gösterilemeyen ilerleme okumayı bekletmesin
			}
		}
		if r.Error != nil {
			code := r.Error.Code
			if code == r.Error.Kind {
				code = ""
			}
			return reply{}, core.CodedErrorf(code, core.Kind(r.Error.Kind), "%s", r.Error.Message)
		}
		if r.Done {
			return r, nil
		}
	}
	switch {
	case ctx.Err() != nil:
		return reply{}, core.ContextError(ctx)
	case started:
		return reply{}, lost()
	case err == errDeadline:
		return reply{}, notAnswering()
	}
	return reply{}, notRunning()
}

// validText JSON'un bozuk UTF-8'i sessizce değiştirmesini önler.
func validText(r request) bool {
	list := []string{}
	if a := r.Speak; a != nil {
		list = append(list, a.Text, a.Language, a.Voice, a.Device, a.Output)
	}
	if a := r.STT; a != nil {
		list = append(list, a.Language, a.Model)
	}
	for _, s := range list {
		if !utf8.ValidString(s) {
			return false
		}
	}
	return true
}

func notRunning() error {
	return core.CodedErrorf(CodeNotRunning, core.KindNotReady, "Echoink uygulaması açık değil")
}

// verify sunucuya içerik gönderilebileceğini denetler (bkz. trusted).
func (c *Client) verify(p *pipe) bool {
	server, err := p.server()
	if err != nil {
		return false
	}
	owner, label, err := p.object()
	return err == nil && trusted(c.id, server, owner, label)
}

// connect uygulamaya bağlanır ve onu doğrular.
func (c *Client) connect(ctx context.Context) (*pipe, error) {
	for end := time.Now().Add(c.lim.connect); ; {
		if ctx.Err() != nil {
			return nil, core.ContextError(ctx)
		}
		p, err := openPipe(c.name)
		switch {
		case err == nil:
			if !c.verify(p) {
				p.close()
				return nil, core.CodedErrorf(CodeUntrusted, core.KindNotReady, "açık uygulamanın bu kullanıcıya ait olduğu ve yetkisinin bu komuttan düşük olmadığı doğrulanamadı")
			}
			return p, nil
		case err == errPipeBusy && time.Now().Before(end):
			waitPipe(c.name, 100*time.Millisecond)
		case err == errPipeBusy:
			return nil, notAnswering()
		case errors.Is(err, syscall.ERROR_FILE_NOT_FOUND):
			return nil, notRunning()
		case errors.Is(err, syscall.ERROR_ACCESS_DENIED):
			return nil, core.CodedErrorf(CodeUntrusted, core.KindNotReady, "açık uygulamaya erişim yok (yönetici olarak açılmış olabilir)")
		default:
			return nil, core.CodedErrorf(CodeUntrusted, core.KindNotReady, "açık uygulamaya bağlanılamadı: %w", err)
		}
	}
}
