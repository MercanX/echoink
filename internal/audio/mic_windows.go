package audio

import (
	"fmt"
	"runtime"
	"sync/atomic"
	"syscall"
	"unsafe"

	"echoink/internal/core"
)

var (
	winmm                   = syscall.NewLazyDLL("winmm.dll")
	procWaveInGetNumDevs    = winmm.NewProc("waveInGetNumDevs")
	procWaveInGetDevCaps    = winmm.NewProc("waveInGetDevCapsW")
	procWaveInMessage       = winmm.NewProc("waveInMessage")
	procWaveInOpen          =winmm.NewProc("waveInOpen")
	procWaveInPrepareHeader = winmm.NewProc("waveInPrepareHeader")
	procWaveInUnprepare     = winmm.NewProc("waveInUnprepareHeader")
	procWaveInAddBuffer     = winmm.NewProc("waveInAddBuffer")
	procWaveInStart         = winmm.NewProc("waveInStart")
	procWaveInReset         = winmm.NewProc("waveInReset")
	procWaveInClose         = winmm.NewProc("waveInClose")
)

const (
	waveMapper  = 0xFFFFFFFF // Windows'taki varsayılan kayıt aygıtı
	whdrDone    = 1
	bufferCount = 8
	bufferBytes = SampleRate * 2 / 10 // 100 ms

	waveMapped = 4 // WAVE_MAPPED: seçili aygıtta da 16 kHz'e dönüştürme yapılır

	// DRV_QUERYFUNCTIONINSTANCEID(SIZE): aygıt açılmadan kalıcı kimliğini verir.
	queryInstanceID     = 0x0811
	queryInstanceIDSize = 0x0812
)

// waveInCaps, WAVEINCAPSW yapısıdır (80 bayt).
type waveInCaps struct {
	mid, pid      uint16
	driverVersion uint32
	name          [32]uint16
	formats       uint32
	channels, _   uint16
}

type waveFormat struct {
	tag, channels         uint16
	rate, bytesPerSec     uint32
	blockAlign, bits, ext uint16
}

type waveHeader struct {
	data             uintptr
	length, recorded uint32
	user             uintptr
	flags, loops     uint32
	next, reserved   uintptr
}

type micBuffer struct {
	hdr  waveHeader
	data [bufferBytes]byte
}

type microphone struct {
	handle uintptr
	bufs   []*micBuffer
	next   int // sırada dolması beklenen tampon
	pin    runtime.Pinner
}

func mmCall(p *syscall.LazyProc, args ...uintptr) error {
	if code, _, _ := p.Call(args...); code != 0 {
		return fmt.Errorf("%s: Windows ses hatası %d", p.Name, code)
	}
	return nil
}

// Devices bağlı kayıt aygıtlarını listeler; hiçbirini açmaz. Mikrofon yoksa liste
// boştur.
func Devices() ([]Device, error) {
	n, _, _ := procWaveInGetNumDevs.Call()
	devices := make([]Device, 0, n)
	for i := uintptr(0); i < n; i++ {
		d, err := deviceAt(i)
		if err != nil { // atlansaydı sıra numaraları kayar, yanlış mikrofon açılabilirdi
			return nil, core.Errorf(core.KindDevice, "mikrofonlar listelenemedi: %w", err)
		}
		devices = append(devices, d)
	}
	return devices, nil
}

func deviceAt(index uintptr) (Device, error) {
	var caps waveInCaps
	if err := mmCall(procWaveInGetDevCaps, index, uintptr(unsafe.Pointer(&caps)), unsafe.Sizeof(caps)); err != nil {
		return Device{}, err
	}
	d := Device{Name: syscall.UTF16ToString(caps.name[:])}
	d.ID = "name:" + d.Name // Windows kalıcı kimlik vermezse elde kalan tek ayırt edici
	var size uint32
	if mmCall(procWaveInMessage, index, queryInstanceIDSize, uintptr(unsafe.Pointer(&size)), 0) == nil && size >= 4 && size <= 4096 {
		id := make([]uint16, size/2)
		if mmCall(procWaveInMessage, index, queryInstanceID, uintptr(unsafe.Pointer(&id[0])), uintptr(size)) == nil {
			if s := syscall.UTF16ToString(id); s != "" {
				d.ID = s
			}
		}
	}
	return d, nil
}

