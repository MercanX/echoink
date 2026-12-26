package core

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCleanTemp(t *testing.T) {
	home := filepath.Join(t.TempDir(), "Veri Kökü ğ")
	CleanTemp(home)
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Fatalf("temizlik klasör oluşturdu: %v", err)
	}
	old, recent := time.Now().Add(-2*time.Hour), time.Now().Add(-time.Minute)
	files := []struct {
		path    string
		age     time.Time
		removed bool
	}{
		{`temp\.echoink-123456.tmp`, old, true},
		{`temp\.echoink-234567.tmp`, recent, false}, // yazım sürüyor olabilir
		{`temp\.echoink-.tmp`, old, false},
		{`temp\.echoink-12a.tmp`, old, false},
		{`temp\.echoink-123.wav`, old, false},
		{`temp\echoink-123.tmp`, old, false},
		{`temp\başka.tmp`, old, false},
		{`temp\alt\.echoink-123456.tmp`, old, false},
		{`.echoink-123456.tmp`, old, false},
		{`config\.echoink-123456.tmp`, old, false},
	}
	for _, f := range files {
		path := filepath.Join(home, f.path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, f.age, f.age); err != nil {
			t.Fatal(err)
		}
	}
	dir := filepath.Join(home, "temp", ".echoink-999.tmp")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(dir, old, old)

	CleanTemp(home)
	for _, f := range files {
		if _, err := os.Stat(filepath.Join(home, f.path)); os.IsNotExist(err) != f.removed {
			t.Errorf("%s: silindi=%v, beklenen %v", f.path, os.IsNotExist(err), f.removed)
		}
	}
	if _, err := os.Stat(dir); err != nil {
		t.Errorf("klasör silindi: %v", err)
	}
}

// Temizlik desenle ararken WriteFileAtomic'in verdiği adı tanımalıdır.
func TestCleanTempKnowsAtomicNames(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "temp")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.CreateTemp(dir, atomicPrefix+"*"+atomicSuffix)
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(f.Name(), old, old); err != nil {
		t.Fatal(err)
	}
	CleanTemp(home)
	if _, err := os.Stat(f.Name()); err != nil {
		t.Errorf("açık dosya silindi: %v", err)
	}
	f.Close()
	if err := os.Chtimes(f.Name(), old, old); err != nil {
		t.Fatal(err)
	}
	CleanTemp(home)
	if _, err := os.Stat(f.Name()); !os.IsNotExist(err) {
		t.Errorf("kalıntı silinmedi: %v", err)
	}
}
