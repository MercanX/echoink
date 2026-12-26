package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"echoink/internal/audio"
	"echoink/internal/core"
	"echoink/internal/lab"
	"echoink/internal/stt"
)

// Aygıt listesi ve kayıt taklittir; gerçek mikrofon açılmaz.
func TestSelectedMicrophone(t *testing.T) {
	a, _ := open(t)
	plugged := []audio.Device{{ID: "ğ-1", Name: "Kulaklık"}}
	a.devices = func() ([]audio.Device, error) { return plugged, nil }
	var asked []string
	a.recordFrom = func(_ context.Context, id string, _ <-chan struct{}, _ time.Duration) (audio.Clip, error) {
		asked = append(asked, id)
		return audio.Clip{}, nil
	}
	set := func(id string) error {
		_, err := a.UpdateSettings(func(s *Settings) { s.Microphone = id })
		return err
	}
	record := func() {
		t.Helper()
		if _, err := a.Record(context.Background(), nil, time.Second); err != nil {
			t.Fatal(err)
		}
	}
	record()
	if err := set("yok"); core.KindOf(err) != core.KindDevice || core.CodeOf(err) != "microphone_not_found" {
		t.Errorf("takılı olmayan mikrofon: %v", err)
	}
	if err := set("ğ-1"); err != nil {
		t.Fatal(err)
	}
	record()
	if len(asked) != 2 || asked[0] != "" || asked[1] != "ğ-1" {
		t.Errorf("istenen mikrofonlar = %q", asked)
	}
	// Mikrofon çıkarılınca öbür ayarlar değişebilir ve seçim korunur.
	plugged = nil
	if s, err := a.UpdateSettings(func(s *Settings) { s.Language = "en" }); err != nil || s.Microphone != "ğ-1" {
		t.Errorf("ayar = %+v, %v", s, err)
	}
}

func TestThreadsAndTranslate(t *testing.T) {
	a, _ := open(t)
	r, _, err := a.sttRequest(STTRequest{})
	if err != nil || r.Threads != min(4, runtime.NumCPU()) || r.Translate {
		t.Errorf("varsayılan = %+v, %v", r, err)
	}
	if _, err := a.UpdateSettings(func(s *Settings) { s.STTThreads = 1 }); err != nil {
		t.Fatal(err)
	}
	if r, _, err = a.sttRequest(STTRequest{Translate: true}); err != nil || r.Threads != 1 || !r.Translate {
		t.Errorf("ayardan = %+v, %v", r, err)
	}
	if r, _, err = a.sttRequest(STTRequest{Threads: 2}); err != nil || r.Threads != 2 {
		t.Errorf("istekten = %+v, %v", r, err)
	}
	_, err = a.UpdateSettings(func(s *Settings) { s.STTThreads = runtime.NumCPU() + 1 })
	if core.KindOf(err) != core.KindUsage || core.CodeOf(err) != "threads_invalid" {
		t.Errorf("fazla iş parçacığı: %v", err)
	}
}

func TestConsentLanguage(t *testing.T) {
	a, dir := open(t)
	v := NewVoice{Name: "English", Language: "en", Sample: sample(t, dir, 6), ConsentLanguage: "en"}
	if _, err := a.AddVoice(v); core.CodeOf(err) != "consent_required" || core.KindOf(err) != core.KindUsage {
		t.Errorf("izinsiz ekleme: %v", err)
	}
	v.Consent = true
	if _, err := a.AddVoice(v); err != nil {
		t.Fatal(err)
	}
	list, err := a.Voices()
	if err != nil || len(list) != 1 || !strings.HasPrefix(list[0].Consent.Statement, "This voice is mine") || list[0].Consent.Statement != ConsentText("en") {
		t.Errorf("profil = %+v, %v", list, err)
	}
	v.Name, v.ConsentLanguage = "Deutsch", "de"
	if _, err := a.AddVoice(v); core.KindOf(err) != core.KindUsage {
		t.Errorf("olmayan beyan dili: %v", err)
	}
	if ConsentText("tr") != ConsentStatement || CPUWarningText("tr") != CPUWarning || CPUWarningText("en") == CPUWarning {
		t.Error("beyan veya uyarı metni yanlış dilde")
	}
}

