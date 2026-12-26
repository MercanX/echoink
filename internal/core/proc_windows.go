package core

import (
	"bufio"
	"errors"
	"io"
	"io/fs"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
)

// maxLine uzun ömürlü sürecin tek çıktı satırının sınırıdır.
const maxLine = 1 << 20

// Proc satır satır konuşulan uzun ömürlü alt süreçtir. Süreç ağacı Job Object
// içindedir; Echoink kapanırsa Windows ağacı da kapatır.
type Proc struct {
	stdin  io.WriteCloser
	cmd    *exec.Cmd
	stderr *tailBuffer
	done   chan struct{}
	exit   int

	mu  sync.Mutex
	job syscall.Handle // süreç bitince 0
}

// Start süreci başlatır. onLine her stdout satırı için sırayla, tek goroutine'den
// çağrılır; verilen dilim çağrı dışında saklanamaz. c.Timeout kullanılmaz.
func Start(c Command, onLine func([]byte)) (*Proc, error) {
	if !filepath.IsAbs(c.Path) {
		return nil, Errorf(KindInternal, "program tam yolla verilmeli: %s", c.Path)
	}
	limit := c.MaxOutput
	if limit <= 0 {
		limit = 1 << 20
	}
	p := &Proc{stderr: &tailBuffer{max: limit}, done: make(chan struct{})}
	p.cmd = exec.Command(c.Path, c.Args...)
	p.cmd.Dir, p.cmd.Stderr, p.cmd.WaitDelay = c.Dir, p.stderr, waitDelay
	p.cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	stdout, err := p.cmd.StdoutPipe()
	if err == nil {
		p.stdin, err = p.cmd.StdinPipe()
	}
	if err != nil {
		return nil, Errorf(KindInternal, "süreç borusu açılamadı: %w", err)
	}
	if p.job, err = newKillJob(); err != nil {
		return nil, Errorf(KindInternal, "süreç grubu oluşturulamadı: %w", err)
	}
	if err := p.cmd.Start(); err != nil {
		_ = syscall.CloseHandle(p.job)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, Errorf(KindNotReady, "program bulunamadı: %w", err)
		}
		return nil, Errorf(KindEngine, "program başlatılamadı: %w", err)
	}
	// Run'daki gibi, işe atanana kadar kısa bir boşluk vardır.
	if h, err := syscall.OpenProcess(processSetQuota|processTerminate, false, uint32(p.cmd.Process.Pid)); err == nil {
		_, _, _ = procAssignProcessToJobObject.Call(uintptr(p.job), uintptr(h))
		_ = syscall.CloseHandle(h)
	}
	go p.pump(stdout, onLine)
	return p, nil
}

func (p *Proc) pump(stdout io.Reader, onLine func([]byte)) {
	lines := bufio.NewScanner(stdout)
	lines.Buffer(make([]byte, 0, 64<<10), maxLine)
	for lines.Scan() {
		onLine(lines.Bytes())
	}
	if lines.Err() != nil {
		p.Kill() // okunamayan çıktıyla süreç takılı kalmasın
	}
	_ = p.cmd.Wait() // stdout bitmeden çağrılamaz
	p.mu.Lock()
	_ = syscall.CloseHandle(p.job)
	p.job = 0
	p.exit = p.cmd.ProcessState.ExitCode()
	p.mu.Unlock()
	close(p.done)
}

// Write sürecin stdin'ine yazar; süreç okumuyorsa bekler, süreç bitince hata verir.
func (p *Proc) Write(b []byte) (int, error) { return p.stdin.Write(b) }

// Done süreç bitip bütün satırları işlendikten sonra kapanır.
func (p *Proc) Done() <-chan struct{} { return p.done }

// ExitCode yalnız Done kapandıktan sonra anlamlıdır.
func (p *Proc) ExitCode() int { return p.exit }

// PID sürecin kimliğidir.
func (p *Proc) PID() int { return p.cmd.Process.Pid }

// Kill süreç ağacını hemen sonlandırır; bitmesi Done ile beklenir.
func (p *Proc) Kill() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.job != 0 {
		_, _, _ = procTerminateJobObject.Call(uintptr(p.job), 1)
		_ = p.cmd.Process.Kill()
	}
}
