package audio

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"echoink/internal/core"
)

// wav verilen ham örnek baytlarından WAV dosyası kurar.
func wav(format, channels, rate, bits int, body []byte) []byte {
	le := binary.LittleEndian
	b := []byte("RIFF\x00\x00\x00\x00WAVEfmt \x10\x00\x00\x00")
	b = le.AppendUint16(b, uint16(format))
	b = le.AppendUint16(b, uint16(channels))
	b = le.AppendUint32(b, uint32(rate))
	b = le.AppendUint32(b, uint32(rate*channels*bits/8))
	b = le.AppendUint16(b, uint16(channels*bits/8))
	b = le.AppendUint16(b, uint16(bits))
	b = append(b, "LIST\x03\x00\x00\x00abc\x00data"...) // tek uzunluklu ek bölüm
	b = le.AppendUint32(b, uint32(len(body)))
	return append(b, body...)
}

func TestDecodeWAVFormats(t *testing.T) {
	half := binary.LittleEndian.AppendUint32(nil, math.Float32bits(0.5))
	for name, tc := range map[string]struct {
		format, bits int
		sample       []byte
	}{
		"8 bit":  {1, 8, []byte{192}},
		"16 bit": {1, 16, []byte{0, 0x40}},
		"24 bit": {1, 24, []byte{0, 0, 0x40}},
		"32 bit": {1, 32, []byte{0, 0, 0, 0x40}},
		"float":  {3, 32, half},
	} {
		// Sol kanal 0,5; sağ kanal 0,5: mono 0,5 olmalı.
		c, err := DecodeWAV(wav(tc.format, 2, SampleRate, tc.bits, append(append([]byte{}, tc.sample...), tc.sample...)))
		if err != nil || len(c.Samples) != 1 || c.Samples[0] != 0.5 {
			t.Errorf("%s: %v %v", name, c.Samples, err)
		}
	}
}

