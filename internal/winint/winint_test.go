package winint

import (
	"context"
	"errors"
	"testing"
	"time"
	"unsafe"
)

func TestParseHotkey(t *testing.T) {
	for in, want := range map[string]string{
		"ctrl + alt+space": "Ctrl+Alt+Space", "Shift+Ctrl+d": "Ctrl+Shift+D", "F9": "F9", "win+F24": "Win+F24", "Alt+7": "Alt+7",
	} {
		h, err := ParseHotkey(in)
		if err != nil || h.String() != want {
			t.Errorf("%q = %q, %v; beklenen %q", in, h, err, want)
		}
	}
	for _, in := range []string{"", "A", "Shift+A", "Ctrl", "Ctrl+", "Ctrl+Ctrl+A", "Ctrl+F25", "Ctrl+ş", "Foo+A", "Space"} {
		if h, err := ParseHotkey(in); !errors.Is(err, ErrHotkeyInvalid) {
			t.Errorf("%q kabul edildi: %v, %v", in, h, err)
		}
	}
}

func TestFlattenText(t *testing.T) {
	if got := FlattenText(" rm x\r\nikinci\tsatır \x1b😀\n"); got != "rm x ikinci satır 😀" {
		t.Errorf("%q", got)
	}
}

// Yapı boyutu yanlışsa Windows çağrıları sessizce başarısız olur.
func TestStructSizes(t *testing.T) {
	if n := unsafe.Sizeof(keyInput{}); n != 40 {
		t.Errorf("INPUT %d", n)
	}
	if n := unsafe.Sizeof(notifyIconData{}); n != 976 {
		t.Errorf("NOTIFYICONDATAW %d", n)
	}
	if n := unsafe.Sizeof(guiThreadInfo{}); n != 72 {
		t.Errorf("GUITHREADINFO %d", n)
	}
}

func TestMemoryFormat(t *testing.T) {
	for _, c := range []struct {
		f    uint32
		name string
		want bool
	}{{13, "", true}, {17, "", true}, {14, "", false}, {0x80, "", false}, {0x300, "", false},
		{0xC123, "HTML Format", true}, {0xC123, "DataObject", false}, {0xC123, "", false}} {
		if got := memoryFormat(c.f, c.name); got != c.want {
			t.Errorf("%#x %q = %v", c.f, c.name, got)
		}
	}
}

func TestAutostartCommandQuotesPath(t *testing.T) {
	if got := autostartCommand(`C:\Program Files\e.exe`); got != `"C:\Program Files\e.exe" --tray` {
		t.Error(got)
	}
}

// fakeSystem pano, pencere ve klavyenin bellekteki karşılığıdır.
type fakeSystem struct {
	target     Target
	clip       string
	foreign    bool // panoyu başkası değiştirdi
	unsafeClip bool
	admin      bool
	heldFor    int // keysHeld bu kadar kez true döner
	pasteErr   error
	onSwap     func(*fakeSystem)
	onSleep    func(*fakeSystem, time.Duration)
	pasted     string
	typed      string
}

func (f *fakeSystem) current() Target      { return f.target }
func (f *fakeSystem) elevated(uint32) bool { return f.admin }
func (f *fakeSystem) keysHeld() bool       { f.heldFor--; return f.heldFor >= 0 }
func (f *fakeSystem) swap(text string) (snapshot, bool, error) {
	if f.unsafeClip {
		return snapshot{}, false, nil
	}
	s := snapshot{items: []clipItem{{1, []byte(f.clip)}}}
	f.clip = text
	if f.onSwap != nil {
		f.onSwap(f)
	}
	return s, true, nil
}
func (f *fakeSystem) restore(s snapshot) error {
	if !f.foreign {
		f.clip = string(s.items[0].data)
	}
	return nil
}
func (f *fakeSystem) paste() error {
	if f.pasteErr == nil {
		f.pasted = f.clip
	}
	return f.pasteErr
}
func (f *fakeSystem) typeText(s string) error { f.typed += s; return nil }
func (f *fakeSystem) sleep(d time.Duration) {
	if f.onSleep != nil {
		f.onSleep(f, d)
	}
}

