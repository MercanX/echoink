// Package app, masaüstü ve CLI'nın ortak servisidir: ayarlar, konuşmadan yazıya,
// yazıdan sese, ses profilleri, iptal ve kapanış. Arayüz kodu motorlara doğrudan
// erişmez, bu paketi kullanır.
//
// Uzun süren çağrılar (Transcribe, Speak, Engines, Models, PlayVoice, PlayFile)
// bitene kadar bekler; arayüz onları ayrı goroutine'de çağırır ve ctx ile iptal
// eder. Bütün metotlar aynı anda farklı goroutine'lerden çağrılabilir. Hataların
// türü core.KindOf ile okunur.
package app

import (
	"context"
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
	Language string     // "tr", "fr", "en" veya "auto"
	Model    string
	Threads  int           // 0 ise en çok 4
	Timeout  time.Duration // 0 ise 10 dakika
	NoWords  bool          // kelime listesini motora verme
}

// STTResult transkript ve ölçülen süredir.
type STTResult struct {
	Transcript stt.Transcript
	Model      string
	Audio      time.Duration
	Elapsed    time.Duration
	Warnings   []string
}

// Stage bir ses üretiminin aşamasıdır.
type Stage string

const (
	StageQueued     Stage = "queued"     // önceki üretim bekleniyor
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
	Language string // "tr", "fr" veya "en"; boşsa ayar, ayar "auto" ise profilin dili
	Voice    string // profil adı; boşsa ayar, BuiltinVoice ise motorun kendi sesi
	Device   string // "cuda" veya "cpu"; boşsa ayar
	Output   string // .wav dosyası; varsa başarıda üzerine yazılır
	Timeout  time.Duration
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
}

// App ortak servistir. Open ile açılır, Close ile kapatılır.
type App struct {
	home     string
	whisper  *stt.Whisper
	speech   *tts.Chatterbox
	config   config.Store
	voices   voice.Store
	settings sync.Mutex // ayar okuma-değiştirme-yazma ve profil değişiklikleri
	// STT işlemcide, TTS çoğunlukla ekran kartında çalışır; uzun bir ses üretimi
	// dikteyi bekletmesin diye kuyrukları ayrıdır.
	sttQueue, ttsQueue core.Queue
}

// Open standart veri klasörünü kullanır. Klasör oluşturmaz, motor başlatmaz.
func Open() (*App, error) {
	home, err := core.Home()
	if err != nil {
		return nil, err
	}
	return OpenAt(home)
}

// OpenAt verilen veri klasörünü kullanır.
func OpenAt(home string) (*App, error) {
	w, err := stt.NewWhisper(home)
	if err != nil {
		return nil, err
	}
	return &App{
		home:    home,
		whisper: w,
		speech:  tts.NewChatterbox(home),
		config:  config.Store{Dir: filepath.Join(home, "config")},
		voices:  voice.Store{Dir: filepath.Join(home, "voices")},
	}, nil
}

