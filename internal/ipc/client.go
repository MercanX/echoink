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
	CodeBusy       = "app_busy"            // açık ama yanıt vermiyor
	CodeLost       = "app_connection_lost" // iş gönderildikten sonra koptu
)

// NotSent işin uygulamaya hiç gönderilmediğini, yani başka yerde güvenle
// çalıştırılabileceğini bildirir. Yanıt vermeyen uygulamada (CodeBusy) yanlıştır:
// iş gönderilmemiştir ama modelin ikinci kez yüklenmesi kullanıcıya bırakılır.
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
	// Connected nil değilse uygulama doğrulandıktan sonra, iş gönderilmeden önce
	// çağrılır.
	Connected func()

	name, user string
	lim        limits
}

// NewClient home veri köküyle açılmış uygulamayı arar; henüz bağlanmaz.
func NewClient(home string) (*Client, error) {
	id, err := currentIdentity()
	if err != nil {
		return nil, core.Errorf(core.KindInternal, "kullanıcı kimliği okunamadı: %w", err)
	}
	return &Client{name: pipeName(id, home), user: id.user, lim: defaultLimits}, nil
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

// call isteği gönderir ve son yanıtı bekler. pcm nil değilse istekten sonra gider.
func (c *Client) call(ctx context.Context, req request, pcm []byte, progress func(app.Progress)) (reply, error) {
	req.Protocol = Protocol
	data, err := json.Marshal(req)
	if err != nil {
		return reply{}, core.Errorf(core.KindInternal, "istek hazırlanamadı: %w", err)
	}
	if len(data) > maxRequest || len(pcm) > maxAudio || !validText(req) {
		return reply{}, core.CodedErrorf(CodeUnsendable, core.KindInput, "iş açık uygulamaya iletilemeyecek kadar büyük veya metni UTF-8 değil")
	}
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
		c.Connected()
	}

	if err = writeFrame(within(c.lim.request), data); err == nil && pcm != nil {
		err = writeFrame(within(c.lim.audio), pcm)
	}
	for err == nil {
		var r reply
		if data, err = readFrame(within(c.lim.silence), maxReply); err != nil {
			break
		}
		if err = json.Unmarshal(data, &r); err != nil {
			break
		}
		if r.Progress != nil && progress != nil {
			progress(*r.Progress)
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
	if ctx.Err() != nil {
		return reply{}, core.ContextError(ctx)
	}
	return reply{}, lost()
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

// connect uygulamaya bağlanır ve aynı kullanıcıya ait olduğunu doğrular.
func (c *Client) connect(ctx context.Context) (*pipe, error) {
	for end := time.Now().Add(c.lim.connect); ; {
		if ctx.Err() != nil {
			return nil, core.ContextError(ctx)
		}
		p, err := openPipe(c.name)
		switch {
		case err == nil:
			if user, err := p.serverUser(); err != nil || user != c.user {
				p.close()
				return nil, core.CodedErrorf(CodeUntrusted, core.KindNotReady, "açık uygulamanın bu kullanıcıya ait olduğu doğrulanamadı")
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
