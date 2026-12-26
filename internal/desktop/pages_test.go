package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"echoink/internal/app"
	"echoink/internal/audio"
	"echoink/internal/core"
	"echoink/internal/lab"
)

func enabled(u *ui, id int) bool {
	r, _, _ := user32.NewProc("IsWindowEnabled").Call(u.ctl[id])
	return r != 0
}

func TestTranslateIsOptIn(t *testing.T) {
	var asked []app.STTRequest
	u, r := hiddenUI(t, fakeSTT{text: "hello", asked: &asked})
	dictate := func() string {
		asked = nil
		if !u.startDictation(nil) {
			t.Fatal("kayıt başlamadı")
		}
		r2 := func() bool { return u.dict.current() == recording }
		eventually(t, "kayıt", r2)
		u.runPosted()
		status := getText(u.ctl[idStatus])
		if enabled(u, idTranslate) {
			t.Error("kayıt sürerken çeviri işareti değişebiliyor")
		}
		u.dict.stop()
		u.dict.wg.Wait()
		u.runPosted()
		if !r.takeShown(u.hwnd) {
			t.Error("gönderilmeyen metin için pencere gösterilmedi")
		}
		return status
	}
	mark := u.t("status.translate_mark")

	if status := dictate(); len(asked) != 2 || asked[0].Translate || asked[1].Translate || strings.Contains(status, mark) {
		t.Errorf("varsayılan çeviri açık: %+v, %q", asked, status)
	}
	if strings.Contains(getText(u.ctl[idHint]), u.t("dictate.translate_on")) {
		t.Error("kapalıyken çeviri açık yazıyor")
	}

	u.setChecked(idTranslate, true)
	u.command(idTranslate, 0)
	if !strings.Contains(getText(u.ctl[idHint]), u.t("dictate.translate_on")) {
		t.Error("kısayolu da etkilediği yazmıyor")
	}
	if status := dictate(); len(asked) != 2 || !asked[0].Translate || !asked[1].Translate || !strings.Contains(status, mark) {
		t.Errorf("çeviri istenmedi veya görünmüyor: %+v, %q", asked, status)
	}
	if !enabled(u, idTranslate) || r.recorded != 2 {
		t.Error("kayıt bitince çeviri işareti açılmadı")
	}
}

func TestMicrophoneAndThreads(t *testing.T) {
	u, _ := hiddenUI(t, fakeSTT{})
	u.load()
	settle(u)
	if u.selected(idMic) != 0 || u.selected(idThreads) != 0 || len(u.mics) != 3 {
		t.Fatalf("varsayılan seçim %d, %d, %+v", u.selected(idMic), u.selected(idThreads), u.mics)
	}
	send(u.ctl[idMic], 0x14E, 2, 0)
	send(u.ctl[idThreads], 0x14E, 1, 0)
	u.openPage(pageSettings) // yeniden listeleme kaydedilmemiş seçimi bozmaz
	settle(u)
	if u.selected(idMic) != 2 || u.selected(idThreads) != 1 {
		t.Fatalf("seçim kayboldu: %d, %d", u.selected(idMic), u.selected(idThreads))
	}
	// Servis kaydederken gerçek aygıt listesine bakar (mikrofonu açmaz); taklit
	// aygıt orada olmadığı için kayıt, seçim değişmeden ve hatayla reddedilir.
	u.command(idSaveSettings, 0)
	settle(u)
	if s, err := u.app.Settings(); err != nil || s.Microphone != "" || s.STTThreads != 0 ||
		getText(u.ctl[idStatus]) != u.t("code.microphone_not_found") || u.selected(idMic) != 2 {
		t.Fatalf("takılı olmayan mikrofon: %+v, %v, %q", s, err, getText(u.ctl[idStatus]))
	}

	// Kayıtlı mikrofon çıkarılmışsa listede öyle görünür, başkası seçilmez.
	saved, err := json.Marshal(app.Settings{Language: "tr", STTModel: "base", TTSDevice: "cpu", Microphone: "eski"})
	if err != nil {
		t.Fatal(err)
	}
	config := filepath.Dir(u.app.WordsFile())
	if err := os.MkdirAll(config, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(config, "settings.json"), saved, 0o600); err != nil {
		t.Fatal(err)
	}
	u.load()
	settle(u)
	if i := u.selected(idMic); i != 3 || u.mics[i].ID != "eski" || u.mics[i].Name != u.t("settings.mic_missing") {
		t.Fatalf("seçim %d, %+v", i, u.mics)
	}

	// Kullanıcı Windows varsayılanını seçip kaydeder.
	send(u.ctl[idMic], 0x14E, 0, 0)
	send(u.ctl[idThreads], 0x14E, 1, 0)
	u.command(idSaveSettings, 0)
	u.tasks.wg.Wait() // sonucu işlemek gerçek kısayolu kaydederdi
	if s, err := u.app.Settings(); err != nil || s.Microphone != "" || s.STTThreads != 1 {
		t.Errorf("%+v, %v", s, err)
	}
}

