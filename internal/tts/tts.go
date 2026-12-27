// Package tts yazıdan sese motorlarının sözleşmesini ve Chatterbox
// bağdaştırıcısını içerir.
package tts

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"echoink/internal/core"
)

const (
	DeviceCUDA = "cuda"
	DeviceCPU  = "cpu"

	// MaxTextChars worker'ın kabul ettiği en uzun metindir.
	MaxTextChars = 20_000
)

var (
	Languages = []string{"tr", "fr", "en", "de"}
	Devices   = []string{DeviceCUDA, DeviceCPU}
)

// Health motorun kullanılabilirliğidir.
type Health struct {
	Ready   bool   `json:"ready"`
	Version string `json:"version,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

// MaxSeed kabul edilen en büyük tohumdur.
const MaxSeed = 1<<32 - 1

// Request tek bir ses üretimidir.
type Request struct {
	Text     string
	Language string // "tr", "fr", "en" veya "de"
	Device   string // "cuda" veya "cpu"
	VoiceRef string // referans ses dosyasının tam yolu; boşsa motorun kendi sesi
	Output   string // yazılacak WAV dosyasının tam yolu; klasörü var olmalı
	Timeout  time.Duration
	Seed     *int64 // rastgelelik tohumu, 0 ile MaxSeed arası; nil ise motor seçer
	// Progress her parçadan önce çağrılır; nil olabilir. Beklemeden dönmelidir.
	Progress func(chunk, chunks int)
	// Loading yalnız model bellekte değilse, yükleme başlarken bir kez çağrılır;
	// nil olabilir. Beklemeden dönmelidir.
	Loading func()
}

// Validate motoru başlatmadan anlaşılabilen hataları bulur.
func (r Request) Validate() error {
	switch {
	case !utf8.ValidString(r.Text):
		return core.Errorf(core.KindInput, "metin UTF-8 değil")
	case strings.IndexFunc(r.Text, func(c rune) bool { return unicode.IsLetter(c) || unicode.IsDigit(c) }) < 0:
		return core.Errorf(core.KindInput, "metin boş")
	case utf8.RuneCountInString(r.Text) > MaxTextChars:
		return core.Errorf(core.KindInput, "metin %d karakterden uzun", MaxTextChars)
	case !slices.Contains(Languages, r.Language):
		return core.Errorf(core.KindUsage, "desteklenmeyen dil %q; seçenekler: %s", r.Language, strings.Join(Languages, ", "))
	case r.Seed != nil && (*r.Seed < 0 || *r.Seed > MaxSeed):
		return core.Errorf(core.KindUsage, "tohum 0 ile %d arasında olmalı", int64(MaxSeed))
	case r.Timeout < 0:
		return core.Errorf(core.KindUsage, "zaman aşımı negatif olamaz")
	case !filepath.IsAbs(r.Output) || !strings.EqualFold(filepath.Ext(r.Output), ".wav"):
		return core.Errorf(core.KindUsage, "çıktı .wav uzantılı tam yol olmalı: %q", r.Output)
	}
	if err := checkDevice(r.Device); err != nil {
		return err
	}
	if st, err := os.Stat(filepath.Dir(r.Output)); err != nil || !st.IsDir() {
		return core.Errorf(core.KindInput, "çıktı klasörü yok: %s", filepath.Dir(r.Output))
	}
	if st, err := os.Stat(r.Output); err == nil && st.IsDir() {
		return core.Errorf(core.KindInput, "çıktı yolu bir klasör: %s", r.Output)
	}
	return nil
}

func checkDevice(device string) error {
	if !slices.Contains(Devices, device) {
		return core.Errorf(core.KindUsage, "desteklenmeyen TTS aygıtı %q; seçenekler: %s", device, strings.Join(Devices, ", "))
	}
	return nil
}

// Result üretilen sestir.
type Result struct {
	Output        string
	AudioDuration time.Duration
	Elapsed       time.Duration // motorun bildirdiği üretim süresi; model yükleme hariç
	Chunks        int
	SampleRate    int
	VRAMPeakMB    float64 // ayrılan en yüksek ekran kartı belleği; 0 ise bildirilmedi
}

// Engine ses üreten motordur. İptal ve zaman aşımı ctx ile yapılır; hatalar
// core.Error türündedir ve başarısız üretim yarım çıktı bırakmaz.
type Engine interface {
	Health(ctx context.Context) Health
	// Load modeli verilen aygıta yükler; yüklüyse hemen döner.
	Load(ctx context.Context, device string) error
	// Synthesize gerekirse modeli yükler. Request.Timeout yüklemeyi kapsamaz.
	Synthesize(ctx context.Context, req Request) (*Result, error)
	Close() error
}
