// Package stt konuşmadan yazıya motorlarının sözleşmesini ve whisper.cpp
// bağdaştırıcısını içerir.
package stt

import (
	"context"
	"slices"
	"strings"
	"time"

	"echoink/internal/audio"
	"echoink/internal/core"
)

// Languages kabul edilen dil seçenekleridir; "auto" dili motora buldurur.
var Languages = []string{"tr", "fr", "en", "auto"}

// Health motorun kullanılabilirliğidir.
type Health struct {
	Ready   bool   `json:"ready"`
	Version string `json:"version,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

// Request tek bir motor çağrısıdır.
type Request struct {
	Audio    audio.Clip
	Model    string // sabitlenmiş model adı, ör. "base-q5_1"
	Language string
	Threads  int
	// Runs aynı sesin, model bellekten atılmadan kaç kez çevrileceğidir. İlki
	// soğuk, sonrakiler sıcak çağrıdır. Ölçüm dışında 1 kullanılır.
	Runs    int
	Timeout time.Duration
	// Prompt motora ipucu olarak verilen başlangıç metnidir (bkz. WordPrompt).
	Prompt string
}

// maxPromptChars geçici sınırdır; Whisper başlangıç metninin yalnız sınırlı bir
// bölümünü kullanır.
const maxPromptChars = 600

// WordPrompt kelime listesini başlangıç metnine çevirir. whisper-cli
// argümanları sistem kod sayfasıyla okuduğundan ASCII dışı harf içeren kelimeler
// bozulurdu; bunlar metne konmaz ve skipped ile bildirilir.
func WordPrompt(words []string) (prompt string, skipped []string, err error) {
	var use []string
	for _, w := range words {
		if isASCII(w) {
			use = append(use, w)
		} else {
			skipped = append(skipped, w)
		}
	}
	if prompt = strings.Join(use, ", "); len(prompt) > maxPromptChars {
		return "", skipped, core.Errorf(core.KindInput, "kelime listesi çok uzun: %d karakter, en çok %d", len(prompt), maxPromptChars)
	}
	return prompt, skipped, nil
}

func (r Request) validate() error {
	switch {
	case !slices.Contains(Languages, r.Language):
		return core.Errorf(core.KindUsage, "desteklenmeyen dil %q; seçenekler: %v", r.Language, Languages)
	case r.Threads < 1:
		return core.Errorf(core.KindUsage, "iş parçacığı sayısı en az 1 olmalı")
	case r.Runs < 1:
		return core.Errorf(core.KindUsage, "çalıştırma sayısı en az 1 olmalı")
	case !isASCII(r.Prompt) || len(r.Prompt) > maxPromptChars:
		return core.Errorf(core.KindUsage, "başlangıç metni yalnız ASCII ve en çok %d karakter olabilir", maxPromptChars)
	}
	return r.Audio.Check()
}

// Segment zaman aralığı bilinen metin parçasıdır.
type Segment struct {
	StartMS int64  `json:"start_ms"`
	EndMS   int64  `json:"end_ms"`
	Text    string `json:"text"`
}

// Transcript bir çağrının metnidir.
type Transcript struct {
	Text     string    `json:"text"`
	Language string    `json:"language"` // seçilen veya algılanan dil
	Segments []Segment `json:"segments"`
}

// Result metin ve gerçekten ölçülen değerlerdir.
type Result struct {
	Transcript Transcript
	Runs       []time.Duration // ilki süreç açılışını ve model yüklemesini içerir
	TextVaries bool            // çağrılardan en az biri Transcript'ten farklı metin verdi
	Total      time.Duration   // sürecin açılıştan kapanışa ömrü
	Load       time.Duration   // motorun bildirdiği model yükleme süresi; 0 ise bildirilmedi
	CPU        time.Duration
	PeakRAM    uint64 // bayt; 0 ise ölçülemedi
}

// Engine konuşmayı yazıya çeviren motordur. İptal ve zaman aşımı ctx ile
// yapılır; hatalar core.Error türündedir.
type Engine interface {
	Health(ctx context.Context) Health
	// Load modelin var, bozulmamış ve çok dilli olduğunu doğrular; modeli
	// bellekte tutan motorlar burada yükler.
	Load(ctx context.Context, model string) error
	Transcribe(ctx context.Context, req Request) (*Result, error)
	Close() error
}
