package desktop

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"echoink/internal/app"
	"echoink/internal/audio"
	"echoink/internal/core"
	"echoink/internal/stt"
	"echoink/internal/winint"
	"echoink/locales"
)

type fakeSTT struct {
	checkErr, err error
	checkGate     chan struct{} // doluysa denetim kapanana kadar bekler
	text          string
	asked         *[]app.STTRequest // doluysa gelen istekler
}

func (f fakeSTT) CheckSTT(_ context.Context, r app.STTRequest) error {
	if f.asked != nil {
		*f.asked = append(*f.asked, r)
	}
	if f.checkGate != nil {
		<-f.checkGate
	}
	return f.checkErr
}
func (f fakeSTT) Transcribe(_ context.Context, r app.STTRequest) (*app.STTResult, error) {
	if f.asked != nil {
		*f.asked = append(*f.asked, r)
	}
	return &app.STTResult{Transcript: stt.Transcript{Text: f.text}}, f.err
}

type rig struct {
	d        dictation
	events   chan event
	recorded int
	clip     audio.Clip // durdurulan kaydın sonucu
	sent     []string
	sendErr  error
	top      map[uintptr]uintptr // üst düzey pencereye verilen son ShowWindow komutu
	fronted  int                 // öne alma ve odak istekleri
}

// takeShown pencerenin gösterilmesi istendiyse true döner ve isteği siler.
func (r *rig) takeShown(h uintptr) bool {
	shown := r.top[h] != 0
	delete(r.top, h)
	return shown
}

// newRig mikrofon yerine durdurulana veya iptal edilene kadar bekleyen kayıt koyar.
func newRig(s fakeSTT) *rig {
	r := &rig{events: make(chan event, 16), clip: audio.Clip{Samples: make([]float32, 16000)}}
	r.d.stt = s
	r.d.notify = func(e event) { r.events <- e }
	r.d.record = func(ctx context.Context, stop <-chan struct{}, _ time.Duration) (audio.Clip, error) {
		r.recorded++
		select {
		case <-stop:
			return r.clip, nil
		case <-ctx.Done():
			return audio.Clip{}, core.ContextError(ctx)
		}
	}
	r.d.send = func(_ context.Context, _ winint.Target, text string) (bool, error) {
		if r.sendErr == nil {
			r.sent = append(r.sent, text)
		}
		return true, r.sendErr
	}
	return r
}