func openDevice(id string) (device, error) {
	if n, _, _ := procWaveInGetNumDevs.Call(); n == 0 {
		return nil, core.CodedErrorf(core.CodeMicrophoneNotFound, core.KindDevice, "mikrofon bulunamadı")
	}
	if id == "" {
		return openMicrophone(waveMapper, 0)
	}
	devices, err := Devices()
	if err != nil {
		return nil, err
	}
	i, err := findDevice(devices, id)
	if err != nil {
		return nil, err
	}
	dev, err := openMicrophone(uintptr(i), waveMapped)
	if err != nil {
		return nil, err
	}
	// Listeleme ile açma arasında aygıt takılıp çıkarıldıysa sıra başka mikrofonu
	// gösterebilir; o kayıt kullanılmaz.
	if d, err := deviceAt(uintptr(i)); err != nil || d.ID != id {
		dev.Close()
		return nil, core.CodedErrorf(core.CodeMicrophoneNotFound, core.KindDevice, "mikrofonlar değişti; yeniden deneyin")
	}
	return dev, nil
}

func openMicrophone(index, flags uintptr) (device, error) {
	m := &microphone{}
	f := waveFormat{tag: formatPCM, channels: 1, rate: SampleRate, bytesPerSec: SampleRate * 2, blockAlign: 2, bits: 16}
	if err := mmCall(procWaveInOpen, uintptr(unsafe.Pointer(&m.handle)), index,
		uintptr(unsafe.Pointer(&f)), 0, 0, flags); err != nil {
		return nil, core.CodedErrorf(core.CodeMicrophoneOpen, core.KindDevice, "mikrofon açılamadı (Windows gizlilik iznini denetleyin): %w", err)
	}
	for i := 0; i < bufferCount; i++ {
		b := &micBuffer{}
		m.pin.Pin(b) // Windows tamponu çağrı bittikten sonra da kullanır
		b.hdr.data, b.hdr.length = uintptr(unsafe.Pointer(&b.data)), bufferBytes
		m.bufs = append(m.bufs, b)
		err := m.header(procWaveInPrepareHeader, b)
		if err == nil {
			err = m.header(procWaveInAddBuffer, b)
		}
		if err != nil {
			m.Close()
			return nil, core.CodedErrorf(core.CodeMicrophoneOpen, core.KindDevice, "mikrofon hazırlanamadı: %w", err)
		}
	}
	if err := mmCall(procWaveInStart, m.handle); err != nil {
		m.Close()
		return nil, core.CodedErrorf(core.CodeMicrophoneOpen, core.KindDevice, "kayıt başlatılamadı: %w", err)
	}
	return m, nil
}

func (m *microphone) header(p *syscall.LazyProc, b *micBuffer) error {
	return mmCall(p, m.handle, uintptr(unsafe.Pointer(&b.hdr)), unsafe.Sizeof(b.hdr))
}

// take dolu tamponları sırayla boşaltır; requeue ise yeniden kayda verir.
func (m *microphone) take(requeue bool) ([]byte, error) {
	var out []byte
	for range m.bufs {
		b := m.bufs[m.next]
		if atomic.LoadUint32(&b.hdr.flags)&whdrDone == 0 {
			break
		}
		out = append(out, b.data[:min(b.hdr.recorded, bufferBytes)]...)
		m.next = (m.next + 1) % len(m.bufs)
		if requeue {
			if err := m.header(procWaveInAddBuffer, b); err != nil {
				return out, err
			}
		}
	}
	return out, nil
}

func (m *microphone) Read() ([]byte, error) { return m.take(true) }

func (m *microphone) Stop() ([]byte, error) {
	if err := mmCall(procWaveInReset, m.handle); err != nil {
		return nil, err
	}
	return m.take(false)
}

func (m *microphone) Close() {
	_ = mmCall(procWaveInReset, m.handle)
	released := true
	for _, b := range m.bufs {
		released = m.header(procWaveInUnprepare, b) == nil && released
	}
	if mmCall(procWaveInClose, m.handle) == nil || released {
		m.pin.Unpin()
	}
	// Windows tamponları bırakmadıysa sabitleme bilerek sürer: serbest bırakılan
	// belleğe sürücünün yazması, küçük bir sızıntıdan daha kötüdür.
}
