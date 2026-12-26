package diag

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Bu test gerçek bilgisayarı okur; kesin değer yerine tutarlılık denetler.
func TestCollectReadsRealMachine(t *testing.T) {
	home := t.TempDir()
	s := Collect(filepath.Join(home, "henüz", "yok"))
	t.Logf("%+v", s)
	if !strings.HasPrefix(s.Windows, "Windows ") || !strings.Contains(s.Windows, "derleme") {
		t.Errorf("windows = %q", s.Windows)
	}
	if s.CPU == "" || s.Threads != runtime.NumCPU() {
		t.Errorf("cpu = %q, %d", s.CPU, s.Threads)
	}
	total, ok1 := s.RAMTotalMB.Value()
	free, ok2 := s.RAMFreeMB.Value()
	if !ok1 || !ok2 || free <= 0 || free > total {
		t.Errorf("ram = %v / %v", s.RAMFreeMB, s.RAMTotalMB)
	}
	if v, ok := s.DiskFreeMB.Value(); !ok || v <= 0 || s.DiskPath != home {
		t.Errorf("disk = %v (%s)", s.DiskFreeMB, s.DiskPath)
	}
	if s.GPUs == nil {
		t.Error("gpus JSON'da null olmamalı")
	}
}