func (r *rig) until(t *testing.T, want state) event {
	t.Helper()
	for {
		select {
		case e := <-r.events:
			if e.State == want {
				return e
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%v durumuna gelinmedi", want)
		}
	}
}

func TestDictationPreviewByDefault(t *testing.T) {
	r := newRig(fakeSTT{text: " merhaba "})
	if !r.d.start(nil, false) {
		t.Fatal("başlamadı")
	}
	r.until(t, recording)
	if r.d.start(nil, false) {
		t.Error("ikinci kayıt başladı")
	}
	r.d.stop()
	r.d.stop() // ikinci bırakma zararsızdır
	e := r.until(t, idle)
	if e.Err != nil || e.Text != "merhaba" || e.Sent || len(r.sent) != 0 {
		t.Errorf("%+v, gönderilen %q", e, r.sent)
	}
}

func TestDictationSend(t *testing.T) {
	for _, sendErr := range []error{nil, winint.ErrTargetChanged} {
		r := newRig(fakeSTT{text: "metin"})
		r.sendErr = sendErr
		r.d.start(&winint.Target{Window: 1}, false)
		r.until(t, recording)
		r.d.stop()
		e := r.until(t, idle)
		if e.Text != "metin" || e.Sent != (sendErr == nil) || !errors.Is(e.SendErr, sendErr) {
			t.Errorf("%+v", e)
		}
	}
}

func TestDictationNotReadyDoesNotRecord(t *testing.T) {
	r := newRig(fakeSTT{checkErr: core.Errorf(core.KindNotReady, "model yok")})
	r.d.start(nil, false)
	if e := r.until(t, idle); core.KindOf(e.Err) != core.KindNotReady || r.recorded != 0 {
		t.Errorf("%+v, kayıt %d", e, r.recorded)
	}
}

func TestDictationReleasedDuringCheckDoesNotRecord(t *testing.T) {
	gate := make(chan struct{})
	r := newRig(fakeSTT{checkGate: gate})
	r.d.start(nil, false)
	r.d.stop()
	close(gate)
	if e := r.until(t, idle); !errors.Is(e.Err, errTooShort) || r.recorded != 0 {
		t.Errorf("%+v, kayıt %d", e, r.recorded)
	}
}

func TestDictationCancelAndClose(t *testing.T) {
	r := newRig(fakeSTT{text: "x"})
	r.d.start(&winint.Target{Window: 1}, false)
	r.until(t, recording)
	r.d.cancel()
	if e := r.until(t, idle); core.KindOf(e.Err) != core.KindCanceled || len(r.sent) != 0 {
		t.Errorf("%+v", e)
	}
	r.d.start(nil, false)
	r.until(t, recording)
	r.d.close()
	if r.d.current() != idle || r.d.start(nil, false) {
		t.Error("kapanıştan sonra iş sürüyor veya yeni iş başladı")
	}
}

func TestTasks(t *testing.T) {
	var ts tasks
	wait := func(ctx context.Context) func() { <-ctx.Done(); return nil }
	// Sonuç bildirildiğinde aynı ad yeniden kullanılabilmelidir.
	done := func(func()) {
		if ts.active("a") && ts.active("b") {
			t.Error("biten iş sürüyor görünüyor")
		}
	}
	if !ts.start("a", wait, done) || ts.start("a", wait, done) || !ts.start("b", wait, done) {
		t.Error("aynı addan tek iş kuralı bozuk")
	}
	ts.close()
	if ts.start("c", wait, done) {
		t.Error("kapanıştan sonra iş başladı")
	}
}

func TestPrefs(t *testing.T) {
	home := t.TempDir()
	p, err := loadPrefs(home)
	if err != nil || p.AutoPaste {
		t.Fatalf("varsayılan: %+v, %v", p, err)
	}
	p.Hotkey, p.Mode, p.AutoPaste, p.UILanguage = "Ctrl+Shift+F9", modeToggle, true, "en"
	if err := savePrefs(home, p); err != nil {
		t.Fatal(err)
	}
	if got, err := loadPrefs(home); err != nil || got != p {
		t.Errorf("%+v, %v", got, err)
	}
	bad := p
	bad.Hotkey = "A"
	if err := savePrefs(home, bad); !errors.Is(err, winint.ErrHotkeyInvalid) {
		t.Error("geçersiz kısayol kaydedildi", err)
	}
	if err := os.WriteFile(prefsFile(home), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := loadPrefs(home); err == nil || got != defaultPrefs() {
		t.Errorf("bozuk dosya: %+v, %v", got, err)
	}
}

func TestLocales(t *testing.T) {
	tr, err := locales.Load("tr")
	if err != nil {
		t.Fatal(err)
	}
	en, err := locales.Load("en")
	if err != nil {
		t.Fatal(err)
	}
	verbs := regexp.MustCompile(`%[.\d]*[a-z]`)
	for k, v := range tr {
		if en[k] == "" || v == "" || !slices.Equal(verbs.FindAllString(v, -1), verbs.FindAllString(en[k], -1)) {
			t.Errorf("%s: %q / %q", k, v, en[k])
		}
	}
	if len(tr) != len(en) {
		t.Errorf("anahtar sayısı %d / %d", len(tr), len(en))
	}
	keys := regexp.MustCompile(`"((?:tab|dictate|speak|sounds|voices|words|models|settings|lab|mode|device|lang|tray|status|check|confirm|need|why|hotkey|error|app)\.[a-z_]+)"`)
	for _, file := range []string{"ui_windows.go", "pages_windows.go", "sounds_windows.go", "remote_windows.go", "layout.go"} {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range keys.FindAllStringSubmatch(string(src), -1) {
			if tr[m[1]] == "" {
				t.Errorf("dil dosyasında yok: %s", m[1])
			}
		}
	}
	for _, k := range []string{
		"code." + core.CodeMicrophoneNotFound, "code." + core.CodeMicrophoneOpen, "code." + core.CodeMicrophoneLost,
		"code." + core.CodeConsentRequired, "code." + core.CodeNoSpeech, "code." + core.CodeModelUnknown,
		"code." + core.CodeModelMissing, "code." + core.CodeModelCorrupt, "code." + core.CodeInstallBusy,
		"code." + core.CodeDownloadFailed, "code." + core.CodeChecksumMismatch, "code." + core.CodeDiskFull,
		"code." + core.CodeClipboardFailed, "code." + core.CodeThreadsInvalid,
		"notice.cpu_slow", "notice.voice_setting_not_updated", "notice.words_unsupported", "notice.words_overflow",
		"notice.lab_records_skipped",
		"keep.h0", "keep.h3", "keep.h12", "keep.h24", "keep.h72", "keep.h168",
	} {
		if tr[k] == "" {
			t.Errorf("kodun metni yok: %s", k)
		}
	}
	for _, k := range []core.Kind{core.KindInternal, core.KindUsage, core.KindNotReady, core.KindInput, core.KindEngine, core.KindTimeout, core.KindDevice} {
		if tr["error."+string(k)] == "" {
			t.Errorf("hata metni yok: %s", k)
		}
	}
}

func TestLayoutFitsWithoutOverlap(t *testing.T) {
	for _, size := range [][2]int{{minWidth, minHeight}, {680, 540}, {1600, 1000}} {
		places := layout(size[0], size[1])
		for i, a := range controls {
			p, ok := places[a.id]
			if !ok || p.w <= 0 || p.h < 20 || p.x < 0 || p.y < 0 || p.x+p.w > size[0] || p.y+p.h > size[1] {
				t.Errorf("%v: denetim %d dışarıda veya çok küçük: %+v", size, a.id, p)
			}
			for _, b := range controls[i+1:] {
				q := places[b.id]
				samePage := a.page == b.page || a.page == pageAll || b.page == pageAll
				if samePage && p.x < q.x+q.w && q.x < p.x+p.w && p.y < q.y+q.h && q.y < p.y+p.h {
					t.Errorf("%v: %d ile %d çakışıyor", size, a.id, b.id)
				}
			}
		}
	}
}

// hiddenUI gerçek ama gizli pencere kurar; kısayol, tepsi, pano, mikrofon ve
// açılış kaydına dokunmaz. Kayıt ve yazıya çevirme rig'in taklitleridir.
// Gösterme ve öne alma istekleri rig'e yazılır; ekrana pencere çıkmaz.
func hiddenUI(t *testing.T, s fakeSTT) (*ui, *rig) {
	t.Helper()
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	a, err := app.OpenAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	u, err := newUI(a)
	if err != nil {
		t.Fatal(err)
	}
	r := newRig(s)
	r.top = map[uintptr]uintptr{}
	u.showTop = func(h, cmd uintptr) { r.top[h] = cmd }
	u.toFront = func() { r.fronted++ }
	u.dict.stt, u.dict.record, u.dict.send = s, r.d.record, r.d.send
	u.microphones = func() ([]audio.Device, error) {
		return []audio.Device{{ID: "a", Name: "Masa"}, {ID: "b", Name: "Kulaklık"}}, nil
	}
	u.confirm = func(text string) bool {
		t.Errorf("beklenmeyen soru: %q", text)
		return false
	}
	u.playFile = func(context.Context, string) error {
		t.Error("beklenmeyen çalma")
		return nil
	}
	u.install = func(context.Context, string, func(int64, int64)) error {
		t.Error("düğmeye basılmadan indirme başladı")
		return nil
	}
	t.Cleanup(func() {
		if onScreen(u.hwnd) || onScreen(u.overlay) {
			t.Error("test ekranda pencere açtı")
		}
		u.shutdown()
		procDestroyWindow.Call(u.hwnd)
		active = nil
	})
	return u, r
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("beklenen olmadı: " + what)
		}
	}
}

