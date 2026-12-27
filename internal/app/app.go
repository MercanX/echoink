// Package app, masaüstü ve CLI'nın ortak servisidir: ayarlar, konuşmadan yazıya,
// yazıdan sese, ses profilleri, iptal ve kapanış. Arayüz kodu motorlara doğrudan
// erişmez, bu paketi kullanır.
//
// Uzun süren çağrılar (Transcribe, Speak, Record, InstallModel, Engines, Models,
// PlayVoice, PlayFile) bitene kadar bekler; arayüz onları ayrı goroutine'de çağırır ve ctx ile iptal
// eder. Bütün metotlar aynı anda farklı goroutine'lerden çağrılabilir. Hataların
// türü core.KindOf, çeviri için kararlı kodu core.CodeOf ile okunur.
package app

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"echoink/internal/audio"
	"echoink/internal/config"
	"echoink/internal/core"
	"echoink/internal/stt"
	"echoink/internal/tts"
	"echoink/internal/voice"
)

// Settings kalıcı ayarlardır (config\settings.json).
type Settings = config.Settings

// Voice kayıtlı ses profilidir.
type Voice = voice.Profile

// NewVoice eklenecek profildir; Consent kullanıcının açık beyanıdır.
type NewVoice = voice.AddRequest

const (
	// ConsentStatement profil eklenirken kullanıcıya aynen gösterilecek beyandır.
	ConsentStatement = voice.ConsentStatement
	// BuiltinVoice, ayarda profil seçili olsa da motorun kendi sesini ister.
	BuiltinVoice = "-"
	// CPUWarning TTS aygıtı "cpu" iken üretimden önce gösterilecek uyarıdır.
	CPUWarning = "CPU ile ses üretimi çok yavaştır: ölçümde 37 saniyelik ses yaklaşık 10,5 dakika sürdü."
)

// STTRequest yazıya çevrilecek sestir. Boş alanlar ayarlardan alınır.
type STTRequest struct {
	Audio    audio.Clip // audio.ReadWAV veya audio.Record sonucu
	Language string     // "tr", "fr", "en", "de" veya "auto"
	Model    string
	Threads  int           // 0 ise ayar; ayar da 0 ise en çok 4
	Timeout  time.Duration // 0 ise 10 dakika
	NoWords  bool          // kelime listesini motora verme
	// Translate metni konuşma dilinde değil İngilizce ister.
	Translate bool
}

// STTResult transkript ve ölçülen süredir.
type STTResult struct {
	Transcript stt.Transcript
	Model      string
	Audio      time.Duration
	Elapsed    time.Duration
	Warnings   []string
	Notices    []core.Notice // Warnings'in kodlu hali
}

// Stage bir ses üretiminin aşamasıdır.
type Stage string

const (
	StageQueued     Stage = "queued"     // önceki üretim bekleniyor
	StageStarting   Stage = "starting"   // sıra geldi; model bellekteyse yükleme bildirilmez
	StageLoading    Stage = "loading"    // model yükleniyor; ölçümde 36-138 sn
	StageGenerating Stage = "generating" // Chunk/Chunks parçası üretiliyor
)

// Progress ses üretiminin ilerlemesidir.
type Progress struct {
	Stage  Stage
	Chunk  int
	Chunks int
}

// TTSRequest seslendirilecek metindir. Boş alanlar ayarlardan alınır.
type TTSRequest struct {
	Text     string
	Language string // "tr", "fr", "en" veya "de"; boşsa ayar, ayar "auto" ise profilin dili
	Voice    string // profil adı; boşsa ayar, BuiltinVoice ise motorun kendi sesi
	Device   string // "cuda" veya "cpu"; boşsa ayar
	Output   string // .wav dosyası; varsa başarıda üzerine yazılır
	Timeout  time.Duration
	Seed     *int64 // 0 ile tts.MaxSeed arası; nil ise motor seçer
	// Progress nil olabilir. Beklemeden dönmeli ve App metodu çağırmamalıdır.
	Progress func(Progress)
}

