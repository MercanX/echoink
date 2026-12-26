package audio

import (
	"context"
	"testing"
	"time"

	"echoink/internal/core"
)

func TestFindDevice(t *testing.T) {
	devices := []Device{{"a", "Mikrofon"}, {"b", "Mikrofon"}, {"ikiz", "x"}, {"ikiz", "y"}}
	if i, err := findDevice(devices, "b"); err != nil || i != 1 {
		t.Fatalf("aynı adlı aygıtlardan ikincisi seçilmeliydi: %d, %v", i, err)
	}
	for _, id := range []string{"yok", "A", "ikiz"} {
		if _, err := findDevice(devices, id); core.KindOf(err) != core.KindDevice || core.CodeOf(err) != "microphone_not_found" {
			t.Errorf("%q: beklenmeyen hata %v", id, err)
		}
	}
}

// Listeleme gerçek Windows çağrısıdır ama aygıt açmaz.
func TestDevicesHaveIdentity(t *testing.T) {
	devices, err := Devices()
	if err != nil || devices == nil {
		t.Fatalf("liste %v, hata %v", devices, err)
	}
	for _, d := range devices {
		if d.ID == "" {
			t.Errorf("kimliksiz aygıt: %+v", d)
		}
	}
	t.Logf("%d aygıt", len(devices))
}

// Bağlı olmayan kimlikte hiçbir mikrofon açılmaz.
func TestRecordFromMissingDevice(t *testing.T) {
	_, err := RecordFrom(context.Background(), "bagli-olmayan-aygit", nil, time.Second)
	if core.KindOf(err) != core.KindDevice || core.CodeOf(err) != "microphone_not_found" {
		t.Fatalf("beklenmeyen hata: %v", err)
	}
}