// Kısayol, önceki kaydın sonucu arayüzde işlenmeden yeniden basılırsa yeni
// kayıt sürmelidir.
func TestRestartBeforePreviousResultIsHandled(t *testing.T) {
	u, r := hiddenUI(t, fakeSTT{text: "birinci"})
	inState := func(s state) func() bool { return func() bool { return u.dict.current() == s } }
	press := func() {
		if !u.dict.start(nil, false) {
			t.Fatal("kayıt başlamadı")
		}
		u.holding = true
	}
	press()
	eventually(t, "ilk kayıt", inState(recording))
	u.endHold()
	u.dict.wg.Wait() // sonuç kuyrukta, arayüz henüz işlemedi
	press()
	eventually(t, "ikinci kayıt", inState(recording))
	u.runPosted()
	if !r.takeShown(u.hwnd) || !r.takeShown(u.overlay) {
		t.Error("ilk metin veya süren kaydın göstergesi gösterilmedi")
	}
	if !u.holding || u.dict.stopping {
		t.Error("eski sonuç yeni kaydı bitirdi")
	}
	if got := getText(u.ctl[idPreview]); got != "birinci" {
		t.Errorf("ilk kaydın metni kayboldu: %q", got)
	}
	if getText(u.ctl[idRecord]) != u.t("dictate.stop") || getText(u.ctl[idStatus]) != u.t("status.recording") {
		t.Error("süren kayıt görünmüyor")
	}
}

