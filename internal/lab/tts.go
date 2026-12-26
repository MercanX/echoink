package lab

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"echoink/internal/core"
	"echoink/internal/diag"
	"echoink/internal/tts"
)

// TTSOptions tek aygıtta, aynı metinle yapılacak üretimlerdir.
type TTSOptions struct {
	Text     string
	Language string
	Device   string
	Runs     int
	Timeout  time.Duration
	Dir      string // WAV dosyalarının yazılacağı klasör
}

// RunTTS metni Runs kez üretir. Metin deney kaydına yazılmaz, yalnız uzunluğu
// yazılır. Seçenekler geçersizse deney nil'dir; üretim başarısızsa hem deney hem
// hata döner.
func RunTTS(ctx context.Context, eng tts.Engine, sys diag.System, o TTSOptions) (*Experiment, error) {
	if err := os.MkdirAll(o.Dir, 0o700); err != nil {
		return nil, core.Errorf(core.KindInternal, "çıktı klasörü oluşturulamadı: %w", err)
	}
	e := &Experiment{
		ID: core.NewID(), Time: time.Now(), Kind: "tts", Status: StatusOK, System: sys,
		Model: "chatterbox-multilingual", Quant: "none", Device: o.Device, Language: o.Language,
		Source: "text", Runs: []Run{}, Characters: utf8.RuneCountInString(o.Text),
	}
	req := func(i int) tts.Request {
		return tts.Request{Text: o.Text, Language: o.Language, Device: o.Device, Timeout: o.Timeout,
			Output: filepath.Join(o.Dir, fmt.Sprintf("%s-%d.wav", e.ID, i+1))}
	}
	if err := req(0).Validate(); err != nil {
		return nil, err
	}
	e.Engine = strings.TrimSpace("chatterbox " + eng.Health(ctx).Version)
	start := time.Now()
	if err := eng.Load(ctx, o.Device); err != nil {
		e.setError(err, true)
		return e, err
	}
	load := time.Since(start)
	m := &e.Metrics
	m.LoadMS = millis(load)
	// Worker ayrı süreçtir; bellek ve işlemci süresi bu sürümde ölçülmez.
	m.PeakRAMMB, m.CPUMS, m.VRAMMB = core.Unavailable(), core.Unavailable(), core.Unavailable()
	vram := 0.0
	for i := range o.Runs {
		began := time.Now()
		res, err := eng.Synthesize(ctx, req(i))
		if err != nil {
			e.setError(err, true)
			return e, err
		}
		phase, took := "warm", time.Since(began)
		if i == 0 {
			phase, took = "cold", took+load
			m.FirstResultMS, m.AudioMS = millis(took), millis(res.AudioDuration)
		}
		rtf := core.Unavailable()
		if res.AudioDuration > 0 {
			rtf = core.Measured(round(took.Seconds()/res.AudioDuration.Seconds(), 3))
		}
		e.Runs = append(e.Runs, Run{phase, millis(took), rtf})
		e.Files = append(e.Files, res.Output)
		if vram = max(vram, res.VRAMPeakMB); vram > 0 {
			m.VRAMMB = core.Measured(round(vram, 1))
		}
	}
	m.TotalMS = millis(time.Since(start))
	return e, nil
}
