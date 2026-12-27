package tts

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"echoink/internal/core"
)

var real = flag.Bool("real-cuda", false, "kurulu Chatterbox ile gerçek CUDA üretimi yap")

// Test ikilisi worker protokolünü taklit eden süreç olarak da çalışır. Bu
// testler gerçek motorun ses ürettiğini göstermez.
func TestMain(m *testing.M) {
	if mode := os.Getenv("ECHOINK_FAKE_WORKER"); mode != "" {
		fakeWorker(mode)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func fakeWorker(mode string) {
	say := func(v map[string]any) {
		b, _ := json.Marshal(v)
		fmt.Println(string(b))
	}
	fail := func(id any, kind, msg string) {
		say(map[string]any{"id": id, "ok": false, "error": map[string]any{"kind": kind, "message": msg}})
	}
	switch mode {
	case "exit":
		os.Exit(3)
	case "protocol":
		say(map[string]any{"event": "ready", "protocol": 2})
	case "start-hang": // hazır olduğunu hiç bildirmez
	default:
		say(map[string]any{"event": "ready", "protocol": 1})
	}
	device, waiting := "", any(nil)
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(nil, 1<<20)
	for in.Scan() {
		var m map[string]any
		if json.Unmarshal(in.Bytes(), &m) != nil {
			os.Exit(9)
		}
		id := m["id"]
		switch m["op"] {
		case "health":
			if mode == "health-hang" {
				continue
			}
			say(map[string]any{"id": id, "ok": true, "ready": true})
		case "load":
			switch {
			case mode == "load-hang":
				continue
			case mode == "no-cuda" && m["device"] == "cuda":
				fail(id, "not_ready", "CUDA kullanılamıyor")
				continue
			case device != "" && device != m["device"]:
				fail(id, "usage", "aygıt değiştirilemez")
				continue
			}
			device = m["device"].(string)
			say(map[string]any{"id": id, "ok": true, "device": device})
		case "synthesize":
			out := m["output"].(string)
			_ = os.WriteFile(out+".partial", []byte("yarım"), 0o600)
			say(map[string]any{"event": "progress", "id": id, "chunk": 1, "chunks": 1})
			switch text := m["text"].(string); {
			case strings.HasPrefix(text, "çök"):
				// Python izleri ve kütüphane çıktısı metni içerebilir.
				fmt.Fprintln(os.Stderr, "Traceback:", text)
				fmt.Println("Traceback:", text)
				os.Exit(5)
			case strings.HasPrefix(text, "bekle"):
				waiting = id
				continue
			}
			_ = os.Remove(out + ".partial")
			body := device + "|" + m["text"].(string) + "|" + m["voice_ref"].(string)
			if seed, ok := m["seed"]; ok {
				b, _ := json.Marshal(seed)
				body += "|" + string(b)
			}
			_ = os.WriteFile(out, []byte(body), 0o600)
			say(map[string]any{"id": id, "ok": true, "output": out, "chunks": 1, "elapsed_seconds": 0.5, "audio_seconds": 1.5, "sample_rate": 24000})
		case "cancel":
			if mode != "deaf" {
				fail(waiting, "canceled", "iptal edildi")
				say(map[string]any{"id": id, "ok": true, "found": true})
			}
		case "shutdown":
			if mode != "deaf" {
				return
			}
		}
	}
}

func setup(t *testing.T, mode string) (*Chatterbox, Request) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(t.TempDir(), "Işıl Öğün")
	c := NewChatterbox(home)
	c.Worker = filepath.Join(home, "workers", "worker.py")
	c.CancelGrace = 500 * time.Millisecond
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	write(t, c.Python, data)
	write(t, c.Worker, nil)
	write(t, filepath.Join(home, "workers", "model.json"), []byte(`{"engine_version":"1.2","revision":"abc","files":[{"name":"m.bin","size":5}]}`))
	write(t, filepath.Join(home, "models", "chatterbox", "abc", "m.bin"), []byte("model"))
	write(t, filepath.Join(filepath.Dir(filepath.Dir(c.Python)), "site-packages", "x"), nil)
	t.Setenv("ECHOINK_FAKE_WORKER", mode)
	t.Cleanup(func() { c.Close() })
	return c, Request{Text: "Işık açık", Language: "tr", Device: DeviceCUDA, Output: filepath.Join(home, "çıktı.wav")}
}

func write(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o700); err != nil {
		t.Fatal(err)
	}
}

func assertNoPartial(t *testing.T, r Request) {
	t.Helper()
	if _, err := os.Stat(r.Output + ".partial"); !os.IsNotExist(err) {
		t.Errorf("yarım dosya kaldı: %v", err)
	}
}