// settle arka plan işlerini bekler ve sonuçlarını arayüzde işler.
func settle(u *ui) {
	u.tasks.wg.Wait()
	u.runPosted()
}

func loud(seconds int) audio.Clip {
	c := audio.Clip{Samples: make([]float32, seconds*audio.SampleRate)}
	for i := range c.Samples {
		c.Samples[i] = 0.5
	}
	return c
}

func TestRecordSampleAndAddProfile(t *testing.T) {
	u, r := hiddenUI(t, fakeSTT{})
	u.fillAll()
	r.clip = loud(6)
	exists := func() bool { _, err := os.Stat(u.sampleFile()); return err == nil }

	u.command(idVoiceRecord, 0)
	if u.stopSample == nil || getText(u.ctl[idVoiceRecord]) != u.t("voices.record_stop") {
		t.Fatal("örnek kaydı başlamadı veya görünmüyor")
	}
	if u.startDictation(nil) {
		t.Error("örnek kaydı sürerken dikte başladı")
	}
	u.setChecked(idConsent, true)
	u.command(idVoiceRecord, 0)
	settle(u)
	if u.stopSample != nil || u.voiceFile != u.sampleFile() || !exists() || u.checked(idConsent) {
		t.Fatalf("kayıt sonrası: örnek %q, izin %v", u.voiceFile, u.checked(idConsent))
	}

	setText(u.ctl[idVoiceName], "Şule")
	u.command(idVoiceAdd, 0)
	settle(u)
	if list, err := u.app.Voices(); err != nil || len(list) != 0 || getText(u.ctl[idStatus]) != u.t("need.consent") {
		t.Fatalf("izinsiz profil: %v, %v", list, err)
	}
	u.setChecked(idConsent, true)
	u.command(idVoiceAdd, 0)
	settle(u)
	if len(u.voices) != 1 || u.voices[0].Name != "Şule" || u.voices[0].Problem != "" {
		t.Fatalf("profil eklenmedi: %+v, %s", u.voices, getText(u.ctl[idStatus]))
	}
	if exists() || u.voiceFile != "" || u.checked(idConsent) {
		t.Error("örnek veya izin sonraki profile kaldı")
	}
}

func TestSampleIsNotKept(t *testing.T) {
	u, r := hiddenUI(t, fakeSTT{})
	exists := func() bool { _, err := os.Stat(u.sampleFile()); return err == nil }

	r.clip = loud(4) // 5 saniyenin altında
	u.command(idVoiceRecord, 0)
	u.command(idVoiceRecord, 0)
	settle(u)
	if exists() || u.voiceFile != "" || !strings.Contains(getText(u.ctl[idStatus]), "4.0") {
		t.Errorf("kısa örnek kabul edildi: %s", getText(u.ctl[idStatus]))
	}

	r.clip = loud(6)
	u.command(idVoiceRecord, 0)
	u.cancelAll()
	settle(u)
	if exists() || u.voiceFile != "" || u.stopSample != nil {
		t.Error("iptal edilen örnek kaldı")
	}

	for _, drop := range []func(){
		func() { u.setSample(`C:\baska.wav`, 0) }, // kullanıcı başka dosya seçti
		u.shutdown,
	} {
		u.command(idVoiceRecord, 0)
		u.command(idVoiceRecord, 0)
		settle(u)
		if !exists() {
			t.Fatal("örnek kaydedilmedi")
		}
		drop()
		if exists() {
			t.Error("kullanılmayan örnek silinmedi")
		}
	}
}

func TestSampleWaitsForDictation(t *testing.T) {
	u, _ := hiddenUI(t, fakeSTT{})
	if !u.startDictation(nil) {
		t.Fatal("dikte başlamadı")
	}
	u.command(idVoiceRecord, 0)
	if u.stopSample != nil {
		t.Error("dikte sürerken örnek kaydı başladı")
	}
}

