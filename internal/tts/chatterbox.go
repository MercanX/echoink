package tts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"echoink/internal/core"
)

const protocolVersion = 1

// Chatterbox, Python worker'ını ayrı süreçte çalıştırır ve model bellekte
// kalsın diye açık tutar. Worker çökerse sonraki istek onu yeniden başlatır.
// Protokol: workers/chatterbox/README.md. Alanlar ilk çağrıdan sonra değişmez.
type Chatterbox struct {
	Python string // çalıştırıcı
	Worker string // worker.py; boşsa bulunamadı
	Models string // <Models>\<revision> model klasörüdür

	StartTimeout time.Duration
	LoadTimeout  time.Duration // ölçümde yükleme 36-138 sn sürdü
	CancelGrace  time.Duration // bu sürede iptale uymayan worker sonlandırılır

	turn   chan struct{} // tek seferde bir işlem
	mu     sync.Mutex    // op, w ve device
	op     *operation    // sırayı tutan işlem
	w      *worker
	device string // yüklü aygıt; model yüklü değilse boş
}

// operation süren işlemdir; Close onu worker henüz başlamamışken de kesebilir.
type operation struct {
	cancel context.CancelFunc
	done   chan struct{}
}

var _ Engine = (*Chatterbox)(nil)

// NewChatterbox çalışma verisi kökündeki standart klasörleri kullanır.
func NewChatterbox(home string) *Chatterbox {
	return &Chatterbox{
		Python:       filepath.Join(home, "runtimes", "chatterbox", "python", "python.exe"),
		Worker:       findWorker(),
		Models:       filepath.Join(home, "models", "chatterbox"),
		StartTimeout: time.Minute,
		LoadTimeout:  5 * time.Minute,
		CancelGrace:  10 * time.Second,
		turn:         make(chan struct{}, 1),
	}
}

