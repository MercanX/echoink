// Package audio, STT motoru için ses hazırlar: WAV okuma, 16 kHz mono'ya
// çevirme, sessizlik denetimi ve mikrofon kaydı.
package audio

import (
	"encoding/binary"
	"io"
	"math"
	"os"
	"time"

	"echoink/internal/core"
)

// SampleRate motorlara verilen örnekleme hızıdır.
const SampleRate = 16000

const (
	// maxFileSize geçici kaynak sınırıdır; kesin değer Lab sonuçlarından sonra belirlenir.
	maxFileSize = 1 << 30
	// MinDuration altındaki kayıtlar boş sayılır.
	MinDuration = 100 * time.Millisecond
	// silencePeak altındaki tepe genlik (yaklaşık -60 dBFS) sessizlik sayılır.
	silencePeak = 0.001
)

// Clip 16 kHz mono sestir; örnekler [-1, 1] aralığındadır.
type Clip struct {
	Samples []float32
}

func (c Clip) Duration() time.Duration {
	return time.Duration(len(c.Samples)) * time.Second / SampleRate
}

// Check boş, çok kısa veya sessiz sesi reddeder. Whisper sessizlikte olmayan
// cümleler üretebildiği için bu denetim motordan önce yapılır.
func (c Clip) Check() error {
	if len(c.Samples) == 0 {
		return core.Errorf(core.KindInput, "ses boş")
	}
	if c.Duration() < MinDuration {
		return core.Errorf(core.KindInput, "ses çok kısa (%v)", c.Duration())
	}
	for _, s := range c.Samples {
		if s >= silencePeak || s <= -silencePeak {
			return nil
		}
	}
	return core.Errorf(core.KindInput, "ses sessiz; mikrofonu ve ses düzeyini denetleyin")
}

// ReadWAV dosyayı okur ve 16 kHz mono'ya çevirir.
func ReadWAV(path string) (Clip, error) {
	c, _, err := LoadWAV(path)
	return c, err
}

// LoadWAV çözülmüş sesle birlikte dosyanın değişmemiş içeriğini de verir.
func LoadWAV(path string) (Clip, []byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return Clip{}, nil, core.Errorf(core.KindInput, "ses dosyası açılamadı: %w", err)
	}
	defer f.Close()
	return DecodeFrom(f)
}

// LoadWAVLimited, LoadWAV gibidir; sınırı aşan dosyayı belleğe almadan, dosya
// boyutundan ve başlıktan anlayıp reddeder.
func LoadWAVLimited(path string, maxSize int64, maxDuration time.Duration) (Clip, []byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return Clip{}, nil, core.Errorf(core.KindInput, "ses dosyası açılamadı: %w", err)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return Clip{}, nil, core.Errorf(core.KindInput, "ses dosyası normal bir dosya değil: %s", path)
	}
	if st.Size() > maxSize {
		return Clip{}, nil, core.Errorf(core.KindInput, "ses dosyası %d MiB sınırını aşıyor", maxSize>>20)
	}
	if d := headerDuration(f, st.Size()); d > maxDuration.Seconds() {
		return Clip{}, nil, core.Errorf(core.KindInput, "ses en çok %v olabilir (bu dosya %.1f sn)", maxDuration, d)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return Clip{}, nil, core.Errorf(core.KindInput, "ses dosyası okunamadı: %w", err)
	}
	return DecodeFrom(f)
}

// FileDuration dosyanın süresini yalnız başlıklarını okuyarak döndürür; dosya
// açılamazsa veya başlığı bozuksa 0'dır.
func FileDuration(path string) time.Duration {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return 0
	}
	return time.Duration(headerDuration(f, st.Size()) * float64(time.Second))
}

