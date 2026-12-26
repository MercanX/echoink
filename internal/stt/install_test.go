package stt

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"echoink/internal/core"
)

// installer 127.0.0.1'deki test sunucusundan "base" modelini indirecek motoru
// kurar. İnternete çıkılmaz.
func installer(t *testing.T, body []byte, handler http.HandlerFunc) *Whisper {
	t.Helper()
	srv := httptest.NewUnstartedServer(handler)
	srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	srv.StartTLS()
	t.Cleanup(srv.Close)
	w := &Whisper{ModelDir: filepath.Join(t.TempDir(), "Modeller ğ"), Client: srv.Client()}
	w.Manifest.Models.Source = srv.URL + "/sabit/"
	w.Manifest.Models.Files = []Model{{"base", File{"ggml-base.bin", sum(body)}}}
	return w
}

func bigModel() []byte { return append(modelBytes(51865), bytes.Repeat([]byte("model"), 200_000)...) }

func serve(body []byte) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sabit/ggml-base.bin" {
			http.NotFound(rw, r)
			return
		}
		rw.Header().Set("Content-Length", strconv.Itoa(len(body)))
		rw.Write(body)
	}
}

// onlyFiles klasörde tam olarak bu dosyaların olduğunu denetler.
func onlyFiles(t *testing.T, w *Whisper, want ...string) {
	t.Helper()
	entries, _ := os.ReadDir(w.ModelDir)
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	if len(got) != len(want) || (len(want) == 1 && got[0] != want[0]) {
		t.Errorf("klasörde %q var, beklenen %q", got, want)
	}
}

func TestInstall(t *testing.T) {
	body := bigModel()
	requests := 0
	w := installer(t, body, func(rw http.ResponseWriter, r *http.Request) {
		requests++
		if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.URL.RawQuery != "" || r.Method != "GET" {
			t.Errorf("istekte fazladan bilgi: %v %v", r.URL, r.Header)
		}
		serve(body)(rw, r)
	})
	write(t, filepath.Join(w.ModelDir, "ggml-base.bin"), []byte("bozuk eski dosya"))
	write(t, filepath.Join(w.ModelDir, "install-1.part"), []byte("çökmeden kalan"))
	var first, last, total int64 = -1, 0, 0
	err := w.Install(context.Background(), "base", func(d, n int64) {
		if first < 0 {
			first = d
		}
		if d < last {
			t.Errorf("ilerleme geri gitti: %d -> %d", last, d)
		}
		last, total = d, n
	})
	if err != nil {
		t.Fatal(err)
	}
	if first != 0 || last != int64(len(body)) || total != int64(len(body)) {
		t.Errorf("ilerleme %d..%d / %d", first, last, total)
	}
	if got, _ := os.ReadFile(filepath.Join(w.ModelDir, "ggml-base.bin")); !bytes.Equal(got, body) {
		t.Error("kurulan dosya farklı")
	}
	onlyFiles(t, w, "ggml-base.bin")
	if err := w.Load(context.Background(), "base"); err != nil {
		t.Errorf("kurulan model yüklenmedi: %v", err)
	}
	if err := w.Install(context.Background(), "base", nil); err != nil || requests != 1 {
		t.Errorf("kurulu model yeniden indirildi: %d istek, %v", requests, err)
	}
}

func TestInstallFailuresLeaveNothing(t *testing.T) {
	body := bigModel()
	cut := func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("Content-Length", strconv.Itoa(len(body)))
		rw.Write(body[:len(body)/2])
		rw.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	}
	for name, c := range map[string]struct {
		handler http.HandlerFunc
		prepare func(*Whisper)
		code    string
	}{
		"yanlış özet":  {serve(append(bytes.Clone(body), 'x')), nil, "checksum_mismatch"},
		"kesinti":      {cut, nil, "download_failed"},
		"sunucu hatası": {func(rw http.ResponseWriter, r *http.Request) { rw.WriteHeader(503) }, nil, "download_failed"},
		"http'ye yönlendirme": {func(rw http.ResponseWriter, r *http.Request) {
			http.Redirect(rw, r, "http://127.0.0.1:1/x", http.StatusFound)
		}, nil, "download_failed"},
		"veri gelmiyor": {func(rw http.ResponseWriter, r *http.Request) {
			rw.Write(body[:10])
			rw.(http.Flusher).Flush()
			<-r.Context().Done()
		}, func(w *Whisper) { w.stall = 200 * time.Millisecond }, "download_failed"},
		"disk dolu": {serve(body), func(w *Whisper) {
			w.freeDisk = func(string) (uint64, error) { return uint64(len(body)) - 1, nil }
		}, "disk_full"},
		"http adres": {serve(body), func(w *Whisper) { w.Manifest.Models.Source = "http://127.0.0.1:1/" }, "download_failed"},
	} {
		t.Run(name, func(t *testing.T) {
			w := installer(t, body, c.handler)
			if c.prepare != nil {
				c.prepare(w)
			}
			err := w.Install(context.Background(), "base", nil)
			if core.KindOf(err) != core.KindNotReady || core.CodeOf(err) != c.code {
				t.Errorf("hata %v (kod %q)", err, core.CodeOf(err))
			}
			onlyFiles(t, w)

			// Var olan dosyaya başarısız denemede dokunulmaz.
			old := filepath.Join(w.ModelDir, "ggml-base.bin")
			write(t, old, []byte("eski"))
			if err := w.Install(context.Background(), "base", nil); err == nil {
				t.Error("ikinci deneme hata vermeliydi")
			}
			if got, _ := os.ReadFile(old); string(got) != "eski" {
				t.Errorf("eski dosya değişti: %d bayt", len(got))
			}
			onlyFiles(t, w, "ggml-base.bin")
		})
	}
}

func TestInstallCancelThenRetry(t *testing.T) {
	body := bigModel()
	block := true
	w := installer(t, body, func(rw http.ResponseWriter, r *http.Request) {
		if !block {
			serve(body)(rw, r)
			return
		}
		rw.Write(body[:1000])
		rw.(http.Flusher).Flush()
		<-r.Context().Done()
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	err := w.Install(ctx, "base", func(done, total int64) {
		if total != 0 {
			t.Errorf("sunucu boyut bildirmedi ama toplam %d", total)
		}
		time.AfterFunc(50*time.Millisecond, cancel)
	})
	if core.KindOf(err) != core.KindCanceled || !errors.Is(err, context.Canceled) {
		t.Fatalf("iptal: %v", err)
	}
	onlyFiles(t, w)
	block = false
	if err := w.Install(context.Background(), "base", nil); err != nil {
		t.Fatalf("yeniden deneme: %v", err)
	}
	onlyFiles(t, w, "ggml-base.bin")
}

func TestInstallUnknownAndBusy(t *testing.T) {
	w := installer(t, nil, func(http.ResponseWriter, *http.Request) { t.Error("ağa çıkıldı") })
	if err := w.Install(context.Background(), "../kaçak", nil); core.CodeOf(err) != "model_unknown" || core.KindOf(err) != core.KindUsage {
		t.Errorf("listede olmayan model: %v", err)
	}
	if err := os.MkdirAll(w.ModelDir, 0o700); err != nil {
		t.Fatal(err)
	}
	unlock, err := core.LockFile(filepath.Join(w.ModelDir, "install.lock"), 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	if err := w.Install(context.Background(), "base", nil); core.CodeOf(err) != "install_busy" {
		t.Errorf("süren kurulum: %v", err)
	}
}
