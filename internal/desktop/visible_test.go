package desktop

import (
	"testing"

	"echoink/internal/winint"
)

func onScreen(h uintptr) bool {
	r, _, _ := user32.NewProc("IsWindowVisible").Call(h)
	return r != 0
}

// Uygulama pencereyi ve göstergeyi doğru anda göstermek ister; testler
// çalışırken ise kullanıcının ekranında pencere açılmaz.
func TestWindowsAreRequestedButStayOffScreen(t *testing.T) {
	u, r := hiddenUI(t, fakeSTT{text: "metin"})
	check := func(when string, h uintptr, want bool) {
		t.Helper()
		if got := r.takeShown(h); got != want {
			t.Errorf("%s: gösterme isteği %v, beklenen %v", when, got, want)
		}
		if onScreen(u.hwnd) || onScreen(u.overlay) {
			t.Errorf("%s: pencere ekranda", when)
		}
	}

	if !u.startDictation(nil) {
		t.Fatal("kayıt başlamadı")
	}
	eventually(t, "kayıt", func() bool { return u.dict.current() == recording })
	u.runPosted()
	check("kayıt sürerken gösterge", u.overlay, true)
	check("kayıt sürerken pencere", u.hwnd, false)
	u.dict.cancel()
	u.dict.wg.Wait()
	u.runPosted()
	check("iptalden sonra gösterge", u.overlay, false)
	check("iptalden sonra pencere", u.hwnd, false)

	u.onDictation(event{Text: "metin", Sent: true})
	check("metin gönderilince", u.hwnd, false)
	u.onDictation(event{Text: "metin", SendErr: winint.ErrTargetChanged})
	check("metin gönderilemeyince", u.hwnd, true)
	if r.fronted != 0 {
		t.Error("kullanıcı istemeden odak istendi")
	}

	u.handle(u.hwnd, wmTray, 0, wmLButtonUp)
	check("tepsiye tıklanınca", u.hwnd, true)
	if r.fronted != 1 {
		t.Errorf("tepsiden açılan pencere öne alınmadı: %d", r.fronted)
	}
}