// withMissing listede kurulu olmayan tek model bırakır.
func withMissing(u *ui) {
	u.settings.STTModel = "base"
	u.catalog = []app.ModelStatus{{Name: "tiny", Ready: true}, {Name: "base"}}
	u.fillCatalog()
}

func TestInstallModel(t *testing.T) {
	u, _ := hiddenUI(t, fakeSTT{})
	withMissing(u)
	if u.selected(idModelList) != 1 || !enabled(u, idInstall) || enabled(u, idInstallCancel) {
		t.Fatal("eksik model kurulabilir görünmüyor")
	}

	// Eksik modelde dikte kurma sayfasını açar ama indirmez (hiddenUI denetler).
	u.onDictation(event{Err: core.CodedErrorf(core.CodeModelMissing, core.KindNotReady, "x")})
	settle(u)
	if u.page != pageModels || u.selected(idModelList) != 1 || getText(u.ctl[idStatus]) != u.t("code.model_missing") {
		t.Errorf("sayfa %d, durum %q", u.page, getText(u.ctl[idStatus]))
	}

	var name string
	result := core.CodedErrorf(core.CodeDownloadFailed, core.KindEngine, "x")
	u.install = func(_ context.Context, n string, progress func(int64, int64)) error {
		name = n
		progress(5e6, 10e6)
		return result
	}
	u.command(idInstall, 0)
	settle(u)
	if name != "base" || getText(u.ctl[idInstall]) != u.t("models.retry") || !enabled(u, idInstall) ||
		getText(u.ctl[idStatus]) != u.t("code.download_failed") || getText(u.ctl[idInstallState]) != u.t("models.failed", "base") {
		t.Errorf("hata: %q, %q, %q", name, getText(u.ctl[idStatus]), getText(u.ctl[idInstallState]))
	}

	// İptal: ilerleme görünür, iptal düğmesi işi durdurur.
	reached := make(chan struct{})
	u.install = func(ctx context.Context, _ string, progress func(int64, int64)) error {
		progress(5e6, 10e6)
		close(reached)
		<-ctx.Done()
		return core.ContextError(ctx)
	}
	u.command(idInstall, 0)
	<-reached
	u.runPosted()
	if got := getText(u.ctl[idInstallState]); !strings.Contains(got, "5.0 / 10.0") || enabled(u, idInstall) || !enabled(u, idInstallCancel) {
		t.Errorf("ilerleme %q", got)
	}
	u.cancelAll() // Esc indirmeyi durdurmaz
	if !u.tasks.active("install") {
		t.Error("genel iptal indirmeyi durdurdu")
	}
	u.command(idInstallCancel, 0)
	settle(u)
	if u.installing != "" || enabled(u, idInstallCancel) || getText(u.ctl[idStatus]) != u.t("status.canceled") {
		t.Errorf("iptal: %q", getText(u.ctl[idStatus]))
	}

	u.install = func(context.Context, string, func(int64, int64)) error { return nil }
	u.command(idInstall, 0)
	settle(u)
	if !u.catalog[1].Ready || enabled(u, idInstall) || getText(u.ctl[idInstallState]) != u.t("models.done", "base") {
		t.Error("kurulan model hazır görünmüyor")
	}
}

func TestShutdownCancelsInstall(t *testing.T) {
	u, _ := hiddenUI(t, fakeSTT{})
	withMissing(u)
	canceled := false
	u.install = func(ctx context.Context, _ string, _ func(int64, int64)) error {
		select {
		case <-ctx.Done():
			canceled = true
		case <-time.After(5 * time.Second):
		}
		return ctx.Err()
	}
	u.command(idInstall, 0)
	u.shutdown()
	if !canceled {
		t.Error("kapanış indirmeyi iptal etmedi")
	}
}