func TestSeed(t *testing.T) {
	c, r := setup(t, "ok")
	for _, seed := range []int64{0, 42} { // 0 da geçerli bir tohumdur
		r.Seed = &seed
		if _, err := c.Synthesize(context.Background(), r); err != nil {
			t.Fatal(err)
		}
		want := map[int64]string{0: "cuda|Işık açık||0", 42: "cuda|Işık açık||42"}[seed]
		if b, _ := os.ReadFile(r.Output); string(b) != want {
			t.Errorf("istek = %q, beklenen %q", b, want)
		}
	}
	for _, seed := range []int64{-1, 4294967296} {
		r.Seed = &seed
		if _, err := c.Synthesize(context.Background(), r); core.KindOf(err) != core.KindUsage {
			t.Errorf("tohum %d: %v", seed, err)
		}
	}
}

func TestSynthesizeKeepsWorkerAndSwitchesDevice(t *testing.T) {
	c, r := setup(t, "ok")
	if h := c.Health(context.Background()); !h.Ready || h.Version != "1.2" {
		t.Fatalf("health = %+v", h)
	}
	r.VoiceRef = `C:\örnek ses.wav`
	chunks := 0
	r.Progress = func(_, n int) { chunks = n }
	res, err := c.Synthesize(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	if res.AudioDuration != 1500*time.Millisecond || res.SampleRate != 24000 || chunks != 1 {
		t.Errorf("sonuç = %+v, ilerleme %d", res, chunks)
	}
	if b, _ := os.ReadFile(r.Output); string(b) != `cuda|Işık açık|C:\örnek ses.wav` {
		t.Errorf("worker'a giden istek = %q", b)
	}
	first := c.w
	if _, err := c.Synthesize(context.Background(), r); err != nil || c.w != first {
		t.Errorf("worker yeniden kullanılmadı: %v", err)
	}
	r.Device = DeviceCPU
	if _, err := c.Synthesize(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(r.Output); !strings.HasPrefix(string(b), "cpu|") || !first.exited() {
		t.Errorf("aygıt değişmedi veya eski süreç kaldı: %q", b)
	}
	last := c.w
	c.Close()
	if !last.exited() {
		t.Error("Close sonrası süreç kaldı")
	}
}

func TestGermanIsAccepted(t *testing.T) {
	c, r := setup(t, "ok")
	r.Language, r.Text = "de", "Schöne Grüße."
	if _, err := c.Synthesize(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	r.Language = "es"
	if _, err := c.Synthesize(context.Background(), r); core.KindOf(err) != core.KindUsage {
		t.Errorf("desteklenmeyen dil: %v", err)
	}
}

func TestCrashIsReportedAndWorkerRestarts(t *testing.T) {
	c, r := setup(t, "ok")
	good := r.Text
	r.Text = "çök gizli-metin"
	_, err := c.Synthesize(context.Background(), r)
	if core.KindOf(err) != core.KindEngine || !strings.Contains(err.Error(), "0x5") {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(err.Error(), "gizli") {
		t.Errorf("hata iletisine kullanıcının metni karıştı: %v", err)
	}
	assertNoPartial(t, r)
	r.Text = good
	if _, err := c.Synthesize(context.Background(), r); err != nil {
		t.Errorf("çökme sonrası üretim: %v", err)
	}
}

func TestCancelAndTimeout(t *testing.T) {
	for _, mode := range []string{"ok", "deaf"} {
		t.Run(mode, func(t *testing.T) {
			c, r := setup(t, mode)
			r.Text = "bekle"
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			r.Progress = func(int, int) { cancel() }
			if _, err := c.Synthesize(ctx, r); core.KindOf(err) != core.KindCanceled {
				t.Errorf("iptal: %v", err)
			}
			// İptale uyan worker modelle birlikte kalır, uymayan sonlandırılır.
			if c.w.exited() != (mode == "deaf") {
				t.Errorf("worker kapandı = %v", c.w.exited())
			}
			if mode == "deaf" {
				assertNoPartial(t, r)
			}
			r.Progress, r.Timeout = nil, 200*time.Millisecond
			if _, err := c.Synthesize(context.Background(), r); core.KindOf(err) != core.KindTimeout {
				t.Errorf("zaman aşımı: %v", err)
			}
		})
	}
}

func TestLoadFailures(t *testing.T) {
	t.Run("takılan yükleme", func(t *testing.T) {
		c, _ := setup(t, "load-hang")
		c.LoadTimeout = 300 * time.Millisecond
		if err := c.Load(context.Background(), DeviceCUDA); core.KindOf(err) != core.KindTimeout || !c.w.exited() {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("CUDA yoksa CPU'ya geçilmez", func(t *testing.T) {
		c, r := setup(t, "no-cuda")
		if _, err := c.Synthesize(context.Background(), r); core.KindOf(err) != core.KindNotReady {
			t.Errorf("err = %v", err)
		}
		if _, err := os.Stat(r.Output); !os.IsNotExist(err) {
			t.Error("ses üretildi")
		}
	})
	for mode, want := range map[string]core.Kind{"exit": core.KindEngine, "protocol": core.KindNotReady} {
		c, _ := setup(t, mode)
		if err := c.Load(context.Background(), DeviceCUDA); core.KindOf(err) != want {
			t.Errorf("%s: %v", mode, err)
		}
	}
	c, _ := setup(t, "ok")
	write(t, filepath.Join(c.Models, "abc", "m.bin"), []byte("mod"))
	if h := c.Health(context.Background()); h.Ready || !strings.Contains(h.Detail, "m.bin") {
		t.Errorf("yarım model: %+v", h)
	}
}

func TestCanceledHealthKeepsLoadedWorker(t *testing.T) {
	c, r := setup(t, "health-hang")
	if err := c.Load(context.Background(), DeviceCUDA); err != nil {
		t.Fatal(err)
	}
	w := c.w
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if h := c.Health(ctx); h.Ready {
		t.Errorf("yanıt yokken hazır: %+v", h)
	}
	if w.exited() {
		t.Fatal("iptal edilen sağlık sorgusu yüklü modeli kapattı")
	}
	if _, err := c.Synthesize(context.Background(), r); err != nil || c.w != w {
		t.Errorf("aynı worker kullanılamadı: %v", err)
	}
}

func TestCloseDuringStartAndLoadIsCancel(t *testing.T) {
	for _, mode := range []string{"start-hang", "load-hang"} {
		t.Run(mode, func(t *testing.T) {
			c, _ := setup(t, mode)
			done := make(chan error, 1)
			go func() { done <- c.Load(context.Background(), DeviceCUDA) }()
			current := func() (*worker, *operation) {
				c.mu.Lock()
				defer c.mu.Unlock()
				return c.w, c.op
			}
			var w *worker
			for end := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
				var op *operation
				if w, op = current(); op != nil && (mode == "start-hang" || w != nil) {
					break
				}
				if time.Now().After(end) {
					t.Fatal("yükleme başlamadı")
				}
			}
			time.Sleep(200 * time.Millisecond) // süreç açılmış ve bekliyor olsun
			start := time.Now()
			if err := c.Close(); err != nil {
				t.Errorf("Close: %v", err)
			}
			select {
			case err := <-done:
				if core.KindOf(err) != core.KindCanceled {
					t.Errorf("Load = %v", err)
				}
			case <-time.After(20 * time.Second):
				t.Fatal("Close yüklemeyi kesmedi")
			}
			if d := time.Since(start); d > 15*time.Second {
				t.Errorf("Close %v sürdü", d)
			}
			if now, _ := current(); now != nil && !now.exited() || w != nil && !w.exited() {
				t.Error("Close sonrası süreç kaldı")
			}
		})
	}
}

// TestRealCUDA kurulu motorla üretir, üretimi yarıda keser, aynı süreçle yeniden
// üretir ve kapanışta sürecin bittiğini denetler.
func TestRealCUDA(t *testing.T) {
	if !*real {
		t.Skip("-real-cuda verilmedi")
	}
	home, err := core.Home()
	if err != nil {
		t.Fatal(err)
	}
	c := NewChatterbox(home)
	if c.Worker, err = filepath.Abs(`..\..\workers\chatterbox\worker.py`); err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	r := Request{Text: "Merhaba, ışık açık.", Language: "tr", Device: DeviceCUDA, Output: filepath.Join(t.TempDir(), "gerçek ses.wav")}
	start := time.Now()
	if err := c.Load(context.Background(), DeviceCUDA); err != nil {
		t.Fatal(err)
	}
	t.Logf("yükleme %v", time.Since(start))
	w := c.w

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	long := r
	long.Text = strings.Repeat("Bu uzun metin üretilirken iptal edilecek. ", 20)
	var asked time.Time
	long.Progress = func(int, int) {
		time.AfterFunc(2*time.Second, func() { asked = time.Now(); cancel() })
	}
	if _, err := c.Synthesize(ctx, long); core.KindOf(err) != core.KindCanceled {
		t.Fatalf("iptal: %v", err)
	}
	t.Logf("iptal %v sürdü, worker kapandı = %v", time.Since(asked), w.exited())
	assertNoPartial(t, long)
	if _, err := os.Stat(long.Output); !os.IsNotExist(err) {
		t.Error("iptal edilen üretim dosya bıraktı")
	}
	res, err := c.Synthesize(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("sonuç %+v", *res)
	last := c.w
	c.Close()
	if !w.exited() || !last.exited() {
		t.Error("süreç kaldı")
	}
}
