package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// Test ikilisi yardımcı süreç olarak da çalışır; gerçek motor yerine geçmez.
func TestMain(m *testing.M) {
	mode, isHelper := "", false
	if len(os.Args) > 1 {
		mode, isHelper = strings.CutPrefix(os.Args[1], "helper:")
	}
	if !isHelper {
		os.Exit(m.Run())
	}
	switch mode {
	case "echo":
		fmt.Fprint(os.Stdout, strings.Join(os.Args[2:], "|"))
		fmt.Fprint(os.Stderr, "tani")
	case "exit3":
		os.Exit(3)
	case "flood":
		line := strings.Repeat("x", 1023) + "\n"
		for i := 0; i < 8*1024; i++ {
			os.Stdout.WriteString(line)
			os.Stderr.WriteString(line)
		}
		os.Stdout.WriteString("SON")
	case "tree": // torun süreç açar, PID'sini yazar ve bekler
		child := exec.Command(os.Args[0], "helper:sleep")
		child.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
		if err := child.Start(); err != nil {
			os.Exit(9)
		}
		os.WriteFile(os.Args[2], []byte(strconv.Itoa(child.Process.Pid)), 0o600)
		time.Sleep(time.Minute)
	case "sleep":
		time.Sleep(time.Minute)
	}
	os.Exit(0)
}

func helper(t *testing.T, mode string, args ...string) Command {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return Command{Path: exe, Args: append([]string{"helper:" + mode}, args...)}
}

func TestRunPassesArgumentsUnchanged(t *testing.T) {
	args := []string{`boşluklu yol\ığüşöç İ.wav`, `a"b`, `& echo x`, `%PATH%`}
	res, err := Run(context.Background(), helper(t, "echo", args...))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(res.Stdout); got != strings.Join(args, "|") {
		t.Errorf("stdout = %q", got)
	}
	if string(res.Stderr) != "tani" {
		t.Errorf("stderr = %q", res.Stderr)
	}
	if res.PeakRAM == 0 {
		t.Error("tepe bellek ölçülemedi")
	}
}

func TestRunFromPathWithSpacesAndTurkishLetters(t *testing.T) {
	c := helper(t, "echo", "tamam")
	data, err := os.ReadFile(c.Path)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "Çalışma Klasörü ığ")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	c.Path, c.Dir = filepath.Join(dir, "yardımcı araç.exe"), dir
	if err := os.WriteFile(c.Path, data, 0o700); err != nil {
		t.Fatal(err)
	}
	res, err := Run(context.Background(), c)
	if err != nil || string(res.Stdout) != "tamam" {
		t.Fatalf("res=%v err=%v", res, err)
	}
}

func TestRunErrorKinds(t *testing.T) {
	_, err := Run(context.Background(), Command{Path: filepath.Join(t.TempDir(), "yok.exe")})
	if KindOf(err) != KindNotReady {
		t.Errorf("olmayan program: %v (%s)", err, KindOf(err))
	}
	res, err := Run(context.Background(), helper(t, "exit3"))
	if KindOf(err) != KindEngine || res.ExitCode != 3 {
		t.Errorf("çıkış kodu: res=%v err=%v", res, err)
	}
}

func TestRunKeepsOnlyTailOfLargeOutput(t *testing.T) {
	t.Parallel()
	c := helper(t, "flood")
	c.MaxOutput, c.Timeout = 4096, 30*time.Second
	res, err := Run(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Stdout) != 4096 || !strings.HasSuffix(string(res.Stdout), "SON") {
		t.Errorf("stdout uzunluğu %d", len(res.Stdout))
	}
	if len(res.Stderr) > 4096 {
		t.Errorf("stderr uzunluğu %d", len(res.Stderr))
	}
}

// waitPID torun sürecin PID dosyasını bekler.
func waitPID(t *testing.T, file string) uint32 {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if b, err := os.ReadFile(file); err == nil && len(b) > 0 {
			pid, err := strconv.Atoi(string(b))
			if err != nil {
				t.Fatal(err)
			}
			return uint32(pid)
		}
	}
	t.Fatal("torun süreç açılmadı")
	return 0
}

