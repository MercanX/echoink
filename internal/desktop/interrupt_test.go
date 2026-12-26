package desktop

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"echoink/internal/app"
	"echoink/internal/audio"
	"echoink/internal/core"
	"echoink/internal/winint"
)

// Testler gerçek kilit veya uyku başlatmaz; Windows'un göndereceği iletiyi
// pencere yordamına doğrudan verir.

func TestLockAndSuspendDiscardDictation(t *testing.T) {
	for name, m := range map[string]struct {
		msg uint32
		wp  uintptr
	}{
		"uyku":               {wmPowerBroadcast, pbtSuspend},
		"kilit":              {wmSessionChange, wtsSessionLock},
		"uzak oturum koptu":  {wmSessionChange, wtsRemoteDisconnect},
		"kullanıcı değişti":  {wmSessionChange, wtsConsoleDisconnect},
		"oturum kapatılıyor": {wmSessionChange, wtsSessionLogoff},
	} {
		t.Run(name, func(t *testing.T) {
			var asked []app.STTRequest
			u, r := hiddenUI(t, fakeSTT{text: "gizli metin", asked: &asked})
			if !u.startDictation(&winint.Target{Window: 1}) {
				t.Fatal("kayıt başlamadı")
			}
			u.holding = true
			eventually(t, "kayıt", func() bool { return u.dict.current() == recording })
			if _, done := u.handle(u.hwnd, m.msg, m.wp, 0); !done {
				t.Fatal("ileti işlenmedi")
			}
			u.dict.wg.Wait()
			u.runPosted()
			if !r.takeShown(u.hwnd) || r.fronted != 0 {
				t.Error("pencere gösterilmedi veya odak istendi")
			}
			if len(asked) != 1 { // yalnız CheckSTT
				t.Errorf("ses yazıya çevrildi: %d istek", len(asked))
			}
			if len(r.sent) != 0 || getText(u.ctl[idPreview]) != "" {
				t.Errorf("metin aktarıldı: %q, %q", r.sent, getText(u.ctl[idPreview]))
			}
			if u.holding || getText(u.ctl[idStatus]) != u.t("status.interrupted") {
				t.Errorf("neden görünmüyor: %q", getText(u.ctl[idStatus]))
			}
		})
	}
}

func TestOtherSessionMessagesKeepRecording(t *testing.T) {
	u, _ := hiddenUI(t, fakeSTT{})
	u.startDictation(nil)
	eventually(t, "kayıt", func() bool { return u.dict.current() == recording })
	u.handle(u.hwnd, wmSessionChange, 8, 0)   // kilit açıldı
	u.handle(u.hwnd, wmPowerBroadcast, 10, 0) // pil durumu değişti
	time.Sleep(20 * time.Millisecond)
	if u.dict.current() != recording {
		t.Error("ilgisiz ileti kaydı durdurdu")
	}
}

func TestLockWhileIdleSaysNothing(t *testing.T) {
	u, _ := hiddenUI(t, fakeSTT{})
	before := getText(u.ctl[idStatus])
	u.handle(u.hwnd, wmSessionChange, wtsSessionLock, 0)
	u.runPosted()
	if got := getText(u.ctl[idStatus]); got != before {
		t.Errorf("kayıt yokken ileti: %q", got)
	}
}

// Kayıt durdurulduğu anda kilit gelirse ses yine yazıya çevrilmemelidir.
func TestInterruptBeatsFinishedRecording(t *testing.T) {
	var asked []app.STTRequest
	r := newRig(fakeSTT{text: "x", asked: &asked})
	r.d.record = func(context.Context, <-chan struct{}, time.Duration) (audio.Clip, error) {
		r.d.interrupt()
		return r.clip, nil
	}
	r.d.start(&winint.Target{Window: 1}, false)
	if e := r.until(t, idle); !errors.Is(e.Err, errInterrupted) || len(asked) != 1 || len(r.sent) != 0 {
		t.Errorf("%+v, istek %d, gönderilen %q", e, len(asked), r.sent)
	}
}

