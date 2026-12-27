package core

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"
)

// Command ayrı süreçte çalıştırılacak programdır. Argümanlar kabuktan geçmez.
type Command struct {
	Path      string // tam yol
	Args      []string
	Dir       string
	Timeout   time.Duration // 0 ise yalnız ctx sınırlar
	MaxOutput int           // stdout ve stderr'in her birinden saklanan son bayt sayısı; 0 ise 1 MiB
	Output    io.Writer     // yalnız Run: verilirse stdout ve stderr saklanmaz, geldikçe buraya sırayla yazılır
}

// ProcResult biten sürecin çıktısı ve kaynak kullanımıdır.
type ProcResult struct {
	ExitCode int
	Stdout   []byte
	Stderr   []byte
	Started  time.Time
	Duration time.Duration
	CPU      time.Duration
	PeakRAM  uint64 // tepe çalışma kümesi, bayt; 0 ise ölçülemedi
}

// waitDelay, süreç sonlandırıldıktan sonra açık kalan borular için beklenen süredir.
const waitDelay = 5 * time.Second

// Run programı çalıştırır ve bitmesini bekler. Süreç başladıysa hata durumunda
// da sonuç döner. İptal ve zaman aşımında bütün süreç ağacı sonlandırılır.
func Run(ctx context.Context, c Command) (*ProcResult, error) {
	if !filepath.IsAbs(c.Path) {
		return nil, Errorf(KindInternal, "program tam yolla verilmeli: %s", c.Path)
	}
	if c.Timeout > 0 {
		var stop context.CancelFunc
		ctx, stop = context.WithTimeout(ctx, c.Timeout)
		defer stop()
	}
	if ctx.Err() != nil {
		return nil, ContextError(ctx)
	}
	limit := c.MaxOutput
	if limit <= 0 {
		limit = 1 << 20
	}

	job, err := newKillJob()
	if err != nil {
		return nil, Errorf(KindInternal, "süreç grubu oluşturulamadı: %w", err)
	}
	defer syscall.CloseHandle(job) // kalan torun süreçleri de kapatır

	stdout, stderr := &tailBuffer{max: limit}, &tailBuffer{max: limit}
	cmd := exec.CommandContext(ctx, c.Path, c.Args...)
	cmd.Dir = c.Dir
	cmd.Stdout, cmd.Stderr = stdout, stderr
	if c.Output != nil {
		cmd.Stdout, cmd.Stderr = c.Output, c.Output
	}
	cmd.WaitDelay = waitDelay
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	cmd.Cancel = func() error {
		_, _, _ = procTerminateJobObject.Call(uintptr(job), 1)
		return cmd.Process.Kill()
	}

	started := time.Now()
	if err := cmd.Start(); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, Errorf(KindNotReady, "program bulunamadı: %w", err)
		}
		return nil, Errorf(KindEngine, "program başlatılamadı: %w", err)
	}
	// Süreç, işe atanana kadar kısa bir an grubun dışındadır; bu arada açtığı
	// alt süreç grupta olmaz. whisper.cpp alt süreç açmadığı için kabul edildi.
	proc, openErr := syscall.OpenProcess(processSetQuota|processTerminate|processQueryInformation, false, uint32(cmd.Process.Pid))
	if openErr == nil {
		defer syscall.CloseHandle(proc)
		_, _, _ = procAssignProcessToJobObject.Call(uintptr(job), uintptr(proc))
	}

	waitErr := cmd.Wait()
	res := &ProcResult{
		ExitCode: cmd.ProcessState.ExitCode(),
		Stdout:   stdout.bytes(),
		Stderr:   stderr.bytes(),
		Started:  started,
		Duration: time.Since(started),
		CPU:      cmd.ProcessState.UserTime() + cmd.ProcessState.SystemTime(),
	}
	if openErr == nil {
		res.PeakRAM = peakWorkingSet(proc)
	}
	var exitErr *exec.ExitError
	switch {
	case waitErr == nil:
		return res, nil
	case ctx.Err() != nil:
		return res, ContextError(ctx)
	case errors.As(waitErr, &exitErr):
		if uint32(res.ExitCode) == statusDLLNotFound {
			return res, Errorf(KindEngine, "program gerekli bir DLL'i bulamadı (0x%X)", uint32(res.ExitCode))
		}
		return res, Errorf(KindEngine, "program %d koduyla kapandı: %w", res.ExitCode, waitErr)
	}
	return res, Errorf(KindEngine, "program çıktısı okunamadı: %w", waitErr)
}

// tailBuffer yazılanın yalnız son max baytını tutar; süreci hiç bekletmez.
type tailBuffer struct {
	max int
	b   []byte
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.b = append(t.b, p...)
	if len(t.b) > 2*t.max {
		t.b = append(t.b[:0], t.b[len(t.b)-t.max:]...)
	}
	return len(p), nil
}

func (t *tailBuffer) bytes() []byte {
	if len(t.b) > t.max {
		return t.b[len(t.b)-t.max:]
	}
	return t.b
}

const (
	createNoWindow          = 0x08000000
	processTerminate        = 0x0001
	processSetQuota         = 0x0100
	processQueryInformation = 0x0400
	statusDLLNotFound       = 0xC0000135

	jobObjectExtendedLimitInformation = 9
	jobObjectLimitKillOnJobClose      = 0x2000
)

var (
	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	procCreateJobObject          = kernel32.NewProc("CreateJobObjectW")
	procSetInformationJobObject  = kernel32.NewProc("SetInformationJobObject")
	procAssignProcessToJobObject = kernel32.NewProc("AssignProcessToJobObject")
	procTerminateJobObject       = kernel32.NewProc("TerminateJobObject")
	procGetProcessMemoryInfo     = kernel32.NewProc("K32GetProcessMemoryInfo")
)

type jobLimits struct {
	perProcessUserTime, perJobUserTime int64
	limitFlags                         uint32
	minWorkingSet, maxWorkingSet       uintptr
	activeProcessLimit                 uint32
	affinity                           uintptr
	priorityClass, schedulingClass     uint32
	ioCounters                         [6]uint64
	processMemory, jobMemory           uintptr
	peakProcessMemory, peakJobMemory   uintptr
}

func newKillJob() (syscall.Handle, error) {
	h, _, err := procCreateJobObject.Call(0, 0)
	if h == 0 {
		return 0, err
	}
	info := jobLimits{limitFlags: jobObjectLimitKillOnJobClose}
	ok, _, err := procSetInformationJobObject.Call(h, jobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info))
	if ok == 0 {
		_ = syscall.CloseHandle(syscall.Handle(h))
		return 0, err
	}
	return syscall.Handle(h), nil
}

type processMemoryCounters struct {
	cb, pageFaults                   uint32
	peakWorkingSet, workingSet       uintptr
	quotaPeakPaged, quotaPaged       uintptr
	quotaPeakNonPaged, quotaNonPaged uintptr
	pagefileUsage, peakPagefileUsage uintptr
}

func peakWorkingSet(proc syscall.Handle) uint64 {
	var m processMemoryCounters
	m.cb = uint32(unsafe.Sizeof(m))
	ok, _, _ := procGetProcessMemoryInfo.Call(uintptr(proc), uintptr(unsafe.Pointer(&m)), uintptr(m.cb))
	if ok == 0 {
		return 0
	}
	return uint64(m.peakWorkingSet)
}