func TestDeliver(t *testing.T) {
	home, other := Target{1, 10, 5}, Target{2, 20, 6}
	boom := errors.New("boom")
	cases := []struct {
		name                string
		sys                 fakeSystem
		text                string
		err                 error
		pasted, typed, clip string
	}{
		{name: "yapıştırır ve eskiyi geri koyar", text: "bir\niki", pasted: "bir iki", clip: "eski"},
		{name: "boş metin", text: " \n", err: ErrNothingToSend, clip: "eski"},
		{name: "odak baştan değişmiş", sys: fakeSystem{target: other}, text: "x", err: ErrTargetChanged, clip: "eski"},
		{name: "aynı pencerede başka alan", sys: fakeSystem{target: Target{1, 10, 9}}, text: "x", err: ErrTargetChanged, clip: "eski"},
		{name: "odak pano hazırlanırken değişti", sys: fakeSystem{onSwap: func(f *fakeSystem) { f.target = other }},
			text: "x", err: ErrTargetChanged, clip: "eski"},
		{name: "yönetici penceresi", sys: fakeSystem{admin: true}, text: "x", err: ErrElevated, clip: "eski"},
		{name: "tuşlar sonra bırakıldı", sys: fakeSystem{heldFor: 5}, text: "x", pasted: "x", clip: "eski"},
		{name: "tuşlar bırakılmadı", sys: fakeSystem{heldFor: 1 << 30}, text: "x", err: ErrKeysHeld, clip: "eski"},
		{name: "yapıştırma hatasında da geri koyar", sys: fakeSystem{pasteErr: boom}, text: "x", err: boom, clip: "eski"},
		{name: "kullanıcının yeni kopyası kalır", sys: fakeSystem{onSleep: func(f *fakeSystem, _ time.Duration) { f.clip, f.foreign = "yeni", true }},
			text: "x", pasted: "x", clip: "yeni"},
		{name: "geri yüklenemeyen panoya dokunmaz", sys: fakeSystem{unsafeClip: true}, text: "şğü 😀", typed: "şğü 😀", clip: "eski"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := c.sys
			s.clip = "eski"
			if s.target == (Target{}) {
				s.target = home
			}
			_, err := deliver(context.Background(), &s, home, c.text)
			if !errors.Is(err, c.err) || s.pasted != c.pasted || s.typed != c.typed || s.clip != c.clip {
				t.Errorf("err=%v pasted=%q typed=%q clip=%q", err, s.pasted, s.typed, s.clip)
			}
		})
	}
}

func TestDeliverStopsTypingWhenFocusChanges(t *testing.T) {
	home := Target{1, 10, 5}
	s := fakeSystem{target: home, unsafeClip: true, onSleep: func(f *fakeSystem, _ time.Duration) { f.target = Target{} }}
	long := make([]rune, typeChunk*3)
	for i := range long {
		long[i] = 'a'
	}
	if _, err := deliver(context.Background(), &s, home, string(long)); !errors.Is(err, ErrTargetChanged) || !errors.Is(err, ErrPartial) || len(s.typed) != typeChunk {
		t.Errorf("err=%v, yazılan %d", err, len(s.typed))
	}
	// Hiç karakter yazılmadıysa sonuç kısmi sayılmaz.
	s = fakeSystem{target: Target{2, 20, 6}, unsafeClip: true}
	if _, err := deliver(context.Background(), &s, home, "x"); !errors.Is(err, ErrTargetChanged) || errors.Is(err, ErrPartial) || s.typed != "" {
		t.Errorf("yazılmadan: err=%v, yazılan %q", err, s.typed)
	}
}

func TestDeliverCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s := fakeSystem{target: Target{1, 1, 1}, clip: "eski"}
	if _, err := deliver(ctx, &s, s.target, "x"); !errors.Is(err, context.Canceled) || s.pasted != "" || s.clip != "eski" {
		t.Errorf("%v %+v", err, s)
	}
}
