package audio

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"echoink/internal/core"
)

// Hoparlör açılmaz: sıra test boyunca doludur, Play çalmaya hiç başlamaz.
func TestQueuedPlayCanBeCanceled(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ses.wav")
	if err := os.WriteFile(path, wav(1, 1, 16000, 16, make([]byte, 3200)), 0o600); err != nil {
		t.Fatal(err)
	}
	playing <- struct{}{}
	defer func() { <-playing }()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- Play(ctx, path) }()
	select {
	case err := <-done:
		t.Fatalf("sıra doluyken döndü: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	cancel()
	select {
	case err := <-done:
		if core.KindOf(err) != core.KindCanceled {
			t.Errorf("err = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("sırada bekleyen Play iptali görmedi")
	}
}

func TestLoadWAVLimited(t *testing.T) {
	path := filepath.Join(t.TempDir(), "örnek ses.wav")
	data := wav(1, 1, 16000, 16, make([]byte, 2*16000*2)) // 2 saniye
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	size := int64(len(data))
	for name, tc := range map[string]struct {
		size int64
		max  time.Duration
		ok   bool
	}{
		"sınırda": {size, 2 * time.Second, true},
		"büyük":   {size - 1, time.Minute, false},
		"uzun":    {size, 1900 * time.Millisecond, false},
	} {
		clip, raw, err := LoadWAVLimited(path, tc.size, tc.max)
		if tc.ok && (err != nil || clip.Duration() != 2*time.Second || len(raw) != len(data)) {
			t.Errorf("%s: %v, %v", name, clip.Duration(), err)
		}
		if !tc.ok && (core.KindOf(err) != core.KindInput || raw != nil) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