func TestLockDuringTypingKeepsText(t *testing.T) {
	r := newRig(fakeSTT{text: "uzun metin"})
	r.d.send = func(context.Context, winint.Target, string) (bool, error) {
		r.d.interrupt()
		return true, errors.Join(winint.ErrPartial, context.Canceled)
	}
	r.d.start(&winint.Target{Window: 1}, false)
	r.until(t, recording)
	r.d.stop()
	e := r.until(t, idle)
	if e.Text != "uzun metin" || !errors.Is(e.SendErr, winint.ErrPartial) || !errors.Is(e.SendErr, errInterrupted) {
		t.Errorf("%+v", e)
	}
}

func TestLockDiscardsSampleButKeepsOld(t *testing.T) {
	u, r := hiddenUI(t, fakeSTT{})
	r.clip = loud(6)
	record := func() { u.command(idVoiceRecord, 0) }
	record()
	record()
	settle(u)
	old, err := os.ReadFile(u.sampleFile())
	if err != nil {
		t.Fatal(err)
	}
	u.setChecked(idConsent, true)
	keeps := func(what string) {
		t.Helper()
		now, err := os.ReadFile(u.sampleFile())
		if err != nil || string(now) != string(old) || u.voiceFile != u.sampleFile() || !u.checked(idConsent) {
			t.Errorf("%s: eski örnek korunmadı (%v)", what, err)
		}
		if _, err := os.Stat(u.newSampleFile()); err == nil {
			t.Errorf("%s: yarım örnek kaldı", what)
		}
	}

	record()
	u.handle(u.hwnd, wmSessionChange, wtsSessionLock, 0)
	settle(u)
	if !r.takeShown(u.hwnd) {
		t.Error("örnek kaydı kesilince pencere gösterilmedi")
	}
	keeps("kilit")
	if u.stopSample != nil || getText(u.ctl[idStatus]) != u.t("status.interrupted") {
		t.Errorf("neden görünmüyor: %q", getText(u.ctl[idStatus]))
	}

	r.clip = loud(4)
	record()
	record()
	settle(u)
	keeps("kısa kayıt")

	record()
	u.cancelAll()
	settle(u)
	keeps("iptal")

	r.clip = loud(7)
	record()
	record()
	settle(u)
	if now, err := os.ReadFile(u.sampleFile()); err != nil || len(now) <= len(old) || u.checked(idConsent) {
		t.Errorf("yeni örnek eskisinin yerine geçmedi: %v", err)
	}
}

func TestStartupRemovesLeftoverSamples(t *testing.T) {
	runtime.LockOSThread() // pencere iletileri onu açan iş parçacığında işlenir
	t.Cleanup(runtime.UnlockOSThread)
	home := t.TempDir()
	temp := filepath.Join(home, "temp")
	if err := os.MkdirAll(temp, 0o700); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(temp, "baska.wav")
	left := []string{filepath.Join(temp, "desktop-sample.wav"), filepath.Join(temp, "desktop-sample-new.wav")}
	for _, p := range append(left, other) {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	a, err := app.OpenAt(home)
	if err != nil {
		t.Fatal(err)
	}
	u, err := newUI(a)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		u.shutdown()
		procDestroyWindow.Call(u.hwnd)
		active = nil
	})
	for _, p := range left {
		if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("kalan örnek silinmedi: %s", filepath.Base(p))
		}
	}
	if _, err := os.Stat(other); err != nil {
		t.Errorf("başka dosyaya dokunuldu: %v", err)
	}
}