func TestWords(t *testing.T) {
	u, _ := hiddenUI(t, fakeSTT{})
	u.loadWords(false)
	settle(u)
	setText(u.ctl[idWords], "Echoink\n\n  Ankara \nŞule\nEchoink\n"+strings.Repeat("a", 700))
	u.command(idWordsSave, 0)
	settle(u)
	want := []string{"Echoink", "Ankara", "Şule", strings.Repeat("a", 700)}
	if got, err := u.app.Words(); err != nil || !slices.Equal(got, want) {
		t.Errorf("%q, %v", got, err)
	}
	if got := getText(u.ctl[idStatus]); got != u.t("status.words_saved", 4, 1, 1) {
		t.Errorf("durum %q", got)
	}

	// Okunamayan dosyanın üstüne boş liste yazılamamalıdır.
	if err := os.WriteFile(u.app.WordsFile(), []byte{0xff, 0xfe, 'a'}, 0o600); err != nil {
		t.Fatal(err)
	}
	u.command(idWordsReload, 0)
	settle(u)
	if r, _, _ := user32.NewProc("IsWindowEnabled").Call(u.ctl[idWordsSave]); r != 0 {
		t.Error("okunamayan liste kaydedilebiliyor")
	}
}

func TestSettingsKeepOtherChangesAndReset(t *testing.T) {
	u, _ := hiddenUI(t, fakeSTT{})
	u.load()
	settle(u)
	// CLI bu sırada Ayarlar sayfasında olmayan varsayılan sesi değiştirir.
	sample := filepath.Join(t.TempDir(), "ornek.wav")
	if err := os.WriteFile(sample, audio.EncodeWAV(loud(6)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := u.app.AddVoice(app.NewVoice{Name: "Şule", Language: "tr", Sample: sample, Consent: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := u.app.UpdateSettings(func(s *app.Settings) { s.Voice = "Şule" }); err != nil {
		t.Fatal(err)
	}
	send(u.ctl[idLang], 0x14E, uintptr(slices.Index(speechLangs, "fr")), 0)
	u.command(idSaveSettings, 0)
	u.tasks.wg.Wait() // sonucu işlemek gerçek kısayolu kaydederdi
	if s, err := u.app.Settings(); err != nil || s.Voice != "Şule" || s.Language != "fr" {
		t.Errorf("%+v, %v", s, err)
	}

	file := filepath.Join(filepath.Dir(u.app.WordsFile()), "settings.json")
	if err := os.WriteFile(file, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := u.app.Settings(); err == nil {
		t.Fatal("bozuk ayar okundu")
	}
	u.postMu.Lock()
	u.posted = nil
	u.postMu.Unlock()
	u.resetSettings()
	settle(u)
	if s, err := u.app.Settings(); err != nil || s != u.settings || s.Language == "fr" {
		t.Errorf("sıfırlama: %+v, %v", s, err)
	}
	if got := getText(u.ctl[idStatus]); !strings.Contains(got, filepath.Dir(file)) {
		t.Errorf("yedek yolu gösterilmedi: %q", got)
	}
}

func TestHiddenWindow(t *testing.T) {
	u, r := hiddenUI(t, fakeSTT{})
	u.settings = app.Settings{Language: "fr", STTModel: "base", TTSDevice: "cpu"}
	u.voices = []app.Voice{{Name: "Bozuk", Problem: "x"}, {Name: "Şule", Language: "tr"}}
	u.settings.Voice = "Şule"
	u.fillAll()
	if pick(speechLangs, u.selected(idLang)) != "fr" || pick(devices, u.selected(idDevice)) != "cpu" || pick(u.models, u.selected(idModel)) != "base" {
		t.Error("ayarlar ekrana yansımadı")
	}
	if i := u.selected(idSpeakVoice); i != 1 || u.usable()[i-1] != "Şule" {
		t.Errorf("profil seçimi %d", i)
	}

	u.onDictation(event{Text: "İlk satır\nikinci 😀", SendErr: winint.ErrTargetChanged})
	if !r.takeShown(u.hwnd) {
		t.Error("gönderilemeyen metin için pencere gösterilmedi")
	}
	if got := getText(u.ctl[idPreview]); got != "İlk satır\nikinci 😀" {
		t.Errorf("önizleme %q", got)
	}
	if got := getText(u.ctl[idStatus]); !strings.Contains(got, u.t("why.changed")) {
		t.Errorf("durum %q", got)
	}

	p := u.prefs
	p.UILanguage = "en"
	u.prefs, u.texts = p, mustLoad(t, "en")
	u.retext()
	if got := getText(u.ctl[idRecord]); got != "Start recording" {
		t.Errorf("dil değişmedi: %q", got)
	}
	u.shutdown()
	if u.run("x", func(context.Context) func() { return func() {} }) {
		t.Error("kapanıştan sonra iş başladı")
	}
}

func mustLoad(t *testing.T, lang string) map[string]string {
	t.Helper()
	m, err := locales.Load(lang)
	if err != nil {
		t.Fatal(err)
	}
	return m
}