func TestWarningsHaveCodes(t *testing.T) {
	a, dir := open(t)
	if err := a.SaveWords([]string{strings.Repeat("uzun ", 400)}); err != nil {
		t.Fatal(err)
	}
	_, out, err := a.sttRequest(STTRequest{})
	if err != nil || len(out.Notices) == 0 || len(out.Notices) != len(out.Warnings) || out.Notices[0].Code != stt.NoticeWordsOverflow {
		t.Errorf("kelime uyarıları = %+v, %v", out, err)
	}
	addVoice(t, a, dir, "Ses")
	put(t, filepath.Join(a.Home(), "config", "settings.json"), []byte("{bozuk"))
	notices, err := a.RemoveVoiceNotices("Ses")
	if err != nil || len(notices) != 1 || notices[0].Code != "voice_setting_not_updated" || notices[0].Message == "" {
		t.Errorf("silme = %+v, %v", notices, err)
	}
}

// 127.0.0.1'deki test sunucusu kullanılır; internete çıkılmaz. Başarılı kurulum
// stt paketinde sınanır.
func TestInstallModelCancelAndFailure(t *testing.T) {
	a, _ := open(t)
	started := make(chan error, 1)
	bad := false
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if bad {
			rw.Write(bytes.Repeat([]byte("x"), 1000))
			return
		}
		rw.Header().Set("Content-Length", "1000000")
		rw.Write([]byte("ilk parça"))
		rw.(http.Flusher).Flush()
		started <- nil
		<-r.Context().Done()
	}))
	srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	srv.StartTLS()
	defer srv.Close()
	a.whisper.Client = srv.Client()
	a.whisper.Manifest.Models.Source = srv.URL + "/"

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.InstallModel(ctx, "base", nil) }()
	wait(t, "indirmenin başlaması", started)
	cancel()
	if err := wait(t, "InstallModel", done); core.KindOf(err) != core.KindCanceled {
		t.Errorf("iptal: %v", err)
	}
	bad = true
	if err := a.InstallModel(context.Background(), "base", nil); core.CodeOf(err) != "checksum_mismatch" {
		t.Errorf("yanlış özet: %v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(a.whisper.ModelDir, "*.bin")); len(left) != 0 {
		t.Errorf("model sayılacak dosya kaldı: %q", left)
	}
}

func TestLabResultsHideContent(t *testing.T) {
	a, _ := open(t)
	if list, err := a.LabResults(); err != nil || list == nil || len(list) != 0 {
		t.Errorf("boş klasör = %v, %v", list, err)
	}
	if _, err := os.Stat(a.Home()); !os.IsNotExist(err) {
		t.Error("okuma klasör oluşturdu")
	}
	store := lab.Store{Dir: filepath.Join(a.Home(), "lab")}
	e := lab.Experiment{
		ID: "1", Kind: "stt", Model: "base", Status: lab.StatusFail, Prompt: "gizli-ipucu", Files: []string{"gizli-dosya"},
		Output: &stt.Transcript{Text: "gizli-metin"}, Error: &lab.ErrorInfo{Kind: core.KindEngine, Message: "gizli-ileti", Code: "engine"},
	}
	if err := store.Save(e); err != nil {
		t.Fatal(err)
	}
	list, err := a.LabResults()
	if err != nil || len(list) != 1 || list[0].Model != "base" || list[0].ErrorKind != core.KindEngine {
		t.Fatalf("özet = %+v, %v", list, err)
	}
	if b, _ := json.Marshal(list); bytes.Contains(b, []byte("gizli")) {
		t.Errorf("içerik sızdı: %s", b)
	}
	put(t, filepath.Join(store.Dir, "2.json"), []byte("{bozuk"))
	if _, err := a.LabResults(); core.KindOf(err) != core.KindInput {
		t.Errorf("bozuk kayıt sessizce geçildi: %v", err)
	}
}