func TestQuitDoesNotWaitForStuckWork(t *testing.T) {
	u, _ := hiddenUI(t, fakeSTT{})
	release := make(chan struct{})
	t.Cleanup(func() { close(release) }) // hiddenUI'nin kapanışından önce çalışır
	u.dict.record = func(context.Context, <-chan struct{}, time.Duration) (audio.Clip, error) {
		<-release // iptale uymayan aygıt
		return audio.Clip{}, errors.New("geç")
	}
	u.closeWait = 50 * time.Millisecond
	if err := os.MkdirAll(filepath.Dir(u.sampleFile()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(u.sampleFile(), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	u.startDictation(nil)
	eventually(t, "kayıt", func() bool { return u.dict.current() == recording })
	u.quit()
	isWindow := user32.NewProc("IsWindow")
	eventually(t, "pencerenin kapanması", func() bool {
		u.runPosted()
		r, _, _ := isWindow.Call(u.hwnd)
		return r == 0
	})
	if _, err := os.Stat(u.sampleFile()); err == nil {
		t.Error("örnek çıkışta silinmedi")
	}
	if r, _, _ := isWindow.Call(u.overlay); r != 0 {
		t.Error("kayıt göstergesi açık kaldı")
	}
}

// Sahipli pencereyi Windows, sahibi küçültülünce gizler.
func TestOverlayHasNoOwner(t *testing.T) {
	u, _ := hiddenUI(t, fakeSTT{})
	if owner, _, _ := user32.NewProc("GetWindow").Call(u.overlay, 4 /* GW_OWNER */); owner != 0 {
		t.Error("gösterge ana pencereye bağlı; küçültülünce gizlenir")
	}
}

func TestPartialTextMessage(t *testing.T) {
	u, r := hiddenUI(t, fakeSTT{})
	u.onDictation(event{Text: "tam metin", SendErr: errors.Join(winint.ErrPartial, winint.ErrTargetChanged)})
	if !r.takeShown(u.hwnd) {
		t.Error("kısmen yazılan metin için pencere gösterilmedi")
	}
	if getText(u.ctl[idPreview]) != "tam metin" || getText(u.ctl[idStatus]) != u.t("status.partial", u.t("why.changed")) {
		t.Errorf("%q, %q", getText(u.ctl[idPreview]), getText(u.ctl[idStatus]))
	}
}

func TestSessionWatchFailureIsShownOnce(t *testing.T) {
	u, _ := hiddenUI(t, fakeSTT{})
	calls, result := 0, errors.New("hizmet hazır değil")
	u.registerSession = func(uintptr) error { calls++; return result }
	u.watchSession()
	if getText(u.ctl[idStatus]) != u.t("status.no_lock_watch") || u.sessionOK {
		t.Errorf("uyarı yok: %q", getText(u.ctl[idStatus]))
	}
	u.status("başka")
	u.watchSession()
	if getText(u.ctl[idStatus]) != "başka" {
		t.Error("uyarı yinelendi")
	}
	result = nil
	u.watchSession()
	u.watchSession()
	if !u.sessionOK || calls != 3 {
		t.Errorf("yeniden deneme: %v, %d", u.sessionOK, calls)
	}
	u.sessionOK = false // gerçek kayıt yapılmadı; kapanışta kaldırılmasın
}

func TestModelStateSeparatesMissingAndCorrupt(t *testing.T) {
	u, _ := hiddenUI(t, fakeSTT{})
	seen := map[string]bool{}
	for _, code := range []string{core.CodeModelMissing, core.CodeModelCorrupt, "not_ready"} {
		seen[u.modelState(app.ModelStatus{Name: "base", Engine: "whisper.cpp", Code: code})] = true
	}
	if len(seen) != 3 {
		t.Errorf("nedenler ayrılmıyor: %v", seen)
	}
	speech := app.ModelStatus{Engine: "chatterbox", Code: core.CodeModelMissing}
	if got := u.modelState(speech); strings.Contains(got, "GB") {
		t.Errorf("bilinmeyen boyut yazıldı: %q", got)
	}
	speech.DownloadBytes = 3_200_000_000
	if got := u.modelState(speech); !strings.Contains(got, "3.2 GB") || !strings.Contains(got, "Python") {
		t.Errorf("boyut açıklanmadı: %q", got)
	}

	withMissing(u)
	u.onDictation(event{Err: core.CodedErrorf(core.CodeModelCorrupt, core.KindNotReady, "x")})
	if got := getText(u.ctl[idModelInfo]); !strings.Contains(got, u.t("models.corrupt")) {
		t.Errorf("bozuk model eksik görünüyor: %q", got)
	}
}