func assertExits(t *testing.T, h syscall.Handle) {
	t.Helper()
	if ev, _ := syscall.WaitForSingleObject(h, 5000); ev != syscall.WAIT_OBJECT_0 {
		t.Error("torun süreç hâlâ çalışıyor")
	}
}

func TestRunCancelAndTimeoutKillProcessTree(t *testing.T) {
	t.Parallel()
	const synchronize = 0x00100000
	for _, tc := range []struct {
		name    string
		timeout time.Duration
		want    Kind
	}{{"iptal", 0, KindCanceled}, {"zaman aşımı", 3 * time.Second, KindTimeout}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			pidFile := filepath.Join(t.TempDir(), "pid")
			c := helper(t, "tree", pidFile)
			c.Timeout = tc.timeout
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan error, 1)
			start := time.Now()
			go func() { _, err := Run(ctx, c); done <- err }()
			h, err := syscall.OpenProcess(synchronize, false, waitPID(t, pidFile))
			if err != nil {
				t.Fatal(err)
			}
			defer syscall.CloseHandle(h)
			if tc.timeout == 0 {
				cancel()
			}
			if err := <-done; KindOf(err) != tc.want {
				t.Errorf("hata = %v (%s), beklenen %s", err, KindOf(err), tc.want)
			}
			if d := time.Since(start); d > 20*time.Second {
				t.Errorf("sonlandırma %v sürdü", d)
			}
			assertExits(t, h)
		})
	}
}

func TestQueueRunsOneAtATimeInOrder(t *testing.T) {
	var q Queue
	defer q.Close()
	var active, maxActive atomic.Int32
	var order []int // işler teker teker çalıştığı için kilitsiz
	var jobs []*Job
	for i := 0; i < 20; i++ {
		j, err := q.Submit(context.Background(), "is", 0, func(context.Context) error {
			if n := active.Add(1); n > maxActive.Load() {
				maxActive.Store(n)
			}
			order = append(order, i)
			time.Sleep(time.Millisecond)
			active.Add(-1)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		jobs = append(jobs, j)
	}
	for _, j := range jobs {
		if err := j.Wait(); err != nil {
			t.Fatal(err)
		}
	}
	if maxActive.Load() != 1 {
		t.Errorf("aynı anda %d iş çalıştı", maxActive.Load())
	}
	for i, v := range order {
		if i != v {
			t.Fatalf("sıra bozuk: %v", order)
		}
	}
}

func TestQueueJobStates(t *testing.T) {
	var q Queue
	block := func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }

	running, _ := q.Submit(context.Background(), "a", 0, block)
	queued, _ := q.Submit(context.Background(), "b", 0, func(context.Context) error {
		t.Error("kuyrukta iptal edilen iş çalıştı")
		return nil
	})
	queued.Cancel()
	if err := queued.Wait(); KindOf(err) != KindCanceled || queued.Info().Status != StatusCanceled {
		t.Errorf("kuyrukta iptal: %v %s", err, queued.Info().Status)
	}
	if !queued.Info().Started.IsZero() || queued.Info().Duration() != 0 {
		t.Error("çalışmamış işin süresi olmamalı")
	}
	running.Cancel()
	running.Wait()
	if running.Info().Status != StatusCanceled {
		t.Errorf("durum = %s", running.Info().Status)
	}

	slow, _ := q.Submit(context.Background(), "c", 20*time.Millisecond, block)
	slow.Wait()
	if slow.Info().Status != StatusTimeout {
		t.Errorf("durum = %s", slow.Info().Status)
	}
	bad, _ := q.Submit(context.Background(), "d", 0, func(context.Context) error { return errors.New("x") })
	bad.Wait()
	if bad.Info().Status != StatusFailed {
		t.Errorf("durum = %s", bad.Info().Status)
	}

	last, _ := q.Submit(context.Background(), "e", 0, block)
	q.Close()
	if last.Info().Status != StatusCanceled {
		t.Errorf("Close sonrası durum = %s", last.Info().Status)
	}
	if _, err := q.Submit(context.Background(), "f", 0, block); err == nil {
		t.Error("kapalı kuyruk iş kabul etti")
	}
}
