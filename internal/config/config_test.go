package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"echoink/internal/core"
)

func store(t *testing.T, settings string) Store {
	t.Helper()
	s := Store{Dir: filepath.Join(t.TempDir(), "Ayar ğ")}
	if settings != "" {
		if err := os.MkdirAll(s.Dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(s.file(), []byte(settings), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func TestLoadPartialAndBOM(t *testing.T) {
	for name, tc := range map[string]struct {
		data string
		want Settings
	}{
		"dosya yok": {"", Settings{Language: "tr", STTModel: "base", TTSDevice: "cuda"}},
		"kısmi":     {`{"language":"fr"}`, Settings{Language: "fr", STTModel: "base", TTSDevice: "cuda"}},
		"BOM":       {"\xef\xbb\xbf" + `{"tts_device":"cpu","voice":"Işıl"}`, Settings{Language: "tr", STTModel: "base", TTSDevice: "cpu", Voice: "Işıl"}},
		"yeni alanlar": {`{"microphone":"{0.0.1}.ğ","stt_threads":6}`,
			Settings{Language: "tr", STTModel: "base", TTSDevice: "cuda", Microphone: "{0.0.1}.ğ", STTThreads: 6}},
	} {
		if got, err := store(t, tc.data).Load(); err != nil || got != tc.want {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}

func TestBrokenFileIsKeptUntilReset(t *testing.T) {
	for _, data := range []string{"{bozuk", `{"language":"es"}`, `{"stt_model":""}`, `{"voice":5}`, `{"stt_threads":-1}`} {
		s := store(t, data)
		if _, err := s.Load(); core.KindOf(err) != core.KindInput || !strings.Contains(err.Error(), "settings reset") {
			t.Errorf("%s: Load %v", data, err)
		}
		if _, err := s.Update(func(v *Settings) error { *v = Default(); return nil }); core.KindOf(err) != core.KindInput {
			t.Errorf("%s: Update %v", data, err)
		}
		if b, _ := os.ReadFile(s.file()); string(b) != data {
			t.Errorf("bozuk dosya ezildi: %q", b)
		}
		v, backup, err := s.Reset()
		if err != nil || v != Default() {
			t.Fatalf("Reset: %+v, %v", v, err)
		}
		if b, _ := os.ReadFile(backup); string(b) != data {
			t.Errorf("yedek = %q", b)
		}
		if got, err := s.Load(); err != nil || got != Default() {
			t.Errorf("sıfırlama sonrası: %+v, %v", got, err)
		}
	}
	if _, backup, err := store(t, "").Reset(); err != nil || backup != "" {
		t.Errorf("dosya yokken Reset: %q, %v", backup, err)
	}
}

func TestFailedUpdateWritesNothing(t *testing.T) {
	s := store(t, "")
	want := errors.New("olmaz")
	if _, err := s.Update(func(*Settings) error { return want }); !errors.Is(err, want) {
		t.Errorf("err = %v", err)
	}
	if _, err := s.Update(func(v *Settings) error { v.Language = "es"; return nil }); core.KindOf(err) != core.KindUsage {
		t.Errorf("geçersiz ayar: %v", err)
	}
	if _, err := os.Stat(s.Dir); !os.IsNotExist(err) {
		t.Error("başarısız değişiklik klasör oluşturdu")
	}
}

// Her goroutine kendi Store değerini kullanır; araya yalnız dosya kilidi girer,
// tıpkı ayrı süreçlerde olduğu gibi.
func TestConcurrentUpdatesAreNotLost(t *testing.T) {
	s := store(t, "")
	const n = 20
	var wg sync.WaitGroup
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := (Store{Dir: s.Dir}).Update(func(v *Settings) error { v.Voice += "x"; return nil }); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if v, err := s.Load(); err != nil || v.Voice != strings.Repeat("x", n) {
		t.Errorf("kayıp değişiklik: %q, %v", v.Voice, err)
	}
	if e, _ := os.ReadDir(s.Dir); len(e) != 1 {
		t.Errorf("artık dosya: %v", e)
	}
}

func TestLongWordList(t *testing.T) {
	s := store(t, "")
	var words []string
	for i := range 2000 {
		words = append(words, fmt.Sprintf("kelime%dğ", i))
	}
	if err := s.SaveWords(words); err != nil {
		t.Fatal(err)
	}
	got, err := s.Words()
	if err != nil || len(got) != len(words) || got[1999] != words[1999] {
		t.Errorf("%d kelime, %v", len(got), err)
	}
}
