package app

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"testing"

	"echoink/internal/audio"
	"echoink/internal/core"
)

func open(t *testing.T) (*App, string) {
	t.Helper()
	dir := t.TempDir()
	a, err := OpenAt(filepath.Join(dir, "Veri ğ"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	return a, dir
}

// sample yapay bir tondur; kimsenin sesi değildir.
func sample(t *testing.T, dir string, seconds int) string {
	t.Helper()
	s := make([]float32, seconds*audio.SampleRate)
	for i := range s {
		s[i] = float32(0.5 * math.Sin(float64(i)/10))
	}
	path := filepath.Join(dir, "örnek.wav")
	if err := os.WriteFile(path, audio.EncodeWAV(audio.Clip{Samples: s}), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestVoiceLifecycle(t *testing.T) {
	a, dir := open(t)
	v := NewVoice{Name: "Işıl Sesi", Language: "tr", Sample: sample(t, dir, 6)}
	if _, err := a.AddVoice(v); core.KindOf(err) != core.KindUsage {
		t.Fatalf("izinsiz ekleme: %v", err)
	}
	if _, err := os.Stat(a.Home()); !os.IsNotExist(err) {
		t.Error("izinsiz ekleme dosya yazdı")
	}
	v.Consent = true
	p, err := a.AddVoice(v)
	if err != nil {
		t.Fatal(err)
	}
	if p.Consent.Statement != ConsentStatement || p.Consent.ConfirmedAt.IsZero() || p.SampleMS != 6000 {
		t.Errorf("profil = %+v", p)
	}
	if _, err := a.AddVoice(v); core.KindOf(err) != core.KindInput {
		t.Errorf("aynı ad: %v", err)
	}
	for _, name := range []string{"", ".", "..", `a\b`, "a/b", "C:x", " a", "-", "a\n"} {
		bad := v
		bad.Name = name
		if _, err := a.AddVoice(bad); core.KindOf(err) != core.KindUsage {
			t.Errorf("ad %q: %v", name, err)
		}
	}
	s, _ := a.Settings()
	s.Voice = p.Name
	if err := a.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	if _, err := a.RenameVoice(p.Name, "Yeni ad"); err != nil {
		t.Fatal(err)
	}
	if s, _ = a.Settings(); s.Voice != "Yeni ad" {
		t.Errorf("ayar eski adda kaldı: %q", s.Voice)
	}
	// Eklendikten sonra değiştirilen örnek kullanılmaz.
	file := filepath.Join(a.Home(), "voices", p.ID, "sample.wav")
	if err := os.WriteFile(file, []byte("başka"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Speak(context.Background(), TTSRequest{Text: "a", Output: filepath.Join(dir, "a.wav")}); core.KindOf(err) != core.KindInput {
		t.Errorf("değişmiş örnek: %v", err)
	}
	if err := a.RemoveVoice("yeni AD"); err != nil {
		t.Fatal(err)
	}
	if s, _ = a.Settings(); s.Voice != "" {
		t.Errorf("silinen profil ayarda kaldı: %q", s.Voice)
	}
	if e, _ := os.ReadDir(filepath.Join(a.Home(), "voices")); len(e) != 0 {
		t.Errorf("dosya kaldı: %v", e)
	}
}

func TestShortSampleAndBrokenProfile(t *testing.T) {
	a, dir := open(t)
	if _, err := a.AddVoice(NewVoice{Name: "Kısa", Language: "tr", Sample: sample(t, dir, 2), Consent: true}); core.KindOf(err) != core.KindInput {
		t.Errorf("kısa örnek: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(a.Home(), "voices", "bozuk"), 0o700); err != nil {
		t.Fatal(err)
	}
	list, err := a.Voices()
	if err != nil || len(list) != 1 || list[0].Problem == "" {
		t.Fatalf("liste = %+v, %v", list, err)
	}
	if err := a.RemoveVoice(list[0].Name); err != nil {
		t.Errorf("bozuk kayıt silinemedi: %v", err)
	}
}

func TestSettingsAndWords(t *testing.T) {
	a, _ := open(t)
	if s, err := a.Settings(); err != nil || s.STTModel != "base" || s.Language != "tr" {
		t.Errorf("varsayılan = %+v, %v", s, err)
	}
	if err := a.SaveWords([]string{"Python", " GitHub ", ""}); err != nil {
		t.Fatal(err)
	}
	if w, err := a.Words(); err != nil || len(w) != 2 || w[1] != "GitHub" {
		t.Errorf("kelimeler = %q, %v", w, err)
	}
	if err := os.WriteFile(filepath.Join(a.Home(), "config", "settings.json"), []byte("{bozuk"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Settings(); core.KindOf(err) != core.KindInput {
		t.Errorf("bozuk ayar sessizce geçildi: %v", err)
	}
}

func TestClosedAppRejectsWork(t *testing.T) {
	a, dir := open(t)
	a.Close()
	if _, err := a.Speak(context.Background(), TTSRequest{Text: "a", Output: filepath.Join(dir, "a.wav")}); err == nil {
		t.Error("kapalı servis iş kabul etti")
	}
}
