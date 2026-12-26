package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"echoink/internal/audio"
	"echoink/internal/core"
)

func TestSessionEnds(t *testing.T) {
	for _, c := range []struct {
		name string
		msg  uint32
		wp   uintptr
		want bool
	}{
		{"kilit", 0x2B1, 7, true},
		{"kullanıcı değişimi", 0x2B1, 2, true},
		{"uzak kopma", 0x2B1, 4, true},
		{"oturum kapatma", 0x2B1, 6, true},
		{"kilit açma", 0x2B1, 8, false},
		{"bağlanma", 0x2B1, 1, false},
		{"uyku", 0x218, 4, true},
		{"uyanma", 0x218, 7, false},
		{"güç kaynağı değişti", 0x218, 10, false},
		{"Windows kapanıyor", 0x16, 1, true},
		{"kapanma vazgeçildi", 0x16, 0, false},
		{"ilgisiz", 0x0F, 7, false},
	} {
		if got := sessionEnds(c.msg, c.wp); got != c.want {
			t.Errorf("%s = %v", c.name, got)
		}
	}
}

// Gerçek pencereye taklit ileti gönderilir; oturum kilitlenmez.
func TestWatchSession(t *testing.T) {
	events := make(chan struct{}, 8)
	stop, err := watchSession(func() { events <- struct{}{} })
	if err != nil {
		t.Fatal(err)
	}
	var hwnd uintptr
	watchers.Range(func(k, _ any) bool { hwnd = k.(uintptr); return false })
	send := user32.NewProc("SendMessageW")
	send.Call(hwnd, wmSessionChange, 8, 0)
	if len(events) != 0 {
		t.Error("kilit açma olay sayıldı")
	}
	send.Call(hwnd, wmSessionChange, wtsSessionLock, 0)
	if r, _, _ := send.Call(hwnd, wmPowerBroadcast, pbtSuspend, 0); r != 1 {
		t.Errorf("uyku iletisine yanıt = %d", r)
	}
	if len(events) != 2 {
		t.Errorf("%d olay geldi, 2 bekleniyordu", len(events))
	}
	stop()
	if r, _, _ := user32.NewProc("IsWindow").Call(hwnd); r != 0 {
		t.Error("pencere açık kaldı")
	}
	if again, err := watchSession(func() {}); err != nil {
		t.Errorf("ikinci izleme: %v", err)
	} else {
		again()
	}
}

func TestRecordStopsOnSessionEvent(t *testing.T) {
	clip := audio.Clip{Samples: make([]float32, audio.SampleRate)}
	untilDone := func(ctx context.Context, _ <-chan struct{}, _ time.Duration) (audio.Clip, error) {
		<-ctx.Done()
		return clip, core.ContextError(ctx)
	}
	finished := func(context.Context, <-chan struct{}, time.Duration) (audio.Clip, error) { return clip, nil }
	// lateEvent olayı kayıt bittikten sonra, izleme kapanırken verir.
	lateEvent := func(event func()) (func(), error) { return event, nil }
	quiet := func(func()) (func(), error) { return func() {}, nil }
	for _, c := range []struct {
		name  string
		watch func(func()) (func(), error)
		from  recorder
		kind  core.Kind
		text  string
	}{
		{"kayıt sürerken", func(event func()) (func(), error) {
			done := make(chan struct{})
			go func() { defer close(done); event() }()
			return func() { <-done }, nil
		}, untilDone, core.KindCanceled, "Hata: ekran kilidi"},
		{"kayıt biterken", lateEvent, finished, core.KindCanceled, "Hata: ekran kilidi"},
		{"olay yok", quiet, finished, "", "Kayıt bitti: 1.0 sn."},
		{"izlenemiyor", func(func()) (func(), error) { return nil, errors.New("yok") }, finished, "", "Uyarı: ekran kilidi"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var errOut bytes.Buffer
			a := &app{in: strings.NewReader(""), err: &errOut, watch: c.watch}
			start := time.Now()
			got, err := a.record(context.Background(), time.Minute, c.from)
			if err != nil {
				errOut.WriteString("Hata: " + err.Error())
			}
			if core.KindOf(err) != c.kind || !strings.Contains(errOut.String(), c.text) {
				t.Errorf("hata = %v, stderr = %s", err, errOut.String())
			}
			if (len(got.Samples) == 0) != (c.kind != "") {
				t.Errorf("%d örnek döndü", len(got.Samples))
			}
			if time.Since(start) >= micCloseWait {
				t.Error("olay mikrofon kapandığı halde bekledi")
			}
		})
	}
}

func TestRecordCanceledWhileFinishing(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var errOut bytes.Buffer
	a := &app{in: strings.NewReader(""), err: &errOut, watch: func(func()) (func(), error) { return func() {}, nil }}
	clip, err := a.record(ctx, time.Minute, func(context.Context, <-chan struct{}, time.Duration) (audio.Clip, error) {
		cancel()
		return audio.Clip{Samples: make([]float32, 9)}, nil
	})
	if core.KindOf(err) != core.KindCanceled || len(clip.Samples) != 0 {
		t.Errorf("hata = %v, %d örnek", err, len(clip.Samples))
	}
}