// findWorker betiği programın yanında ve bir üst klasörde (depoda bin\) arar.
// Geçerli klasöre bakılmaz; başka bir yerdeki betik yanlışlıkla çalışmasın.
func findWorker() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	dir := filepath.Dir(exe)
	for _, d := range []string{dir, filepath.Dir(dir)} {
		p := filepath.Join(d, "workers", "chatterbox", "worker.py")
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

type workerManifest struct {
	Version  string `json:"engine_version"`
	Revision string `json:"revision"`
	Files    []struct {
		Name string `json:"name"`
		Size int64  `json:"size"`
	} `json:"files"`
}

func (c *Chatterbox) manifest() (workerManifest, error) {
	var m workerManifest
	if c.Worker == "" {
		return m, core.Errorf(core.KindNotReady, `Chatterbox worker'ı bulunamadı; programın yanında veya bir üst klasöründe workers\chatterbox olmalı`)
	}
	data, err := os.ReadFile(filepath.Join(filepath.Dir(c.Worker), "model.json"))
	if err == nil {
		err = json.Unmarshal(data, &m)
	}
	if err == nil && (m.Revision == "" || !filepath.IsLocal(m.Revision)) {
		err = errors.New("revision geçersiz")
	}
	if err != nil {
		return m, core.Errorf(core.KindNotReady, "Chatterbox model listesi okunamadı: %w", err)
	}
	return m, nil
}

// CheckFiles çalıştırıcının ve model dosyalarının yerinde ve doğru boyutta
// olduğunu denetler. Özetleri worker her yüklemede doğrular.
func (c *Chatterbox) CheckFiles() error {
	_, err := c.checkFiles()
	return err
}

// CheckModel, CheckFiles ile aynı denetimi yapar; ayrıca eksik model dosyasını
// core.CodeModelMissing, boyutu tutmayanı core.CodeModelCorrupt koduyla bildirir.
// Üretim hataları bu kodları taşımaz: arayüz onları STT modeli diye açıklıyor.
func (c *Chatterbox) CheckModel() error {
	code, err := c.checkFiles()
	if code != "" {
		return core.CodedErrorf(code, core.KindNotReady, "%w", err)
	}
	return err
}

// DownloadBytes model dosyalarının listedeki toplam boyutudur; Python ortamını
// içermez. Liste okunamıyorsa veya bir boyut eksikse 0, yani bilinmiyor.
func (c *Chatterbox) DownloadBytes() int64 {
	m, err := c.manifest()
	if err != nil {
		return 0
	}
	var total int64
	for _, f := range m.Files {
		if f.Size <= 0 {
			return 0
		}
		total += f.Size
	}
	return total
}

// checkFiles hata model dosyasındaysa kararlı kodunu da döndürür.
func (c *Chatterbox) checkFiles() (code string, err error) {
	m, err := c.manifest()
	if err != nil {
		return "", err
	}
	for _, p := range []string{c.Python, filepath.Join(filepath.Dir(filepath.Dir(c.Python)), "site-packages")} {
		if _, err := os.Stat(p); err != nil {
			return "", core.Errorf(core.KindNotReady, "Chatterbox kurulu değil: %s", p)
		}
	}
	for _, f := range m.Files {
		p := filepath.Join(c.Models, m.Revision, f.Name)
		st, err := os.Stat(p)
		if errors.Is(err, os.ErrNotExist) {
			return core.CodeModelMissing, core.Errorf(core.KindNotReady, "Chatterbox model dosyası yok: %s", p)
		}
		if err != nil {
			return "", core.Errorf(core.KindNotReady, "Chatterbox model dosyasına erişilemedi: %w", err)
		}
		if st.Size() != f.Size {
			return core.CodeModelCorrupt, core.Errorf(core.KindNotReady, "Chatterbox model dosyası yarım veya farklı sürüm: %s", p)
		}
	}
	return "", nil
}

// Health dosyaları denetler ve worker'ın açılıp yanıt verdiğini dener. Modeli
// yüklemez; CUDA'nın çalıştığını göstermez. Motor o sırada iş yapıyorsa
// beklemeden dosya denetimiyle yetinir.
func (c *Chatterbox) Health(ctx context.Context) Health {
	m, err := c.manifest()
	h := Health{Version: m.Version}
	if err == nil {
		err = c.CheckFiles()
	}
	if err == nil {
		select {
		case c.turn <- struct{}{}:
			ctx, end := c.begin(ctx)
			err = c.ping(ctx)
			end()
		default:
			h.Detail = "motor şu anda çalışıyor"
		}
	}
	if err != nil {
		h.Detail = err.Error()
		return h
	}
	h.Ready = true
	return h
}

// ping worker'a sağlık sorgusu gönderir. Çağıranın iptali worker'ı ve yüklü
// modeli bırakır; yalnız kendi süresi içinde yanıt vermeyen worker sonlandırılır.
func (c *Chatterbox) ping(ctx context.Context) error {
	w, err := c.start(ctx)
	if err != nil {
		return err
	}
	limit, stop := context.WithTimeout(ctx, c.StartTimeout)
	defer stop()
	data, err := w.call(limit, map[string]any{"op": "health"}, nil, leaveRunning)
	if err != nil {
		if limit.Err() != nil && ctx.Err() == nil {
			w.proc.Kill()
			<-w.proc.Done()
		}
		return err
	}
	var r struct {
		Ready  bool   `json:"ready"`
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return core.Errorf(core.KindEngine, "Chatterbox yanıtı okunamadı: %w", err)
	}
	if !r.Ready {
		return core.Errorf(core.KindNotReady, "Chatterbox hazır değil: %s", r.Detail)
	}
	return nil
}

func (c *Chatterbox) acquire(ctx context.Context) error {
	if ctx.Err() != nil {
		return core.ContextError(ctx)
	}
	select {
	case c.turn <- struct{}{}:
		return nil
	case <-ctx.Done():
		return core.ContextError(ctx)
	}
}

// begin sırayı almış işlemi Close'un kesebilmesi için kaydeder; end sırayı bırakır.
func (c *Chatterbox) begin(ctx context.Context) (_ context.Context, end func()) {
	ctx, cancel := context.WithCancel(ctx)
	op := &operation{cancel: cancel, done: make(chan struct{})}
	c.mu.Lock()
	c.op = op
	c.mu.Unlock()
	return ctx, func() {
		cancel()
		c.mu.Lock()
		c.op = nil
		c.mu.Unlock()
		<-c.turn
		close(op.done)
	}
}

// Load modeli yükler. Worker yüklemeyi iptal edemediği için iptal ve zaman
// aşımında süreç sonlandırılır.
func (c *Chatterbox) Load(ctx context.Context, device string) error {
	if err := c.acquire(ctx); err != nil {
		return err
	}
	ctx, end := c.begin(ctx)
	defer end()
	_, err := c.load(ctx, device, nil)
	return err
}

// load gerekiyorsa worker'ı başlatıp modeli yükler. loading yalnız gerçekten
// yükleme yapılacaksa, worker'ın açılışından önce çağrılır; nil olabilir.
func (c *Chatterbox) load(ctx context.Context, device string, loading func()) (*worker, error) {
	if err := checkDevice(device); err != nil {
		return nil, err
	}
	announce := func() {
		if loading != nil {
			loading()
			loading = nil
		}
	}
	c.mu.Lock()
	w, loaded := c.w, c.device
	c.mu.Unlock()
	if w == nil || w.exited() || loaded != device {
		announce()
	}
	if w != nil && loaded != "" && loaded != device {
		c.stop(w) // worker aygıtı ancak yeniden başlatılınca değiştirir
	}
	w, err := c.start(ctx)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	ready := c.w == w && c.device == device
	c.mu.Unlock()
	if ready {
		return w, nil
	}
	announce() // worker yukarıdaki denetimden sonra kapandıysa
	ctx, stop := context.WithTimeout(ctx, c.LoadTimeout)
	defer stop()
	if _, err := w.call(ctx, map[string]any{"op": "load", "device": device}, nil, 0); err != nil {
		if core.KindOf(err) == core.KindNotReady && device == DeviceCUDA {
			err = core.Errorf(core.KindNotReady, "%w. CPU yalnız açıkça seçilirse kullanılır ve çok yavaştır", err)
		}
		return nil, err
	}
	c.mu.Lock()
	if c.w == w {
		c.device = device
	}
	c.mu.Unlock()
	return w, nil
}

// Synthesize sesi üretir. İptalde önce worker'dan durması istenir; uymazsa süreç
// sonlandırılır ve yarım dosya silinir.
func (c *Chatterbox) Synthesize(ctx context.Context, req Request) (*Result, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	if err := c.acquire(ctx); err != nil {
		return nil, err
	}
	ctx, end := c.begin(ctx)
	defer end()
	w, err := c.load(ctx, req.Device, req.Loading)
	if err != nil {
		return nil, err
	}
	timeout := req.Timeout
	if timeout == 0 {
		timeout = DefaultTimeout(req.Device)
	}
	ctx, stop := context.WithTimeout(ctx, timeout)
	defer stop()
	msg := map[string]any{
		"op": "synthesize", "text": req.Text, "language": req.Language,
		"output": req.Output, "voice_ref": req.VoiceRef,
	}
	if req.Seed != nil {
		msg["seed"] = *req.Seed
	}
	data, err := w.call(ctx, msg, req.Progress, c.CancelGrace)
	if err != nil {
		if w.exited() {
			_ = os.Remove(req.Output + ".partial")
		}
		return nil, err
	}
	var r struct {
		Chunks     int     `json:"chunks"`
		Elapsed    float64 `json:"elapsed_seconds"`
		Audio      float64 `json:"audio_seconds"`
		SampleRate int     `json:"sample_rate"`
		VRAM       float64 `json:"vram_peak_allocated_mb"`
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, core.Errorf(core.KindEngine, "Chatterbox yanıtı okunamadı: %w", err)
	}
	if st, err := os.Stat(req.Output); err != nil || st.Size() == 0 {
		return nil, core.Errorf(core.KindEngine, "Chatterbox başarı bildirdi ama çıktı dosyası yok: %s", req.Output)
	}
	return &Result{
		Output: req.Output, Chunks: r.Chunks, SampleRate: r.SampleRate, VRAMPeakMB: r.VRAM,
		AudioDuration: seconds(r.Audio), Elapsed: seconds(r.Elapsed),
	}, nil
}

// DefaultTimeout tek üretimin geçici zaman aşımıdır; Lab sonrası belirlenir.
func DefaultTimeout(device string) time.Duration {
	if device == DeviceCPU {
		return 3 * time.Hour
	}
	return 30 * time.Minute
}

func seconds(v float64) time.Duration { return time.Duration(v * float64(time.Second)) }

// Close süren işi keser, worker'ı kapatır ve işin bitmesini bekler; kesilen iş
// KindCanceled döner. Sonraki istek worker'ı yeniden başlatır.
func (c *Chatterbox) Close() error {
	c.mu.Lock()
	w, op := c.w, c.op
	if op != nil {
		op.cancel()
	}
	c.mu.Unlock()
	if w != nil {
		c.stop(w)
	}
	if op != nil {
		<-op.done
	}
	return nil
}

// stop worker'dan kapanmasını ister, uymazsa sonlandırır; süreç bitince döner.
func (c *Chatterbox) stop(w *worker) {
	w.send(map[string]any{"id": "shutdown", "op": "shutdown"})
	select {
	case <-w.proc.Done():
	case <-time.After(5 * time.Second):
		w.proc.Kill()
		<-w.proc.Done()
	}
	c.mu.Lock()
	if c.w == w {
		c.w, c.device = nil, ""
	}
	c.mu.Unlock()
}

// start çalışan worker'ı verir, yoksa başlatıp hazır olmasını bekler.
func (c *Chatterbox) start(ctx context.Context) (*worker, error) {
	c.mu.Lock()
	w := c.w
	c.mu.Unlock()
	if w != nil && !w.exited() {
		return w, nil
	}
	if ctx.Err() != nil {
		return nil, core.ContextError(ctx)
	}
	if err := c.CheckFiles(); err != nil {
		return nil, err
	}
	m, err := c.manifest()
	if err != nil {
		return nil, err
	}
	w = &worker{pending: map[string]*pending{}, out: make(chan []byte), ready: make(chan int, 1)}
	// -B: worker klasörüne derlenmiş dosya yazılmaz.
	w.proc, err = core.Start(core.Command{
		Path: c.Python,
		Args: []string{"-B", c.Worker, "--model-dir", filepath.Join(c.Models, m.Revision)},
		Dir:  filepath.Dir(c.Worker),
	}, w.line)
	if err != nil {
		return nil, err
	}
	go w.write()
	c.mu.Lock()
	c.w, c.device = w, ""
	c.mu.Unlock()

	ctx, stop := context.WithTimeout(ctx, c.StartTimeout)
	defer stop()
	select {
	case version := <-w.ready:
		if version == protocolVersion && ctx.Err() == nil {
			return w, nil
		}
		err = core.Errorf(core.KindNotReady, "Chatterbox worker'ı farklı protokol kullanıyor (%d, beklenen %d)", version, protocolVersion)
	case <-w.proc.Done():
		err = w.crashed()
	case <-ctx.Done():
	}
	if ctx.Err() != nil {
		err = core.ContextError(ctx)
	}
	w.proc.Kill()
	<-w.proc.Done()
	return nil, err
}

// worker çalışan süreç ve yanıt bekleyen isteklerdir.
type worker struct {
	proc  *core.Proc
	out   chan []byte
	ready chan int

	mu      sync.Mutex
	next    int
	pending map[string]*pending
}

type pending struct {
	reply    chan reply // tek yanıtlık tampon
	progress func(chunk, chunks int)
}

type reply struct {
	data []byte
	err  error
}

func (w *worker) exited() bool {
	select {
	case <-w.proc.Done():
		return true
	default:
		return false
	}
}

func (w *worker) crashed() error {
	return core.Errorf(core.KindEngine, "Chatterbox süreci beklenmedik kapandı (kod 0x%X); sonraki istek yeniden başlatır", uint32(w.proc.ExitCode()))
}

// write istekleri sırayla yazar. Ayrı goroutine'dir: worker stdin'i okumazsa
// yazma takılır, iptal ise beklememelidir. Süreç bitince sona erer.
func (w *worker) write() {
	for {
		select {
		case b := <-w.out:
			if _, err := w.proc.Write(b); err != nil {
				w.proc.Kill()
				return
			}
		case <-w.proc.Done():
			return
		}
	}
}

func (w *worker) send(msg map[string]any) {
	b, err := json.Marshal(msg)
	if err != nil {
		panic(fmt.Sprintf("chatterbox isteği: %v", err)) // yalnız metin ve sayı içerir
	}
	timeout := time.NewTimer(5 * time.Second)
	defer timeout.Stop()
	select {
	case w.out <- append(b, '\n'):
	case <-w.proc.Done():
	case <-timeout.C: // önceki yazma takılı; çağıran süre dolunca süreci sonlandırır
	}
}

// line worker'ın bir satırını işler. Tanınmayan satır yok sayılır.
func (w *worker) line(b []byte) {
	var m struct {
		Event    string `json:"event"`
		Protocol int    `json:"protocol"`
		ID       string `json:"id"`
		OK       bool   `json:"ok"`
		Chunk    int    `json:"chunk"`
		Chunks   int    `json:"chunks"`
		Error    struct {
			Kind    core.Kind `json:"kind"`
			Message string    `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(b, &m) != nil {
		return
	}
	if m.Event == "ready" {
		select {
		case w.ready <- m.Protocol:
		default:
		}
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock() // call döndükten sonra ilerleme bildirilmesin
	p := w.pending[m.ID]
	switch {
	case p == nil:
	case m.Event == "progress":
		if p.progress != nil {
			p.progress(m.Chunk, m.Chunks)
		}
	case m.Event != "":
	default:
		delete(w.pending, m.ID)
		r := reply{data: append([]byte(nil), b...)}
		if !m.OK {
			r = reply{err: core.Errorf(knownKind(m.Error.Kind), "%s", m.Error.Message)}
		}
		p.reply <- r
	}
}

func knownKind(k core.Kind) core.Kind {
	switch k {
	case core.KindUsage, core.KindInput, core.KindNotReady, core.KindEngine, core.KindCanceled:
		return k
	}
	return core.KindEngine
}

// leaveRunning, ctx bitince worker'ın çalışır bırakılmasını isteyen grace değeridir.
const leaveRunning time.Duration = -1

// call isteği gönderir ve yanıtını bekler. ctx biterse grace süresince worker'ın
// durması beklenir; grace 0 ise veya süre dolarsa süreç sonlandırılır.
// leaveRunning verilirse beklenmez ve geç gelen yanıt yok sayılır.
func (w *worker) call(ctx context.Context, msg map[string]any, progress func(int, int), grace time.Duration) ([]byte, error) {
	p := &pending{reply: make(chan reply, 1), progress: progress}
	w.mu.Lock()
	w.next++
	id := "r" + strconv.Itoa(w.next)
	w.pending[id] = p
	w.mu.Unlock()
	defer func() {
		w.mu.Lock()
		delete(w.pending, id)
		w.mu.Unlock()
	}()
	msg["id"] = id
	w.send(msg)

	// İptalden sonra gelen hata iptalin sonucudur; motor hatası diye bildirilmez.
	result := func(r reply) ([]byte, error) {
		if r.err != nil && ctx.Err() != nil {
			return nil, core.ContextError(ctx)
		}
		return r.data, r.err
	}
	select {
	case r := <-p.reply:
		return result(r)
	case <-w.proc.Done():
		select {
		case r := <-p.reply: // yanıt verip kapandı
			return result(r)
		default:
			return result(reply{err: w.crashed()})
		}
	case <-ctx.Done():
	}
	if grace == leaveRunning {
		return nil, core.ContextError(ctx)
	}
	if grace > 0 {
		w.send(map[string]any{"id": id + "-cancel", "op": "cancel", "target": id})
		limit := time.NewTimer(grace)
		defer limit.Stop()
		select {
		case r := <-p.reply:
			if r.err == nil {
				return r.data, nil // iptalden önce bitti; dosya tamdır
			}
			return nil, core.ContextError(ctx)
		case <-w.proc.Done():
			return nil, core.ContextError(ctx)
		case <-limit.C:
		}
	}
	w.proc.Kill()
	<-w.proc.Done()
	return nil, core.ContextError(ctx)
}