// Close süren ve bekleyen işleri iptal eder, motor süreçlerini kapatır ve
// bitmelerini bekler. Sonrasında App kullanılamaz.
func (a *App) Close() error {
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

// Settings kayıtlı ayarları, dosya yoksa varsayılanları döndürür.
func (a *App) Settings() (Settings, error) {
	a.settings.Lock()
	defer a.settings.Unlock()
	return a.config.Load()
}

// SaveSettings ayarları denetler ve kaydeder. TTS aygıtı değiştiyse sonraki
// ses üretimi modeli yeni aygıta yükler.
func (a *App) SaveSettings(s Settings) error {
	a.settings.Lock()
	defer a.settings.Unlock()
	if !slices.ContainsFunc(a.whisper.Manifest.Models.Files, func(m stt.Model) bool { return m.Name == s.STTModel }) {
		return core.Errorf(core.KindUsage, "bilinmeyen STT modeli %q", s.STTModel)
	}
	if s.Voice != "" {
		if _, err := a.voices.Get(s.Voice); err != nil {
			return err
		}
	}
	return a.config.Save(s)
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
	out := &STTResult{Model: orDefault(req.Model, s.STTModel), Audio: req.Audio.Duration(), Warnings: []string{}}
	r := stt.Request{
		Audio: req.Audio, Model: out.Model, Language: orDefault(req.Language, s.Language),
		Threads: req.Threads, Runs: 1, Timeout: req.Timeout,
	}
	if r.Threads == 0 {
		r.Threads = min(4, runtime.NumCPU())
	}
	if r.Timeout == 0 {
		r.Timeout = 10 * time.Minute
	}
	if !req.NoWords {
		words, err := a.Words()
		if err != nil {
			return r, nil, err
		}
		var skipped []string
		if r.Prompt, skipped, err = stt.WordPrompt(words); err != nil {
			return r, nil, err
		}
		if len(skipped) > 0 {
			out.Warnings = append(out.Warnings, "motora verilemeyen kelimeler (yalnız İngilizce harf desteklenir): "+strings.Join(skipped, ", "))
		}
	}
	return r, out, nil
}

// Speak metni WAV dosyasına seslendirir. Model bir kez yüklenir ve App kapanana,
// aygıt değişene veya UnloadSpeech çağrılana kadar bellekte kalır. "cuda"
// kullanılamıyorsa hata döner; CPU'ya kendiliğinden geçilmez.
func (a *App) Speak(ctx context.Context, req TTSRequest) (*TTSResult, error) {
	s, err := a.Settings()
	if err != nil {
		return nil, err
	}
	out := &TTSResult{Device: orDefault(req.Device, s.TTSDevice), Warnings: []string{}}
	r := tts.Request{Text: req.Text, Device: out.Device, Timeout: req.Timeout}
	if out.Device == tts.DeviceCPU {
		out.Warnings = append(out.Warnings, CPUWarning)
	}
	r.Language = orDefault(req.Language, s.Language)
	if name := orDefault(req.Voice, s.Voice); name != "" && name != BuiltinVoice {
		p, err := a.voices.Get(name)
		if err != nil {
			return nil, err
		}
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

	report(Progress{Stage: StageQueued})
	job, err := a.ttsQueue.Submit(ctx, "tts", 0, func(ctx context.Context) error {
		report(Progress{Stage: StageLoading})
		if err := a.speech.Load(ctx, r.Device); err != nil {
			return err
		}
		res, err := a.speech.Synthesize(ctx, r)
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

// UnloadSpeech süren ses üretimini keser ve TTS sürecini kapatıp belleği
// boşaltır; sonraki Speak modeli yeniden yükler.
func (a *App) UnloadSpeech() error { return a.speech.Close() }

// Engines motorların durumunu denetler; TTS denetimi modeli yüklemez, bu yüzden
// ekran kartının kullanılabildiğini göstermez.
func (a *App) Engines(ctx context.Context) ([]EngineStatus, error) {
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
	s, err := a.Settings()
	if err != nil {
		return nil, err
	}
	list := []ModelStatus{}
	add := func(m ModelStatus, err error) {
		if m.Ready = err == nil; err != nil {
			m.Detail = err.Error()
		}
		list = append(list, m)
	}
	for _, m := range a.whisper.Manifest.Models.Files {
		err := a.whisper.Load(ctx, m.Name)
		add(ModelStatus{Name: m.Name, Engine: "whisper.cpp", Default: m.Name == s.STTModel}, err)
	}
	add(ModelStatus{Name: "chatterbox-multilingual", Engine: "chatterbox"}, a.speech.CheckFiles())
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
	a.settings.Lock()
	defer a.settings.Unlock()
	return a.voices.Add(v)
}

// RenameVoice profili yeniden adlandırır; ayarda seçiliyse ayarı da günceller.
func (a *App) RenameVoice(from, to string) (Voice, error) {
	a.settings.Lock()
	defer a.settings.Unlock()
	p, err := a.voices.Rename(from, to)
	if err != nil {
		return p, err
	}
	return p, a.replaceVoice(from, p.Name)
}

// RemoveVoice profili ve ses örneğini kalıcı olarak siler; ayarda seçiliyse
// motorun kendi sesine dönülür.
func (a *App) RemoveVoice(name string) error {
	a.settings.Lock()
	defer a.settings.Unlock()
	if err := a.voices.Remove(name); err != nil {
		return err
	}
	return a.replaceVoice(name, "")
}

func (a *App) replaceVoice(from, to string) error {
	s, err := a.config.Load()
	if err != nil || !strings.EqualFold(s.Voice, from) {
		return err
	}
	s.Voice = to
	return a.config.Save(s)
}

// PlayVoice profilin örneğini çalar; ctx iptali sesi keser.
func (a *App) PlayVoice(ctx context.Context, name string) error {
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
func (a *App) PlayFile(ctx context.Context, path string) error { return audio.Play(ctx, path) }

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}