// headerDuration süreyi saniye olarak yalnız bölüm başlıklarından hesaplar.
// Bozuk başlıkta 0 döner; ayrıntılı hatayı DecodeWAV verir.
func headerDuration(f io.ReadSeeker, fileSize int64) float64 {
	le := binary.LittleEndian
	var b [16]byte
	if _, err := io.ReadFull(f, b[:12]); err != nil {
		return 0
	}
	bytesPerSecond := 0.0
	for pos := int64(12); ; {
		if _, err := io.ReadFull(f, b[:8]); err != nil {
			return 0
		}
		id, size := string(b[:4]), int64(le.Uint32(b[4:]))
		pos += 8
		if id == "data" {
			if bytesPerSecond == 0 {
				return 0
			}
			return float64(min(size, fileSize-pos)) / bytesPerSecond
		}
		if id == "fmt " {
			if _, err := io.ReadFull(f, b[:16]); err != nil {
				return 0
			}
			bytesPerSecond = float64(le.Uint16(b[2:])) * float64(le.Uint32(b[4:])) * float64(le.Uint16(b[14:])) / 8
		}
		pos += size + size%2
		if _, err := f.Seek(pos, io.SeekStart); err != nil {
			return 0
		}
	}
}

// DecodeFrom WAV'ı bir akıştan, ör. stdin'den okur; boyut sınırı uygulanır.
func DecodeFrom(r io.Reader) (Clip, []byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxFileSize+1))
	if err != nil {
		return Clip{}, nil, core.Errorf(core.KindInput, "ses dosyası okunamadı: %w", err)
	}
	if len(data) > maxFileSize {
		return Clip{}, nil, core.Errorf(core.KindInput, "ses dosyası %d MiB sınırını aşıyor", maxFileSize>>20)
	}
	c, err := DecodeWAV(data)
	return c, data, err
}

const (
	formatPCM        = 1
	formatFloat      = 3
	formatExtensible = 0xFFFE
)

// DecodeWAV PCM 8/16/24/32 bit ve 32 bit float WAV verisini çözer.
func DecodeWAV(data []byte) (Clip, error) {
	bad := func(format string, args ...any) (Clip, error) {
		return Clip{}, core.Errorf(core.KindInput, "geçersiz WAV: "+format, args...)
	}
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return bad("RIFF/WAVE başlığı yok")
	}
	le := binary.LittleEndian
	var format, channels, bits, rate int
	for rest := data[12:]; len(rest) >= 8; {
		id, size := string(rest[:4]), uint64(le.Uint32(rest[4:]))
		rest = rest[8:]
		if id == "data" && size == math.MaxUint32 {
			size = uint64(len(rest)) // boruya yazan araçlar boyutu bilmez
		}
		if size > uint64(len(rest)) {
			return bad("%q bölümü yarım", id)
		}
		body := rest[:size]
		switch id {
		case "fmt ":
			if size < 16 {
				return bad("fmt bölümü kısa")
			}
			format, channels = int(le.Uint16(body)), int(le.Uint16(body[2:]))
			rate, bits = int(le.Uint32(body[4:])), int(le.Uint16(body[14:]))
			if format == formatExtensible {
				if size < 26 {
					return bad("genişletilmiş fmt bölümü kısa")
				}
				format = int(le.Uint16(body[24:]))
			}
		case "data":
			if format == 0 {
				return bad("fmt bölümü data'dan önce gelmeli")
			}
			if channels < 1 || channels > 32 || rate < 1000 || rate > 384000 {
				return bad("%d kanal, %d Hz desteklenmiyor", channels, rate)
			}
			mono, ok := decodeMono(body, format, bits, channels)
			if !ok {
				return Clip{}, core.Errorf(core.KindInput, "desteklenmeyen WAV biçimi (kod %d, %d bit)", format, bits)
			}
			return Clip{Samples: resample(mono, rate, SampleRate)}, nil
		}
		rest = rest[min(size+size%2, uint64(len(rest))):]
	}
	return bad("data bölümü yok")
}

