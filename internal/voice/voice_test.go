package voice

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"echoink/internal/audio"
	"echoink/internal/core"
)

const ownEnv = "ECHOINK_TEST_VOICE_OWNER" // değeri: profil klasörü

// Test ikilisi, eklemesi süren başka bir Echoink süreci olarak da çalışır;
// geçici klasörün yolunu yazıp bekler.
func TestMain(m *testing.M) {
	if home := os.Getenv(ownEnv); home != "" {
		dir, _, err := (Store{Dir: home}).tempDir(core.NewID())
		if err != nil {
			os.Exit(1)
		}
		_ = os.WriteFile(filepath.Join(dir, sampleFile), []byte("ses"), 0o600)
		_ = os.WriteFile(filepath.Join(dir, profileFile), []byte("{}"), 0o600)
		fmt.Println(dir)
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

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

func TestGermanProfile(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "sesler")}
	r := request(t, "Jürgen", 6)
	r.Language = "de"
	if _, err := s.Add(r); err != nil {
		t.Fatal(err)
	}
	if p, err := s.Get("Jürgen"); err != nil || p.Language != "de" {
		t.Errorf("profil = %+v, %v", p, err)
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

// Kilidi gerçekten başka bir süreç tutar; süreç öldürülünce ekleme sahipsiz kalır.
func TestCleanTempRespectsOtherProcess(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "sesler [ğ]")}
	done, err := s.Add(request(t, "Tamam", 6))
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(filepath.Join(s.Dir, done.ID), old, old); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), ownEnv+"="+s.Dir)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	kill := sync.OnceFunc(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	defer kill()
	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	dir := strings.TrimSpace(line)
	for _, path := range []string{filepath.Join(dir, sampleFile), filepath.Join(dir, profileFile), dir} {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	s.CleanTemp()
	if !exists(filepath.Join(dir, sampleFile)) || !exists(filepath.Join(dir, profileFile)) {
		t.Fatal("başka sürecin süren eklemesi silindi")
	}
	kill()
	now := time.Now()
	if err := os.Chtimes(dir, now, now); err != nil {
		t.Fatal(err)
	}
	s.CleanTemp()
	left, err := os.ReadDir(s.Dir)
	if err != nil || len(left) != 1 || left[0].Name() != done.ID {
		t.Errorf("kalan = %v, %v", left, err)
	}
	if _, err := s.Sample(done); err != nil {
		t.Errorf("tamamlanmış profil bozuldu: %v", err)
	}
}

// Gerçek eklemeler sürerken durmadan temizlik yapılır; hiçbiri zarar görmemeli.
func TestCleanTempDuringAdds(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "sesler")}
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			select {
			case <-stop:
				return
			default:
				s.CleanTemp()
			}
		}
	}()
	r := request(t, "", 6)
	for i := range 20 {
		r.Name = fmt.Sprintf("Ses %d", i)
		p, err := s.Add(r)
		if err == nil {
			_, err = s.Sample(p)
		}
		if err != nil {
			t.Errorf("%s: %v", r.Name, err)
		}
	}
	close(stop)
	<-stopped
	if left, _ := os.ReadDir(s.Dir); len(left) != 20 {
		t.Errorf("klasörde %d kayıt var: %v", len(left), left)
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
		{".tmp-kilit-1", sampleFile, false, false, true}, // yeni ama kilitsiz
		{".tmp-kilit-2", "notlar.txt", true, true, false},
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
