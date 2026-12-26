package core

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLockFileIsExclusiveAndLeavesNoFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kilit ğ.lock")
	unlock, err := LockFile(path, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := LockFile(path, 50*time.Millisecond); KindOf(err) != KindTimeout {
		t.Errorf("kilitliyken: %v", err)
	}
	time.AfterFunc(50*time.Millisecond, unlock)
	second, err := LockFile(path, 5*time.Second)
	if err != nil {
		t.Fatalf("bırakılan kilit alınamadı: %v", err)
	}
	second()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("kilit dosyası kaldı: %v", err)
	}
	if _, err := LockFile(filepath.Join(path, "yok", "a.lock"), time.Minute); KindOf(err) != KindInternal {
		t.Errorf("olmayan klasör: %v", err)
	}
}