func decodeMono(body []byte, format, bits, channels int) ([]float32, bool) {
	le := binary.LittleEndian
	var at func(b []byte) float64
	switch {
	case format == formatPCM && bits == 8:
		at = func(b []byte) float64 { return (float64(b[0]) - 128) / 128 }
	case format == formatPCM && bits == 16:
		at = func(b []byte) float64 { return float64(int16(le.Uint16(b))) / (1 << 15) }
	case format == formatPCM && bits == 24:
		at = func(b []byte) float64 {
			return float64(int32(uint32(b[0])<<8|uint32(b[1])<<16|uint32(b[2])<<24)) / (1 << 31)
		}
	case format == formatPCM && bits == 32:
		at = func(b []byte) float64 { return float64(int32(le.Uint32(b))) / (1 << 31) }
	case format == formatFloat && bits == 32:
		at = func(b []byte) float64 {
			v := float64(math.Float32frombits(le.Uint32(b)))
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return 0
			}
			return v
		}
	default:
		return nil, false
	}
	width := bits / 8
	out := make([]float32, len(body)/(width*channels))
	for i := range out {
		var sum float64
		for c := 0; c < channels; c++ {
			sum += at(body[(i*channels+c)*width:])
		}
		out[i] = float32(sum / float64(channels))
	}
	return out, true
}

// resample pencerelenmiş sinc süzgeciyle örnekleme hızını değiştirir; hız
// düşürürken yeni Nyquist sınırının üstünü bastırır.
func resample(in []float32, from, to int) []float32 {
	if from == to || len(in) == 0 {
		return in
	}
	g := gcd(from, to)
	step, phases := from/g, to/g // çıkış örneği n, girişte n*step/phases konumundadır
	cutoff := math.Min(1, float64(to)/float64(from)) * 0.95
	half := int(math.Ceil(16 / cutoff))
	taps := 2 * half
	table := make([]float32, phases*taps)
	for p := 0; p < phases; p++ {
		row := table[p*taps : (p+1)*taps]
		var sum float64
		w := make([]float64, taps)
		for k := range w {
			x := float64(k-half+1) - float64(p)/float64(phases)
			w[k] = 0.5 * (1 + math.Cos(math.Pi*math.Max(-1, math.Min(1, x/float64(half)))))
			if y := math.Pi * cutoff * x; y != 0 {
				w[k] *= math.Sin(y) / y
			}
			sum += w[k]
		}
		for k := range w {
			row[k] = float32(w[k] / sum)
		}
	}
	out := make([]float32, int(int64(len(in))*int64(to)/int64(from)))
	for n := range out {
		pos := int64(n) * int64(step)
		base, row := int(pos/int64(phases))-half+1, table[int(pos%int64(phases))*taps:]
		var sum float32
		for k := max(0, -base); k < taps && base+k < len(in); k++ {
			sum += in[base+k] * row[k]
		}
		out[n] = sum
	}
	return out
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// EncodeWAV sesi motorların beklediği 16 kHz mono 16 bit WAV'a çevirir.
func EncodeWAV(c Clip) []byte {
	le := binary.LittleEndian
	size := len(c.Samples) * 2
	b := make([]byte, 0, 44+size)
	b = append(b, "RIFF"...)
	b = le.AppendUint32(b, uint32(36+size))
	b = append(b, "WAVEfmt "...)
	b = le.AppendUint32(b, 16)
	b = le.AppendUint16(b, formatPCM)
	b = le.AppendUint16(b, 1)
	b = le.AppendUint32(b, SampleRate)
	b = le.AppendUint32(b, SampleRate*2)
	b = le.AppendUint16(b, 2)
	b = le.AppendUint16(b, 16)
	b = append(b, "data"...)
	b = le.AppendUint32(b, uint32(size))
	for _, s := range c.Samples {
		v := math.Round(float64(s) * (1 << 15))
		b = le.AppendUint16(b, uint16(int16(math.Max(-1<<15, math.Min(1<<15-1, v)))))
	}
	return b
}