// TTSResult üretilen sestir.
type TTSResult struct {
	Output   string
	Device   string
	Voice    string // kullanılan profil; motorun kendi sesinde boş
	Language string
	Audio    time.Duration
	Elapsed  time.Duration // üretim; model yükleme ve sıra bekleme hariç
	Chunks   int
	Warnings []string
	Notices  []core.Notice // Warnings'in kodlu hali
}

// EngineStatus bir motorun durumudur.
type EngineStatus struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"` // "stt" veya "tts"
	Ready   bool   `json:"ready"`
	Version string `json:"version,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

// ModelStatus bir modelin kurulu olup olmadığıdır.
type ModelStatus struct {
	Name    string `json:"name"`
	Engine  string `json:"engine"`
	Ready   bool   `json:"ready"`
	Default bool   `json:"default"` // ayarda seçili STT modeli
	Detail  string `json:"detail,omitempty"`
	// Code hazır olmayan modelin kararlı nedenidir: core.CodeModelMissing,
	// core.CodeModelCorrupt veya başka nedenlerde hata türü ("not_ready").
	Code string `json:"code,omitempty"`
	// DownloadBytes model listesindeki indirme boyutudur; 0 ise bilinmiyor.
	DownloadBytes int64 `json:"download_bytes,omitempty"`
}

// App ortak servistir. Open ile açılır, Close ile kapatılır.
type App struct {
	home     string
	whisper  *stt.Whisper
	speech   *tts.Chatterbox
	config   config.Store
	voices   voice.Store
	settings sync.Mutex // ayar okuma ve değiştirme
	profiles sync.Mutex // profil ekleme, silme ve ad değiştirme; settings'ten önce alınır

	// ctx Close'da biter; begin ile başlayan bütün uzun işler ona bağlıdır.
	ctx    context.Context
	cancel context.CancelFunc
	life   sync.Mutex // closed ve work.Add
	closed bool
	work   sync.WaitGroup

	speakMu  sync.Mutex
	speaking map[*speaking]struct{} // kayıtlı profille süren veya bekleyen üretimler
	removing string                 // silinmekte olan profilin kimliği

	// STT işlemcide, TTS çoğunlukla ekran kartında çalışır; uzun bir ses üretimi
	// dikteyi bekletmesin diye kuyrukları ayrıdır.
	sttQueue, ttsQueue core.Queue

	// Testler mikrofonu açmasın diye alandır.
	devices    func() ([]audio.Device, error)
	recordFrom func(ctx context.Context, deviceID string, stop <-chan struct{}, maxDur time.Duration) (audio.Clip, error)
}

// Open standart veri klasörünü kullanır. Klasör oluşturmaz, motor başlatmaz.
func Open() (*App, error) {
	home, err := core.Home()
	if err != nil {
		return nil, err
	}
	return OpenAt(home)
}

// OpenAt verilen veri klasörünü kullanır. Çökmüş eski bir çalışmadan kalan geçici
// ses dosyalarını ve temp klasöründeki yarım yazımları siler.
func OpenAt(home string) (*App, error) {
	w, err := stt.NewWhisper(home)
	if err != nil {
		return nil, err
	}
	a := &App{
		home:     home,
		whisper:  w,
		speech:   tts.NewChatterbox(home),
		config:   config.Store{Dir: filepath.Join(home, "config")},
		voices:   voice.Store{Dir: filepath.Join(home, "voices")},
		speaking: map[*speaking]struct{}{},

		devices:    audio.Devices,
		recordFrom: audio.RecordFrom,
	}
	a.ctx, a.cancel = context.WithCancel(context.Background())
	a.whisper.CleanTemp()
	a.voices.CleanTemp()
	core.CleanTemp(home)
	return a, nil
}

// begin uzun bir işi başlatır: ctx App kapanınca da biter, Close end çağrılana
// kadar bekler. Kapanmış App'te iş başlamaz.
func (a *App) begin(ctx context.Context) (_ context.Context, end func(), err error) {
	a.life.Lock()
	defer a.life.Unlock()
	if a.closed {
		return nil, nil, core.Errorf(core.KindCanceled, "uygulama kapandı")
	}
	a.work.Add(1)
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(a.ctx, cancel)
	return ctx, func() { stop(); cancel(); a.work.Done() }, nil
}

// Close süren ve bekleyen işleri (çalan ses ve durum denetimleri dahil) iptal
// eder, motor süreçlerini kapatır ve bitmelerini bekler. Sonrasında uzun süren
// çağrılar KindCanceled döner. Yeniden çağrılabilir.
func (a *App) Close() error {
	a.life.Lock()
	a.closed = true
	a.life.Unlock()
	a.cancel()
	a.work.Wait()
	var wg sync.WaitGroup
	for _, q := range []*core.Queue{&a.sttQueue, &a.ttsQueue} {
		wg.Add(1)
		go func() { defer wg.Done(); q.Close() }()
	}
	wg.Wait()
	return a.speech.Close()
}

// Home veri klasörüdür.
func (a *App) Home() string { return a.home }

// SpeechInstalled seslendirme motorunun ve modelinin bütün dosyaları yerinde mi
// söyler; motoru açmaz.
func (a *App) SpeechInstalled() bool { return a.speech.CheckFiles() == nil }

// Settings kayıtlı ayarları, dosya yoksa varsayılanları döndürür.
func (a *App) Settings() (Settings, error) {
	a.settings.Lock()
	defer a.settings.Unlock()
	return a.config.Load()
}

// SaveSettings bütün ayarları denetler ve kaydeder. TTS aygıtı değiştiyse
// sonraki ses üretimi modeli yeni aygıta yükler. Bozuk ayar dosyasını ezmez, hata
// döner (bkz. ResetSettings). Yalnız bazı alanlar değişecekse UpdateSettings
// kullanılır; yoksa arada yapılan başka değişiklik ezilir.
func (a *App) SaveSettings(s Settings) error {
	_, err := a.UpdateSettings(func(v *Settings) { *v = s })
	return err
}

// UpdateSettings güncel ayarları fn ile değiştirir, denetler ve kaydeder; araya
// başka bir değişiklik giremez, başka süreçteki de. fn birden çok kez
// çağrılabilir; yalnız verilen ayarı değiştirmeli ve App metodu çağırmamalıdır.
func (a *App) UpdateSettings(fn func(*Settings)) (Settings, error) {
	a.settings.Lock()
	defer a.settings.Unlock()
	return a.config.Update(func(s *Settings) error {
		old := *s
		fn(s)
		if err := a.checkHardware(old, *s); err != nil {
			return err
		}
		return a.checkSettings(*s)
	})
}

// checkHardware yalnız değişen değerleri denetler: mikrofonu çıkarılmış veya
// ayarı başka bilgisayardan gelmiş kullanıcı öbür ayarlarını değiştirebilsin.
func (a *App) checkHardware(old, s Settings) error {
	if s.STTThreads != old.STTThreads && s.STTThreads > runtime.NumCPU() {
		return core.CodedErrorf(core.CodeThreadsInvalid, core.KindUsage, "iş parçacığı sayısı en çok %d olabilir", runtime.NumCPU())
	}
	if s.Microphone == old.Microphone || s.Microphone == "" {
		return nil
	}
	list, err := a.devices()
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(list, func(d audio.Device) bool { return d.ID == s.Microphone }) {
		return core.CodedErrorf(core.CodeMicrophoneNotFound, core.KindDevice, "seçilen mikrofon takılı değil")
	}
	return nil
}

// ResetSettings ayarları varsayılana döndürür; bozuk dosyayı onarmanın yoludur ve
// yalnız kullanıcı açıkça isteyince çağrılır. Eski dosya backup yoluna taşınır;
// dosya yoksa backup boştur. Kelime listesine ve profillere dokunmaz.
func (a *App) ResetSettings() (s Settings, backup string, err error) {
	a.settings.Lock()
	defer a.settings.Unlock()
	return a.config.Reset()
}

func (a *App) checkSettings(s Settings) error {
	if !slices.ContainsFunc(a.whisper.Manifest.Models.Files, func(m stt.Model) bool { return m.Name == s.STTModel }) {
		return core.CodedErrorf(core.CodeModelUnknown, core.KindUsage, "bilinmeyen STT modeli %q", s.STTModel)
	}
	if s.Voice != "" {
		if _, err := a.voices.Get(s.Voice); err != nil {
			return err
		}
	}
	return nil
}

// Words teknik kelime listesidir; motora ipucu olarak verilir.
func (a *App) Words() ([]string, error) { return a.config.Words() }

// SaveWords kelime listesini değiştirir; dosyadaki açıklama satırları silinir.
func (a *App) SaveWords(words []string) error { return a.config.SaveWords(words) }

// WordsFile kullanıcının düzenleyebileceği kelime dosyasının yoludur; dosya
// henüz oluşturulmamış olabilir.
func (a *App) WordsFile() string { return a.config.WordsFile() }

// CheckSTT dil, model, motor ve kelime listesini denetler; req.Audio'ya bakmaz.
// Kullanıcı boşuna konuşmasın diye kayıttan önce çağrılır.
func (a *App) CheckSTT(ctx context.Context, req STTRequest) error {
	ctx, end, err := a.begin(ctx)
	if err != nil {
		return err
	}
	defer end()
	r, _, err := a.sttRequest(req)
	if err != nil {
		return err
	}
	if !slices.Contains(stt.Languages, r.Language) {
		return core.Errorf(core.KindUsage, "desteklenmeyen dil %q; seçenekler: %s", r.Language, strings.Join(stt.Languages, ", "))
	}
	if h := a.whisper.Health(ctx); !h.Ready && ctx.Err() == nil {
		return core.Errorf(core.KindNotReady, "whisper.cpp hazır değil: %s", h.Detail)
	}
	return a.whisper.Load(ctx, r.Model)
}

// Transcribe sesi yazıya çevirir. Mikrofonu açmaz.
func (a *App) Transcribe(ctx context.Context, req STTRequest) (*STTResult, error) {
	ctx, end, err := a.begin(ctx)
	if err != nil {
		return nil, err
	}
	defer end()
	r, out, err := a.sttRequest(req)
	if err != nil {
		return nil, err
	}
	job, err := a.sttQueue.Submit(ctx, "stt", 0, func(ctx context.Context) error {
		res, err := a.whisper.Transcribe(ctx, r)
		if err == nil {
			out.Transcript, out.Elapsed = res.Transcript, res.Total
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	if err := job.Wait(); err != nil {
		return nil, err
	}
	return out, nil
}

// sttRequest boş alanları ayarlardan doldurur.
func (a *App) sttRequest(req STTRequest) (stt.Request, *STTResult, error) {
	s, err := a.Settings()
	if err != nil {
		return stt.Request{}, nil, err
	}
	out := &STTResult{Model: orDefault(req.Model, s.STTModel), Audio: req.Audio.Duration(), Warnings: []string{}, Notices: []core.Notice{}}
	r := stt.Request{
		Audio: req.Audio, Model: out.Model, Language: orDefault(req.Language, s.Language),
		Threads: req.Threads, Runs: 1, Timeout: req.Timeout, Translate: req.Translate,
	}
	if r.Threads == 0 {
		if r.Threads = s.STTThreads; r.Threads == 0 {
			r.Threads = 4
		}
		r.Threads = min(r.Threads, runtime.NumCPU())
	}
	if r.Timeout == 0 {
		r.Timeout = 10 * time.Minute
	}
	if !req.NoWords {
		words, err := a.Words()
		if err != nil {
			return r, nil, err
		}
		var unsupported, overflow []string
		r.Prompt, unsupported, overflow = stt.WordPrompt(words)
		out.Notices = append(out.Notices, stt.WordNotices(unsupported, overflow)...)
		out.Warnings = messages(out.Notices)
	}
	return r, out, nil
}

// Speak metni WAV dosyasına seslendirir. Model bir kez yüklenir ve App kapanana,
// aygıt değişene veya UnloadSpeech çağrılana kadar bellekte kalır. "cuda"
// kullanılamıyorsa hata döner; CPU'ya kendiliğinden geçilmez. Üretim bitmeden
// profil silinir, UnloadSpeech veya Close çağrılırsa KindCanceled döner.
func (a *App) Speak(ctx context.Context, req TTSRequest) (_ *TTSResult, failure error) {
	ctx, end, err := a.begin(ctx)
	if err != nil {
		return nil, err
	}
	defer end()
	s, err := a.Settings()
	if err != nil {
		return nil, err
	}
	out := &TTSResult{Device: orDefault(req.Device, s.TTSDevice), Warnings: []string{}, Notices: []core.Notice{}}
	r := tts.Request{Text: req.Text, Device: out.Device, Timeout: req.Timeout, Seed: req.Seed}
	if out.Device == tts.DeviceCPU {
		out.Notices = append(out.Notices, core.Notice{Code: NoticeCPUSlow, Message: CPUWarning})
		out.Warnings = messages(out.Notices)
	}
	r.Language = orDefault(req.Language, s.Language)
	if name := orDefault(req.Voice, s.Voice); name != "" && name != BuiltinVoice {
		p, err := a.voices.Get(name)
		if err != nil {
			return nil, err
		}
		// Örnekten önce kaydedilir: bu noktadan sonraki silme üretimi keser,
		// önceki silmede örnek bulunamaz.
		tracked, finish, err := a.track(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		ctx = tracked
		defer func() { failure = finish(failure, r.Output) }()
		if r.VoiceRef, err = a.voices.Sample(p); err != nil {
			return nil, err
		}
		out.Voice = p.Name
		if r.Language == "auto" {
			r.Language = p.Language
		}
	}
	if r.Language == "auto" {
		return nil, core.Errorf(core.KindUsage, "ses üretimi için dil seçin: %s", strings.Join(tts.Languages, ", "))
	}
	out.Language = r.Language
	if req.Output == "" {
		return nil, core.Errorf(core.KindUsage, "çıktı dosyası verilmedi")
	}
	if r.Output, err = filepath.Abs(req.Output); err != nil {
		return nil, core.Errorf(core.KindInput, "çıktı yolu geçersiz: %w", err)
	}
	if err := r.Validate(); err != nil {
		return nil, err
	}
	report := req.Progress
	if report == nil {
		report = func(Progress) {}
	}
	r.Progress = func(chunk, chunks int) { report(Progress{StageGenerating, chunk, chunks}) }
	r.Loading = func() { report(Progress{Stage: StageLoading}) }

	report(Progress{Stage: StageQueued})
	job, err := a.ttsQueue.Submit(ctx, "tts", 0, func(ctx context.Context) error {
		report(Progress{Stage: StageStarting})
		res, err := a.speech.Synthesize(ctx, r) // gerekiyorsa modeli de yükler
		if err == nil {
			out.Output, out.Audio, out.Elapsed, out.Chunks = res.Output, res.AudioDuration, res.Elapsed, res.Chunks
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	if err := job.Wait(); err != nil {
		return nil, err
	}
	return out, nil
}

// speaking bir profili kullanan üretimdir.
type speaking struct {
	voice   string // profil kimliği
	cancel  context.CancelFunc
	done    chan struct{}
	removed bool // profil üretim bitmeden silindi
}

// track üretimi profile bağlar. finish üretimin sonunda çağrılır: profil arada
// silindiyse tamamlanan çıktıyı da siler ve iptal hatası verir.
func (a *App) track(ctx context.Context, id string) (_ context.Context, finish func(err error, output string) error, err error) {
	a.speakMu.Lock()
	defer a.speakMu.Unlock()
	if a.removing == id {
		return nil, nil, core.Errorf(core.KindInput, "ses profili siliniyor")
	}
	ctx, cancel := context.WithCancel(ctx)
	job := &speaking{voice: id, cancel: cancel, done: make(chan struct{})}
	a.speaking[job] = struct{}{}
	return ctx, func(err error, output string) error {
		cancel()
		a.speakMu.Lock()
		delete(a.speaking, job)
		removed := job.removed
		a.speakMu.Unlock()
		if removed {
			if err == nil {
				_ = os.Remove(output)
			}
			err = core.Errorf(core.KindCanceled, "ses profili silindiği için üretim iptal edildi")
		}
		close(job.done)
		return err
	}, nil
}

// stopVoice profili kullanan üretimleri keser, bitmelerini bekler ve release
// çağrılana kadar yenilerini engeller. a.profiles kilidiyle çağrılır.
func (a *App) stopVoice(id string) (release func()) {
	a.speakMu.Lock()
	a.removing = id
	var jobs []*speaking
	for job := range a.speaking {
		if job.voice == id {
			job.removed = true
			job.cancel()
			jobs = append(jobs, job)
		}
	}
	a.speakMu.Unlock()
	for _, job := range jobs {
		<-job.done
	}
	return func() {
		a.speakMu.Lock()
		a.removing = ""
		a.speakMu.Unlock()
	}
}

// UnloadSpeech süren ses üretimini keser (o Speak KindCanceled döner) ve TTS
// sürecini kapatıp belleği boşaltır; sonraki Speak modeli yeniden yükler.
func (a *App) UnloadSpeech() error { return a.speech.Close() }

// Engines motorların durumunu denetler; TTS denetimi modeli yüklemez, bu yüzden
// ekran kartının kullanılabildiğini göstermez.
func (a *App) Engines(ctx context.Context) ([]EngineStatus, error) {
	ctx, end, err := a.begin(ctx)
	if err != nil {
		return nil, err
	}
	defer end()
	w, c := a.whisper.Health(ctx), a.speech.Health(ctx)
	if ctx.Err() != nil {
		return nil, core.ContextError(ctx)
	}
	return []EngineStatus{
		{"whisper.cpp", "stt", w.Ready, w.Version, w.Detail},
		{"chatterbox", "tts", c.Ready, c.Version, c.Detail},
	}, nil
}

// Models modelleri denetler. STT modellerinin özeti hesaplanır, bu birkaç saniye
// sürebilir; TTS modelinin burada yalnız dosya boyutlarına bakılır.
func (a *App) Models(ctx context.Context) ([]ModelStatus, error) {
	ctx, end, err := a.begin(ctx)
	if err != nil {
		return nil, err
	}
	defer end()
	s, err := a.Settings()
	if err != nil {
		return nil, err
	}
	list := []ModelStatus{}
	add := func(m ModelStatus, err error) {
		if m.Ready = err == nil; err != nil {
			m.Detail, m.Code = err.Error(), core.CodeOf(err)
		}
		list = append(list, m)
	}
	// STT listesinde boyut yok; DownloadBytes bu modellerde bilinmiyor kalır.
	for _, m := range a.whisper.Manifest.Models.Files {
		err := a.whisper.Load(ctx, m.Name)
		add(ModelStatus{Name: m.Name, Engine: "whisper.cpp", Default: m.Name == s.STTModel}, err)
	}
	add(ModelStatus{Name: "chatterbox-multilingual", Engine: "chatterbox", DownloadBytes: a.speech.DownloadBytes()}, a.speech.CheckModel())
	if ctx.Err() != nil {
		return nil, core.ContextError(ctx)
	}
	return list, nil
}

// Voices profilleri ada göre sıralı döndürür. Problem alanı dolu profil bozuktur;
// kullanılamaz ama Name ile silinebilir.
func (a *App) Voices() ([]Voice, error) { return a.voices.List() }

// AddVoice örneği veri klasörüne kopyalar. Consent doğru değilse eklemez.
func (a *App) AddVoice(v NewVoice) (Voice, error) {
	a.profiles.Lock()
	defer a.profiles.Unlock()
	return a.voices.Add(v)
}

// RenameVoice, RenameVoiceWithWarnings gibidir ama uyarıları vermez.
func (a *App) RenameVoice(from, to string) (Voice, error) {
	p, _, err := a.RenameVoiceWithWarnings(from, to)
	return p, err
}

// RenameVoiceWithWarnings, RenameVoiceNotices gibidir ama uyarıların yalnız
// metnini verir.
func (a *App) RenameVoiceWithWarnings(from, to string) (Voice, []string, error) {
	p, notices, err := a.RenameVoiceNotices(from, to)
	if err != nil {
		return p, nil, err
	}
	return p, messages(notices), nil
}

// RenameVoiceNotices profili yeniden adlandırır; ayarda seçiliyse ayarı da
// günceller. Ad değişti ama ayar güncellenemediyse hata değil uyarı döner.
func (a *App) RenameVoiceNotices(from, to string) (Voice, []core.Notice, error) {
	a.profiles.Lock()
	defer a.profiles.Unlock()
	p, err := a.voices.Rename(from, to)
	if err != nil {
		return p, nil, err
	}
	return p, a.replaceVoice(from, p.Name), nil
}

// RemoveVoice, RemoveVoiceWithWarnings gibidir ama uyarıları vermez.
func (a *App) RemoveVoice(name string) error {
	_, err := a.RemoveVoiceWithWarnings(name)
	return err
}

// RemoveVoiceWithWarnings, RemoveVoiceNotices gibidir ama uyarıların yalnız
// metnini verir.
func (a *App) RemoveVoiceWithWarnings(name string) ([]string, error) {
	notices, err := a.RemoveVoiceNotices(name)
	if err != nil {
		return nil, err
	}
	return messages(notices), nil
}

// RemoveVoiceNotices profili ve ses örneğini kalıcı olarak siler; ayarda
// seçiliyse motorun kendi sesine dönülür. Önce bu App'te profili kullanan
// üretimleri keser ve bitmelerini bekler. Daha önce tamamlanmış ses dosyalarına
// dokunmaz. Profil silindi ama ayar güncellenemediyse hata değil uyarı döner.
func (a *App) RemoveVoiceNotices(name string) ([]core.Notice, error) {
	a.profiles.Lock()
	defer a.profiles.Unlock()
	p, err := a.voices.Find(name)
	if err != nil {
		return nil, err
	}
	defer a.stopVoice(p.ID)()
	if err := a.voices.Remove(name); err != nil {
		return nil, err
	}
	return a.replaceVoice(name, ""), nil
}

// replaceVoice ayarda from seçiliyse to yapar. Profil işlemi bu sırada zaten
// yapılmıştır; bu yüzden sorun uyarı olarak döner. Uyarı yoksa liste boştur.
func (a *App) replaceVoice(from, to string) []core.Notice {
	a.settings.Lock()
	defer a.settings.Unlock()
	s, err := a.config.Load()
	if err == nil && strings.EqualFold(s.Voice, from) {
		_, err = a.config.Update(func(s *Settings) error {
			if strings.EqualFold(s.Voice, from) {
				s.Voice = to
			}
			return nil
		})
	}
	if err != nil {
		return []core.Notice{{Code: NoticeVoiceNotUpdated, Message: "profil işlemi yapıldı ama ayardaki profil seçimi güncellenemedi: " + err.Error()}}
	}
	return []core.Notice{}
}

// PlayVoice profilin örneğini çalar; ctx iptali sesi keser.
func (a *App) PlayVoice(ctx context.Context, name string) error {
	ctx, end, err := a.begin(ctx)
	if err != nil {
		return err
	}
	defer end()
	p, err := a.voices.Get(name)
	if err != nil {
		return err
	}
	path, err := a.voices.Sample(p)
	if err != nil {
		return err
	}
	return audio.Play(ctx, path)
}

// PlayFile bir WAV dosyasını, ör. üretilen sesi çalar.
func (a *App) PlayFile(ctx context.Context, path string) error {
	ctx, end, err := a.begin(ctx)
	if err != nil {
		return err
	}
	defer end()
	return audio.Play(ctx, path)
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}
