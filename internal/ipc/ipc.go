// Package ipc, CLI'nın işini aynı kullanıcının açık masaüstü uygulamasına named
// pipe ile iletir; ağ portu açmaz. Uygulama Serve ile dinler, CLI Client kullanır.
//
// Bağlantı başına tek iş yapılır. Her ileti 4 baytlık küçük uçlu uzunluk ve
// içerikten oluşur; ses dışındaki içerik JSON'dur:
//
//	sunucu: hello
//	istemci: request
//	sunucu: op "transcribe" ise bellekte yer açılınca Ready olan reply
//	istemci: Ready gelince uzunluksuz, request.Audio baytlık 16 kHz mono 16 bit PCM
//	sunucu: sıfır veya daha çok ara reply, sonra Done olan tek reply
//
// Yazıya çevirme sesin tamamı gelmeden başlamaz; Ready'den önce kopan iş
// kesinlikle başlamamıştır.
//
// İstemcinin bağlantıyı kapatması işi iptal eder. İletilerin içeriği hiçbir yere
// yazılmaz, hata metnine konmaz.
package ipc

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"sync"
	"time"

	"echoink/internal/app"
)

// Protocol bağlantı sürümüdür. request, reply veya içlerindeki app türlerinin
// JSON biçimi değişince artırılır; farklı sürümler birbirine iş vermez.
const Protocol = 2

// Geçici kaynak sınırları; ölçüme dayanmaz.
const (
	maxConnections = 8
	maxHello       = 4 << 10
	maxRequest     = 1 << 20
	maxAudio       = 128 << 20 // yaklaşık 70 dakika
	maxReply       = 16 << 20
	// maxAudioTotal bütün bağlantıların sesinin toplamıdır; en büyük tek iş sığar.
	// Sunucu sesi 32 bit örnek olarak tuttuğundan bellek bunun iki katıdır.
	maxAudioTotal = maxAudio
)

// limits bekleme süreleridir; testler kısaltır.
type limits struct {
	connect time.Duration // dolu boruda sıra bekleme
	hello   time.Duration
	request time.Duration // istek iletisinin tamamı
	audio   time.Duration // ses iletisinin tamamı
	write   time.Duration // sunucunun bir yanıtı yazması
	beat    time.Duration // iş sürerken yaşam iletisi aralığı
	silence time.Duration // istemcinin iletisiz bekleyeceği en uzun süre
	linger  time.Duration // istemcinin son yanıtı okuması
}

var defaultLimits = limits{
	connect: 5 * time.Second, hello: 5 * time.Second, request: 10 * time.Second, audio: time.Minute,
	write: 5 * time.Second, beat: 5 * time.Second, silence: 30 * time.Second, linger: 2 * time.Second,
}

// Borudan yapılabilen işlerin tamamı.
const (
	opSpeak      = "speak"
	opTranscribe = "transcribe"
	opStatus     = "status"
)

// hello sürümü istekten önce bildirir; biçimi bütün sürümlerde aynı kalmalıdır.
type hello struct {
	Protocol int `json:"protocol"`
}

type request struct {
	Protocol int        `json:"protocol"`
	Op       string     `json:"op"`
	Speak    *speakArgs `json:"speak,omitempty"`
	// STT transcribe'da zorunludur; status'ta verilirse sesten önceki denetim yapılır.
	STT *sttArgs `json:"stt,omitempty"`
	// Audio transcribe'da gönderilecek sesin bayt sayısıdır.
	Audio int `json:"audio_bytes,omitempty"`
}

type speakArgs struct {
	Text     string        `json:"text"`
	Language string        `json:"language"`
	Voice    string        `json:"voice"`
	Device   string        `json:"device"`
	Output   string        `json:"output"` // tam yol
	Timeout  time.Duration `json:"timeout_ns"`
	Seed     *int64        `json:"seed"`
}

type sttArgs struct {
	Language  string        `json:"language"`
	Model     string        `json:"model"`
	Threads   int           `json:"threads"`
	Timeout   time.Duration `json:"timeout_ns"`
	NoWords   bool          `json:"no_words"`
	Translate bool          `json:"translate"`
}

// reply boşsa yalnız işin sürdüğünü bildirir.
type reply struct {
	Ready    bool           `json:"ready,omitempty"` // ses gönderilebilir
	Done     bool           `json:"done,omitempty"`
	Progress *app.Progress  `json:"progress,omitempty"`
	Speech   *app.TTSResult `json:"speech,omitempty"`
	Text     *app.STTResult `json:"text,omitempty"`
	Status   *Status        `json:"status,omitempty"`
	Error    *failure       `json:"error,omitempty"`
}

type failure struct {
	Kind    string `json:"kind"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Status açık uygulamanın motor durumudur.
type Status struct {
	Engines []app.EngineStatus `json:"engines"`
}

// drivePath yolun sürücü harfiyle başlayan tam bir dosya yolu olduğunu yalnız
// metne bakarak denetler. Ağ (\\sunucu), aygıt (\\.\, \\?\, \??\) ve NUL gibi ayrılmış
// adlar dışarıda kalır: uygulama başkasının verdiği ağ yoluna bağlanmamalıdır.
func drivePath(path string) bool {
	if len(path) < 4 || path[1] != ':' || path[2] != '\\' && path[2] != '/' {
		return false
	}
	letter := path[0] | 0x20
	return letter >= 'a' && letter <= 'z' && filepath.IsLocal(path[3:])
}

// budget bağlantıların ortak ses belleği payıdır.
type budget struct {
	mu    sync.Mutex
	free  int
	freed chan struct{} // give'de kapanır ve yenilenir
}

func newBudget(size int) *budget { return &budget{free: size, freed: make(chan struct{})} }

// take yer varsa n baytı ayırıp nil döner; yoksa yer açılınca kapanan kanalı verir.
func (b *budget) take(n int) <-chan struct{} {
	b.mu.Lock()
	defer b.mu.Unlock()
	if n > b.free {
		return b.freed
	}
	b.free -= n
	return nil
}

func (b *budget) give(n int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.free += n
	close(b.freed)
	b.freed = make(chan struct{})
}

var errTooLarge =errors.New("ileti boyut sınırını aşıyor")

// readFrame bir ileti okur. Bellek bildirilen boyuta göre değil gelen veriye göre
// ayrılır.
func readFrame(r io.Reader, limit int) ([]byte, error) {
	var head [4]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return nil, err
	}
	size := int64(binary.LittleEndian.Uint32(head[:]))
	if size > int64(limit) {
		return nil, errTooLarge
	}
	var b bytes.Buffer
	if _, err := b.ReadFrom(io.LimitReader(r, size)); err != nil {
		return nil, err
	}
	if int64(b.Len()) != size {
		return nil, io.ErrUnexpectedEOF
	}
	return b.Bytes(), nil
}

func writeFrame(w io.Writer, data []byte) error {
	if _, err := w.Write(binary.LittleEndian.AppendUint32(nil, uint32(len(data)))); err != nil {
		return err
	}
	_, err := w.Write(data)
	return err
}

func writeJSON(w io.Writer, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return writeFrame(w, data)
}