func TestDecodeWAVRejectsBadInput(t *testing.T) {
	good := wav(1, 1, SampleRate, 16, make([]byte, 100))
	for name, data := range map[string][]byte{
		"boş dosya":        nil,
		"WAV değil":        []byte("bu bir metin dosyasıdır, ses değil"),
		"yarım data":       good[:len(good)-10],
		"data yok":         good[:36],
		"bilinmeyen kod":   wav(85, 1, SampleRate, 16, make([]byte, 100)),
		"sıfır kanal":      wav(1, 0, SampleRate, 16, make([]byte, 100)),
		"sıfır örnek hızı": wav(1, 1, 0, 16, make([]byte, 100)),
	} {
		if _, err := DecodeWAV(data); core.KindOf(err) != core.KindInput {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if _, err := ReadWAV(filepath.Join(t.TempDir(), "yok.wav")); core.KindOf(err) != core.KindInput {
		t.Errorf("olmayan dosya: %v", err)
	}
}

func tone(freq float64, rate, n int) []float32 {
	s := make([]float32, n)
	for i := range s {
		s[i] = float32(0.5 * math.Sin(2*math.Pi*freq*float64(i)/float64(rate)))
	}
	return s
}

func rms(s []float32) float64 {
	var sum float64
	for _, v := range s {
		sum += float64(v) * float64(v)
	}
	return math.Sqrt(sum / float64(len(s)))
}

func TestResampleKeepsSpeechBandAndBlocksAliasing(t *testing.T) {
	for _, rate := range []int{8000, 22050, 44100, 48000} {
		out := resample(tone(1000, rate, rate), rate, SampleRate)
		if len(out) != SampleRate {
			t.Fatalf("%d Hz: uzunluk %d", rate, len(out))
		}
		want := tone(1000, SampleRate, SampleRate)
		for i := 200; i < len(out)-200; i++ {
			if d := math.Abs(float64(out[i] - want[i])); d > 0.01 {
				t.Fatalf("%d Hz: %d. örnekte sapma %.3f", rate, i, d)
			}
		}
	}
	// 12 kHz, 16 kHz'lik çıkışta temsil edilemez; bastırılmazsa 4 kHz'e katlanır.
	out := resample(tone(12000, 48000, 48000), 48000, SampleRate)
	if r := rms(out[200 : len(out)-200]); r > 0.005 {
		t.Errorf("katlanma bastırılmadı: rms %.4f", r)
	}
}

func TestEncodeRoundTripThroughTurkishPath(t *testing.T) {
	in := Clip{Samples: []float32{0, 0.25, -0.5, 1.5, -1.5}}
	path := filepath.Join(t.TempDir(), "ses kaydı ğış.wav")
	if err := os.WriteFile(path, EncodeWAV(in), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := ReadWAV(path)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []float32{0, 0.25, -0.5, 1, -1} { // taşan değer kırpılır
		if math.Abs(float64(out.Samples[i]-want)) > 0.0001 {
			t.Errorf("örnek %d = %v, beklenen %v", i, out.Samples[i], want)
		}
	}
}

func TestCheckRejectsEmptyShortAndSilent(t *testing.T) {
	noise := tone(440, SampleRate, SampleRate)
	quiet := make([]float32, SampleRate)
	for i := range quiet {
		quiet[i] = 0.0005
	}
	for name, s := range map[string][]float32{
		"boş": nil, "kısa": noise[:100], "sıfır": make([]float32, SampleRate), "çok kısık": quiet,
	} {
		if err := (Clip{s}).Check(); core.KindOf(err) != core.KindInput {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if err := (Clip{noise}).Check(); err != nil {
		t.Errorf("geçerli ses reddedildi: %v", err)
	}
}

// fakeDevice mikrofon açmadan kayıt kurallarını sınar.
type fakeDevice struct {
	chunk   []byte
	reads   int // bu kadar okumadan sonra veri kesilir; negatifse kesilmez
	err     error
	stopped bool
	closed  bool
}

func (d *fakeDevice) Read() ([]byte, error) {
	if d.reads == 0 {
		return nil, d.err
	}
	d.reads--
	return d.chunk, nil
}
func (d *fakeDevice) Stop() ([]byte, error) { d.stopped = true; return []byte{0, 0x40}, nil }
func (d *fakeDevice) Close()                { d.closed = true }

func TestRecordStopAndLimit(t *testing.T) {
	stop := make(chan struct{})
	close(stop)
	d := &fakeDevice{reads: -1}
	c, err := record(context.Background(), d, stop, time.Minute, time.Second)
	if err != nil || len(c.Samples) != 1 || c.Samples[0] != 0.5 || !d.stopped || !d.closed {
		t.Errorf("durdurma: %v %v %+v", c.Samples, err, d)
	}

	d = &fakeDevice{chunk: make([]byte, 3200), reads: -1}
	c, err = record(context.Background(), d, nil, 150*time.Millisecond, time.Second)
	if err != nil || c.Duration() != 150*time.Millisecond || !d.closed {
		t.Errorf("süre sınırı: %v %v", c.Duration(), err)
	}
}

func TestRecordInterruptionAndCancel(t *testing.T) {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	for name, tc := range map[string]struct {
		ctx  context.Context
		dev  *fakeDevice
		want core.Kind
	}{
		"veri kesildi":     {context.Background(), &fakeDevice{chunk: make([]byte, 320), reads: 2}, core.KindDevice},
		"aygıt hatası":     {context.Background(), &fakeDevice{err: errors.New("çıkarıldı")}, core.KindDevice},
		"kullanıcı iptali": {canceled, &fakeDevice{}, core.KindCanceled},
	} {
		c, err := record(tc.ctx, tc.dev, nil, time.Minute, 100*time.Millisecond)
		if core.KindOf(err) != tc.want || len(c.Samples) != 0 || !tc.dev.closed {
			t.Errorf("%s: err=%v kapandı=%v", name, err, tc.dev.closed)
		}
	}
}
