package audio

import (
	"context"
	"encoding/binary"
	"time"

	"echoink/internal/core"
)

// device açık bir mikrofondur; veri 16 kHz mono 16 bit PCM'dir. Arayüz, kayıt
// kurallarının mikrofon açılmadan sınanabilmesi için vardır.
type device interface {
	Read() ([]byte, error) // beklemez; hazır veri yoksa boş döner
	Stop() ([]byte, error) // kaydı durdurur ve kalan veriyi verir
	Close()
}

const (
	pollInterval = 20 * time.Millisecond
	// stallLimit boyunca veri gelmezse mikrofon kesilmiş sayılır.
	stallLimit = 2 * time.Second
)

// Record varsayılan mikrofondan kaydeder. Yalnız açık kullanıcı işlemiyle
// çağrılmalıdır. stop kapanınca veya maxDur dolunca kayıt biter; ctx iptali ve
// mikrofon kesintisi hata döndürür, yarım kayıt kullanılmaz.
func Record(ctx context.Context, stop <-chan struct{}, maxDur time.Duration) (Clip, error) {
	return RecordFrom(ctx, "", stop, maxDur)
}

// Device bağlı bir kayıt aygıtıdır. ID aynı aygıt için kalıcıdır ve ayarda
// saklanır; Name ekranda gösterilir, Windows adı 31 karakterde kesebilir.
type Device struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// RecordFrom, Record gibidir ama deviceID'si verilen mikrofondan kaydeder; boş
// kimlik Windows'un varsayılanıdır. Aygıt bağlı değilse başka mikrofona geçilmez,
// CodeMicrophoneNotFound kodlu hata döner.
func RecordFrom(ctx context.Context, deviceID string, stop <-chan struct{}, maxDur time.Duration) (Clip, error) {
	dev, err := openDevice(deviceID)
	if err != nil {
		return Clip{}, err
	}
	return record(ctx, dev, stop, maxDur, stallLimit)
}

// findDevice kimliği tam eşleşen tek aygıtın sırasını döndürür. Aynı kimlikte
// birden çok aygıt varsa hangisinin seçildiği bilinemez; tahmin edilmez.
func findDevice(devices []Device, id string) (int, error) {
	found := -1
	for i, d := range devices {
		if d.ID != id {
			continue
		}
		if found >= 0 {
			return -1, core.CodedErrorf(core.CodeMicrophoneNotFound, core.KindDevice, "seçili mikrofon ayırt edilemiyor: aynı kimlikte birden çok aygıt var")
		}
		found = i
	}
	if found < 0 {
		return -1, core.CodedErrorf(core.CodeMicrophoneNotFound, core.KindDevice, "seçili mikrofon bağlı değil; bağlayın veya başka mikrofon seçin")
	}
	return found, nil
}

func record(ctx context.Context, dev device, stop <-chan struct{}, maxDur, stall time.Duration) (Clip, error) {
	defer dev.Close()
	maxBytes := int(maxDur.Seconds()*SampleRate) * 2
	var pcm []byte
	last := time.Now()
	tick := time.NewTicker(pollInterval)
	defer tick.Stop()
	for running := true; running && len(pcm) < maxBytes; {
		select {
		case <-ctx.Done():
			return Clip{}, core.ContextError(ctx)
		case <-stop:
			running = false
		case <-tick.C:
			b, err := dev.Read()
			if err != nil {
				return Clip{}, core.CodedErrorf(core.CodeMicrophoneLost, core.KindDevice, "mikrofon kaydı kesildi: %w", err)
			}
			if len(b) > 0 {
				pcm, last = append(pcm, b...), time.Now()
			} else if time.Since(last) > stall {
				return Clip{}, core.CodedErrorf(core.CodeMicrophoneLost, core.KindDevice, "mikrofon kaydı kesildi: %v boyunca veri gelmedi", stall)
			}
		}
	}
	rest, err := dev.Stop()
	if err != nil {
		return Clip{}, core.CodedErrorf(core.CodeMicrophoneLost, core.KindDevice, "mikrofon durdurulamadı: %w", err)
	}
	pcm = append(pcm, rest...)
	pcm = pcm[:min(len(pcm), maxBytes)]
	samples := make([]float32, len(pcm)/2)
	for i := range samples {
		samples[i] = float32(int16(binary.LittleEndian.Uint16(pcm[2*i:]))) / (1 << 15)
	}
	return Clip{Samples: samples}, nil
}