func TestCodedMessages(t *testing.T) {
	u, _ := hiddenUI(t, fakeSTT{})
	missing := core.CodedErrorf(core.CodeMicrophoneNotFound, core.KindDevice, "servis iletisi")
	for _, lang := range []string{"tr", "en"} {
		u.texts = mustLoad(t, lang)
		if got := u.errText(missing); got != u.texts["code.microphone_not_found"] || strings.Contains(got, "servis") {
			t.Errorf("%s: %q", lang, got)
		}
		if got := u.errText(core.CodedErrorf("yeni_kod", core.KindDevice, "servis iletisi")); !strings.Contains(got, "servis iletisi") {
			t.Errorf("%s bilinmeyen kod: %q", lang, got)
		}
		if got := u.errText(errors.New("düz hata")); !strings.Contains(got, "düz hata") {
			t.Errorf("%s kodsuz: %q", lang, got)
		}
		got := u.withNotices("tamam", []core.Notice{{Code: "cpu_slow", Message: "a"}, {Code: "yeni_uyari", Message: "servis uyarısı"}})
		if got != "tamam\n"+u.texts["notice.cpu_slow"]+"\nservis uyarısı" {
			t.Errorf("%s uyarı: %q", lang, got)
		}
	}
}

func TestConsentFollowsLanguage(t *testing.T) {
	u, _ := hiddenUI(t, fakeSTT{})
	p := u.prefs
	p.UILanguage = "tr"
	u.setPrefs(p)
	u.setChecked(idConsent, true)
	u.setPrefs(p)
	if !u.checked(idConsent) {
		t.Error("dil değişmeden izin kalktı")
	}
	p.UILanguage = "en"
	u.setPrefs(p)
	u.retext()
	if u.checked(idConsent) || getText(u.ctl[idConsent]) != app.ConsentText("en") || app.ConsentText("en") == app.ConsentText("tr") {
		t.Errorf("izin %v, metin %q", u.checked(idConsent), getText(u.ctl[idConsent]))
	}

	sample := filepath.Join(t.TempDir(), "ornek.wav")
	if err := os.WriteFile(sample, audio.EncodeWAV(loud(6)), 0o600); err != nil {
		t.Fatal(err)
	}
	u.fillAll()
	u.setSample(sample, 0)
	setText(u.ctl[idVoiceName], "Ada")
	u.setChecked(idConsent, true)
	u.command(idVoiceAdd, 0)
	settle(u)
	if len(u.voices) != 1 {
		t.Fatalf("profil eklenmedi: %s", getText(u.ctl[idStatus]))
	}
	found := false
	_ = filepath.WalkDir(u.app.Home(), func(path string, d os.DirEntry, err error) error {
		if err == nil && filepath.Ext(path) == ".json" {
			b, _ := os.ReadFile(path)
			found = found || strings.Contains(string(b), app.ConsentText("en"))
		}
		return nil
	})
	if !found {
		t.Error("görünen dildeki beyan profile yazılmadı")
	}
}

func TestLabPage(t *testing.T) {
	u, _ := hiddenUI(t, fakeSTT{})
	show := func() string {
		u.openPage(pageLab)
		settle(u)
		return getText(u.ctl[idLab])
	}
	if got := show(); got != u.t("lab.empty") {
		t.Errorf("boş liste %q", got)
	}
	dir := filepath.Join(u.app.Home(), "lab")
	at := time.Date(2026, 1, 2, 3, 4, 0, 0, time.Local)
	for _, e := range []lab.Experiment{
		{ID: "20260102-030400-aaaaaa", Time: at, Kind: "stt", Status: lab.StatusOK, Model: "eski-model"},
		{ID: "20260103-030400-bbbbbb", Time: at.AddDate(0, 0, 1), Kind: "tts", Status: lab.StatusFail, Model: "yeni-model",
			Error: &lab.ErrorInfo{Code: "deneme_kodu"}, Metrics: lab.Metrics{TotalMS: core.Measured(1234)}},
	} {
		if err := (lab.Store{Dir: dir}).Save(e); err != nil {
			t.Fatal(err)
		}
	}
	got := show()
	older, newer := strings.Index(got, "eski-model"), strings.Index(got, "yeni-model")
	if newer < 0 || older < newer {
		t.Errorf("sıra yanlış: %q", got)
	}
	for _, want := range []string{"NOT RUN", "1234", "deneme_kodu", u.t("lab.fail"), "2026-01-02 03:04"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q yok: %q", want, got)
		}
	}

	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	if len(files) == 0 {
		t.Fatal("kayıt dosyası yok")
	}
	if err := os.WriteFile(files[0], []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	got = show()
	if !strings.Contains(got, u.t("notice.lab_records_skipped")) || !strings.Contains(got, "yeni-model") || strings.Contains(got, "eski-model") {
		t.Errorf("bozuk kayıt bildirilmedi veya sağlam kayıt gizlendi: %q", got)
	}
}
