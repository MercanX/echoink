package winint

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
)

var (
	ErrTargetChanged = errors.New("hedef pencere değişti")
	ErrElevated      = errors.New("hedef pencere daha yüksek yetkiyle çalışıyor")
	ErrKeysHeld      = errors.New("değiştirici tuşlar bırakılmadı")
	ErrNothingToSend = errors.New("aktarılacak metin yok")
	// ErrPartial nedeniyle birlikte döner: metnin başı hedefe yazıldı, kalanı yazılmadı.
	ErrPartial = errors.New("metnin yalnız bir kısmı yazıldı")
)

const (
	keysTimeout = 3 * time.Second
	keysPoll    = 20 * time.Millisecond
	// pasteSettle hedefin panoyu okuması için beklenen süredir. Yapıştırmanın
	// bittiğini bildiren bir Windows olayı yoktur; değer geçici seçimdir.
	pasteSettle = 700 * time.Millisecond
	typeChunk   = 32
	typePause   = 10 * time.Millisecond
)

// Target metnin yazılacağı yerdir; kayıt başlarken not edilir.
type Target struct {
	Window  uintptr
	Process uint32
	Focus   uintptr // penceredeki odaklı denetim
}

// snapshot panonun değiştirilmeden önceki içeriğidir.
type snapshot struct {
	items []clipItem
	copy  uint64 // ownCopies'in o andaki değeri
}

type clipItem struct {
	format uint32
	data   []byte
}

// system aktarımın Windows'a bağlı adımlarıdır. Aktarım kuralları gerçek panoya
// ve pencerelere dokunmadan sınanabilsin diye arayüzdür.
type system interface {
	current() Target
	elevated(pid uint32) bool
	keysHeld() bool
	// swap içeriği saklayıp yerine metni koyar. İçerik eksiksiz geri
	// yüklenemeyecekse panoya dokunmaz ve ok=false döner.
	swap(text string) (s snapshot, ok bool, err error)
	// restore eski içeriği, panoda hâlâ bizim metnimiz varsa geri koyar.
	restore(s snapshot) error
	paste() error
	typeText(text string) error
	sleep(d time.Duration)
}

// FlattenText metni tek satıra indirir. Satır sonu terminalde komutu
// çalıştırabilir, sohbet uygulamalarında iletiyi gönderebilir.
func FlattenText(s string) string {
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
}

// deliver metni hedefe yazar. Hata dönerse çağıran metni önizlemede tutar.
// restored=false, metin yazıldı ama eski pano geri yüklenemedi demektir.
func deliver(ctx context.Context, sys system, t Target, text string) (restored bool, err error) {
	if text = FlattenText(text); text == "" {
		return true, ErrNothingToSend
	}
	check := func() error {
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case t.Window == 0 || sys.current() != t:
			return ErrTargetChanged
		case sys.keysHeld():
			return ErrKeysHeld
		}
		return nil
	}
	for waited := time.Duration(0); ; waited += keysPoll {
		if err = check(); !errors.Is(err, ErrKeysHeld) || waited >= keysTimeout {
			break
		}
		sys.sleep(keysPoll)
	}
	if err != nil {
		return true, err
	}
	if sys.elevated(t.Process) {
		return true, ErrElevated
	}

	old, ok, err := sys.swap(text)
	if err != nil {
		return true, err
	}
	if !ok {
		return true, typeAll(sys, check, text)
	}
	// Pano hazırlanırken odak değişmiş olabilir; tuşlardan hemen önce yeniden bak.
	if err = check(); err == nil {
		if err = sys.paste(); err == nil {
			sys.sleep(pasteSettle)
		}
	}
	return sys.restore(old) == nil, err
}

// typeAll metni panoya dokunmadan karakter olarak gönderir. Bir kısmı yazıldıktan
// sonra durursa hata ErrPartial'ı da taşır.
func typeAll(sys system, check func() error, text string) error {
	runes, sent := []rune(text), false
	for len(runes) > 0 {
		n := min(typeChunk, len(runes))
		err := check()
		if err == nil {
			err = sys.typeText(string(runes[:n]))
		}
		if err != nil {
			if sent && !errors.Is(err, ErrPartial) {
				err = fmt.Errorf("%w: %w", ErrPartial, err)
			}
			return err
		}
		runes, sent = runes[n:], true
		sys.sleep(typePause)
	}
	return nil
}
