// Package desktop Echoink'in Windows masaüstü arayüzüdür. Motorlara yalnız
// internal/app üzerinden erişir.
package desktop

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"echoink/internal/app"
	"echoink/internal/audio"
	"echoink/internal/core"
	"echoink/internal/winint"
)

// maxRecording unutulan kaydı bitirir; o ana kadarki ses yazıya çevrilir. Geçici seçim.
const maxRecording = 5 * time.Minute

var (
	errTooShort = errors.New("kayıt başlamadan bitirildi")
	// errInterrupted ekran kilidi, uyku veya oturum değişimidir; kayıt atılır.
	errInterrupted = errors.New("kullanıcı ekran başından ayrıldı")
)

type state int

const (
	idle state = iota
	preparing
	recording
	waiting      // kayıt bitti; line'daki önceki iş bekleniyor
	transcribing // aktarım bitene kadar sürer
)

// event arayüze bildirilen değişikliktir. State idle ise iş bitmiştir.
type event struct {
	State    state
	Text     string
	Err      error // yazıya çevirme hatası
	Sent     bool  // metin hedefe gönderildi
	SendErr  error // gönderilmedi; metin Text'te
	ClipLost bool
	Notices  []core.Notice
}

type sttService interface {
	CheckSTT(context.Context, app.STTRequest) error
	Transcribe(context.Context, app.STTRequest) (*app.STTResult, error)
}

// dictation tek bir kaydı baştan sona yürütür. Mikrofon yalnız start ile açılır.
type dictation struct {
	stt    sttService
	record func(ctx context.Context, stop <-chan struct{}, max time.Duration) (audio.Clip, error)
	send   func(ctx context.Context, t winint.Target, text string) (restored bool, err error)
	notify func(event) // beklemeden dönmelidir
	// line yazıya çevirme sırasıdır; CLI'dan gelen işler de buradan geçer (remote).
	line core.Queue

	mu      sync.Mutex
	state    state
	stopping bool
	closed   bool
	stopCh   chan struct{}
	cancelFn context.CancelCauseFunc
	wg       sync.WaitGroup
}

// start kaydı başlatır; süren iş varsa false döner. target nil ise metin yalnız
// önizlemeye gider. translate metni İngilizce ister ve kayıt boyunca değişmez.
func (d *dictation) start(target *winint.Target, translate bool) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed || d.state != idle {
		return false
	}
	ctx, cancel := context.WithCancelCause(context.Background())
	d.state, d.stopping, d.stopCh, d.cancelFn = preparing, false, make(chan struct{}), cancel
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		defer cancel(nil)
		ev := d.run(ctx, d.stopCh, target, translate)
		d.set(idle)
		if errors.Is(context.Cause(ctx), errInterrupted) {
			switch {
			case ev.Sent: // metin kilitten önce gitti
			case errors.Is(ev.SendErr, winint.ErrPartial):
				ev.SendErr = errors.Join(errInterrupted, ev.SendErr)
			default:
				ev = event{Err: errInterrupted}
			}
		}
		d.notify(ev)
	}()
	return true
}

func (d *dictation) set(s state) {
	d.mu.Lock()
	d.state = s
	d.mu.Unlock()
}

func (d *dictation) enter(s state) {
	d.set(s)
	d.notify(event{State: s})
}

func (d *dictation) run(ctx context.Context, stop <-chan struct{}, target *winint.Target, translate bool) event {
	d.notify(event{State: preparing})
	if err := d.stt.CheckSTT(ctx, app.STTRequest{Translate: translate}); err != nil {
		return event{Err: err}
	}
	select {
	case <-stop: // mikrofon hiç açılmadı
		return event{Err: errTooShort}
	default:
	}
	if ctx.Err() != nil {
		return event{Err: core.ContextError(ctx)}
	}
	d.enter(recording)
	clip, err := d.record(ctx, stop, maxRecording)
	if err != nil {
		return event{Err: err}
	}
	if ctx.Err() != nil { // kayıt biterken iptal edildi: ses yazıya çevrilmez
		return event{Err: core.ContextError(ctx)}
	}
	d.enter(waiting)
	res, err := transcribeInLine(ctx, &d.line, func(ctx context.Context) (*app.STTResult, error) {
		d.enter(transcribing)
		return d.stt.Transcribe(ctx, app.STTRequest{Audio: clip, Translate: translate})
	})
	if err != nil {
		return event{Err: err}
	}
	ev := event{Text: strings.TrimSpace(res.Transcript.Text), Notices: res.Notices}
	if target != nil {
		restored, err := d.send(ctx, *target, ev.Text)
		ev.Sent, ev.SendErr, ev.ClipLost = err == nil, err, !restored
	}
	return ev
}

// stop kaydı bitirir ve yazıya çevirmeye geçer.
func (d *dictation) stop() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if (d.state == preparing || d.state == recording) && !d.stopping {
		d.stopping = true
		close(d.stopCh)
	}
}

// cancel süren işi sonuçsuz bitirir.
func (d *dictation) cancel() { d.cancelWith(nil) }

// interrupt cancel gibidir; sonuç errInterrupted taşır.
func (d *dictation) interrupt() { d.cancelWith(errInterrupted) }

func (d *dictation) cancelWith(cause error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.state != idle {
		d.cancelFn(cause)
	}
}

func (d *dictation) current() state {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.state
}

// abort süren işi iptal eder ve yenisini engeller; beklemez.
func (d *dictation) abort() {
	d.mu.Lock()
	d.closed = true
	d.mu.Unlock()
	d.cancel()
}

// close süren işi iptal eder, mikrofonun kapanmasını ve panonun geri
// yüklenmesini bekler.
func (d *dictation) close() {
	d.abort()
	d.wg.Wait()
}

// tasks arka plan işleridir; aynı addan bir anda bir iş çalışır.
type tasks struct {
	mu      sync.Mutex
	closed  bool
	running map[string]context.CancelCauseFunc
	wg      sync.WaitGroup
}

// start fn'i arka planda çalıştırır; done, sonucunu iş artık sürmüyor sayılırken alır.
func (t *tasks) start(name string, fn func(context.Context) func(), done func(func())) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed || t.running[name] != nil {
		return false
	}
	if t.running == nil {
		t.running = map[string]context.CancelCauseFunc{}
	}
	ctx, cancel := context.WithCancelCause(context.Background())
	t.running[name] = cancel
	t.wg.Add(1)
	go func() {
		defer t.wg.Done()
		result := fn(ctx)
		cancel(nil)
		t.mu.Lock()
		delete(t.running, name)
		t.mu.Unlock()
		done(result)
	}()
	return true
}

func (t *tasks) active(name string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.running[name] != nil
}

func (t *tasks) cancel(name string) { t.stop(name, nil) }

// stop işi nedeniyle birlikte iptal eder; iş nedeni context.Cause ile okur.
func (t *tasks) stop(name string, cause error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if c := t.running[name]; c != nil {
		c(cause)
	}
}

// abort işleri iptal eder ve yenisini engeller; beklemez.
func (t *tasks) abort() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.closed = true
	for _, c := range t.running {
		c(nil)
	}
}

func (t *tasks) close() {
	t.abort()
	t.wg.Wait()
}
