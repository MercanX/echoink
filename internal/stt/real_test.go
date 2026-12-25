package stt

import (
	"context"
	"flag"
	"math/rand"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"echoink/internal/audio"
	"echoink/internal/core"
)

// Gerçek motor testi yalnız istenince çalışır:
//
//	go test -count=1 -v -run TestRealEngine ./internal/stt -args -real-wav <konuşma.wav>
//
// Kurulu motoru ve modelleri yalnız okur; bozma denemeleri kopyada yapılır.
var (
	realWAV  = flag.String("real-wav", "", "gerçek motor testi için İngilizce konuşma içeren WAV")
	realHome = os.Getenv("LOCALAPPDATA")
)

func TestRealEngine(t *testing.T) {
	if *realWAV == "" {
		t.Skip("-real-wav verilmedi")
	}
	speech, err := audio.ReadWAV(*realWAV)
	if err != nil {
		t.Fatal(err)
	}
	installed, err := NewWhisper(filepath.Join(realHome, "Echoink"))
	if err != nil {
		t.Fatal(err)
	}
	installed.TempDir = filepath.Join(t.TempDir(), "geçici")
	tiny, err := os.ReadFile(filepath.Join(installed.ModelDir, "ggml-tiny.bin"))
	if err != nil {
		t.Fatal(err)
	}
	// copyWith, tiny yerine verilen içeriği kullanan ve onu özetçe geçerli sayan kopyadır.
	copyWith := func(t *testing.T, data []byte) *Whisper {
		home := filepath.Join(t.TempDir(), "Işıl Öğün")
		w := *installed
		w.ModelDir, w.TempDir = filepath.Join(home, "models"), filepath.Join(home, "temp")
		w.Manifest.Models.Files = []Model{{"tiny", File{"ggml-tiny.bin", sum(data)}}}
		write(t, filepath.Join(w.ModelDir, "ggml-tiny.bin"), data)
		return &w
	}
	req := Request{Audio: speech, Model: "tiny", Language: "en", Threads: 4, Runs: 1, Timeout: 2 * time.Minute}
	check := func(t *testing.T, w *Whisper) {
		t.Helper()
		assertTempEmpty(t, w)
		if n := childProcesses(t); n != 0 {
			t.Errorf("%d alt süreç kaldı", n)
		}
	}

	t.Run("Türkçe ve boşluklu yol", func(t *testing.T) {
		w := copyWith(t, tiny)
		res, err := w.Transcribe(context.Background(), req)
		if err != nil || res.Transcript.Text == "" {
			t.Fatalf("sonuç %+v, err %v", res, err)
		}
		check(t, w)
	})
	t.Run("yarım model", func(t *testing.T) {
		w := copyWith(t, tiny[:len(tiny)/2])
		_, err := w.Transcribe(context.Background(), req)
		t.Logf("err = %v", err)
		if core.KindOf(err) != core.KindEngine {
			t.Errorf("tür = %s", core.KindOf(err))
		}
		check(t, w)
	})
	t.Run("özeti tutmayan model", func(t *testing.T) {
		w := copyWith(t, tiny)
		write(t, filepath.Join(w.ModelDir, "ggml-tiny.bin"), append(tiny[:len(tiny):len(tiny)], 'x'))
		if _, err := w.Transcribe(context.Background(), req); core.KindOf(err) != core.KindNotReady {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("sessiz ve boş kayıt", func(t *testing.T) {
		for _, n := range []int{0, 2 * audio.SampleRate} {
			r := req
			r.Audio.Samples = make([]float32, n)
			if _, err := installed.Transcribe(context.Background(), r); core.KindOf(err) != core.KindInput {
				t.Errorf("%d örnek: err = %v", n, err)
			}
		}
	})
	t.Run("konuşmasız hafif gürültü", func(t *testing.T) {
		// Eşiği geçen gürültüde modelin ne yazacağı garanti değildir; yalnız kaydedilir.
		rnd := rand.New(rand.NewSource(1))
		r := req
		r.Audio.Samples = make([]float32, 5*audio.SampleRate)
		for i := range r.Audio.Samples {
			r.Audio.Samples[i] = float32(rnd.NormFloat64() * 0.005)
		}
		res, err := installed.Transcribe(context.Background(), r)
		if err != nil && core.KindOf(err) != core.KindInput {
			t.Fatal(err)
		}
		if res != nil {
			t.Logf("motor konuşma olmadan metin üretti: %q", res.Transcript.Text)
		} else {
			t.Logf("err = %v", err)
		}
		check(t, installed)
	})
	t.Run("zaman aşımı ve iptal", func(t *testing.T) {
		r := req
		r.Model, r.Runs, r.Timeout = "small", 20, 1500*time.Millisecond
		if _, err := installed.Transcribe(context.Background(), r); core.KindOf(err) != core.KindTimeout {
			t.Errorf("zaman aşımı: err = %v", err)
		}
		check(t, installed)

		r.Timeout = 2 * time.Minute
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		seen := make(chan int, 1)
		go func() { // motor gerçekten çalışmaya başlayınca iptal et
			n := 0
			for end := time.Now().Add(30 * time.Second); n == 0 && time.Now().Before(end); {
				time.Sleep(20 * time.Millisecond)
				n = childProcesses(t)
			}
			time.Sleep(time.Second)
			seen <- n
			cancel()
		}()
		if _, err := installed.Transcribe(ctx, r); core.KindOf(err) != core.KindCanceled {
			t.Errorf("iptal: err = %v", err)
		}
		if n := <-seen; n != 1 {
			t.Errorf("iptalden önce %d motor süreci görüldü, beklenen 1", n)
		}
		check(t, installed)
	})
}

// childProcesses bu test sürecinin çalışan alt süreçlerini sayar.
func childProcesses(t *testing.T) int {
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		t.Errorf("süreç listesi alınamadı: %v", err)
		return -1
	}
	defer syscall.CloseHandle(snap)
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	n := 0
	for err = syscall.Process32First(snap, &e); err == nil; err = syscall.Process32Next(snap, &e) {
		if e.ParentProcessID == uint32(os.Getpid()) && syscall.UTF16ToString(e.ExeFile[:]) == "whisper-cli.exe" {
			n++
		}
	}
	return n
}
