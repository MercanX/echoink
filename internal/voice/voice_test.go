package voice

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"echoink/internal/audio"
	"echoink/internal/core"
)

// request yapay bir ton kullanır; kimsenin sesi değildir.
func request(t *testing.T, name string, seconds int) AddRequest {
	t.Helper()
	s := make([]float32, seconds*audio.SampleRate)
	for i := range s {
		s[i] = float32(0.5 * math.Sin(float64(i)/10))
	}
	path := filepath.Join(t.TempDir(), "örnek ses.wav")
	write(t, path, string(audio.EncodeWAV(audio.Clip{Samples: s})))
	return AddRequest{Name: name, Language: "tr", Sample: path, Consent: true}
}

func write(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestBrokenAndUnconsentedProfilesAreUnusable(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "sesler ğ")}
	write(t, filepath.Join(s.Dir, "bozuk", profileFile), "{yarım")
	write(t, filepath.Join(s.Dir, "izinsiz", profileFile), `{"name":"Ayşe","language":"tr"}`)
	list, err := s.List()
	if err != nil || len(list) != 2 {
		t.Fatalf("liste = %+v, %v", list, err)
	}
	for _, p := range list {
		if p.Problem == "" || p.Name != p.ID {
			t.Errorf("sorun bildirilmedi: %+v", p)
		}
		if _, err := s.Get(p.Name); core.KindOf(err) != core.KindInput {
			t.Errorf("Get(%s): %v", p.Name, err)
		}
		if _, err := s.Rename(p.Name, "Yeni"); core.KindOf(err) != core.KindInput {
			t.Errorf("Rename(%s): %v", p.Name, err)
		}
		if err := s.Remove(p.Name); err != nil || exists(filepath.Join(s.Dir, p.ID)) {
			t.Errorf("Remove(%s): %v", p.Name, err)
		}
	}
	if _, err := s.Get("Ayşe"); core.KindOf(err) != core.KindInput {
		t.Errorf("izinsiz profil adıyla bulundu: %v", err)
	}
}

func TestNameConflicts(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "sesler")}
	for _, name := range []string{"Birinci", "Öykü"} {
		if _, err := s.Add(request(t, name, 6)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Add(request(t, "öYKÜ", 6)); core.KindOf(err) != core.KindInput {
		t.Errorf("ekleme: %v", err)
	}
	if _, err := s.Rename("Birinci", "öykü"); core.KindOf(err) != core.KindInput {
		t.Errorf("ad değiştirme: %v", err)
	}
	if p, err := s.Rename("öykü", "ÖYKÜ"); err != nil || p.Name != "ÖYKÜ" {
		t.Errorf("kendi adının harf büyüklüğü: %+v, %v", p, err)
	}
	if list, _ := s.List(); len(list) != 2 {
		t.Errorf("liste = %+v", list)
	}
}

func TestLongSampleIsRejected(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "sesler")}
	if _, err := s.Add(request(t, "Uzun", 121)); core.KindOf(err) != core.KindInput {
		t.Errorf("err = %v", err)
	}
	if exists(s.Dir) {
		t.Error("reddedilen ekleme klasör oluşturdu")
	}
}

func TestCleanTempRemovesOnlyAbandonedAdds(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "sesler ğ")}
	old := time.Now().Add(-2 * tempAge)
	age := func(path string) {
		t.Helper()
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		dir, file       string
		oldFile, oldDir bool
		removed         bool
	}{
		{".tmp-1", sampleFile, true, true, true},
		{".tmp-2", sampleFile, false, false, false}, // başka süreç ekliyor
		{".tmp-3", sampleFile, false, true, false},  // dosya hâlâ yazılıyor
		{".tmp-4", "notlar.txt", true, true, false}, // create'in yazmadığı dosya
		{".tmp-yedek", sampleFile, true, true, false},
		{"0123", sampleFile, true, true, false},
	} {
		file := filepath.Join(s.Dir, tc.dir, tc.file)
		write(t, file, "ses")
		if tc.oldFile {
			age(file)
		}
		if tc.oldDir {
			age(filepath.Dir(file))
		}
		s.CleanTemp()
		if exists(file) == tc.removed {
			t.Errorf("%s/%s silindi = %v", tc.dir, tc.file, !tc.removed)
		}
		if tc.removed && exists(filepath.Dir(file)) {
			t.Errorf("%s klasörü kaldı", tc.dir)
		}
	}
	list, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range list {
		if strings.HasPrefix(p.ID, ".") {
			t.Errorf("geçici klasör listelendi: %s", p.ID)
		}
	}
}
