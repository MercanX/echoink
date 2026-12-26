// Package lab gerçek motorlarla yapılan deneyleri çalıştırır, kaydeder ve dışa aktarır.
package lab

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"echoink/internal/audio"
	"echoink/internal/core"
	"echoink/internal/diag"
	"echoink/internal/stt"
)

// Deney durumları. Motor hiç çalışmadıysa durum core.NotRun olur.
const (
	StatusOK       = "OK"
	StatusFail     = "FAIL"
	StatusTimeout  = "TIMEOUT"
	StatusCanceled = "CANCELED"
)

// Experiment tek bir modelle yapılan deneydir.
type Experiment struct {
	ID       string          `json:"id"`
	Time     time.Time       `json:"time"`
	Kind     string          `json:"kind"` // "stt" veya "tts"
	Status  string          `json:"status"`
	Error    *ErrorInfo      `json:"error,omitempty"`
	System   diag.System     `json:"system"`
	Engine   string          `json:"engine"`
	Model    string          `json:"model"`
	ModelSHA string          `json:"model_sha256"`
	Quant    string          `json:"quantization"`
	Device   string          `json:"device"`
	Language string          `json:"language"`
	Threads  int             `json:"threads"`
	Source   string          `json:"source"` // "file", "microphone" veya "text"
	Runs     []Run           `json:"runs"`
	Metrics  Metrics         `json:"metrics"`
	Output   *stt.Transcript `json:"output,omitempty"` // ilk (soğuk) çağrının metni
	// TextVaries true ise sıcak çağrılardan en az biri Output'tan farklı metin verdi.
	TextVaries bool `json:"text_varies"`
	// Prompt STT motoruna verilen kelime ipucudur.
	Prompt string `json:"prompt,omitempty"`
	// TTS deneyinde metnin kendisi değil uzunluğu ve üretilen dosyalar saklanır.
	Characters int      `json:"characters,omitempty"`
	Files      []string `json:"files,omitempty"`
}

type ErrorInfo struct {
	Kind    core.Kind `json:"kind"`
	Message string    `json:"message"`
	Code    string    `json:"code,omitempty"` // bkz. core.CodeOf; eski kayıtlarda yok
}

// Summary deneyin içeriksiz özetidir: transkript, kelime ipucu, dosya yolu ve
// hata iletisi taşımaz.
type Summary struct {
	ID         string    `json:"id"`
	Time       time.Time `json:"time"`
	Kind       string    `json:"kind"`
	Status     string    `json:"status"`
	ErrorKind  core.Kind `json:"error_kind,omitempty"`
	ErrorCode  string    `json:"error_code,omitempty"`
	Engine     string    `json:"engine"`
	Model      string    `json:"model"`
	Quant      string    `json:"quantization"`
	Device     string    `json:"device"`
	Language   string    `json:"language"`
	Threads    int       `json:"threads"`
	Source     string    `json:"source"`
	Runs       []Run     `json:"runs"`
	Metrics    Metrics   `json:"metrics"`
	TextVaries bool      `json:"text_varies"`
	Characters int       `json:"characters,omitempty"`
}

// Summary deneyin içeriksiz özetini döndürür.
func (e Experiment) Summary() Summary {
	s := Summary{
		ID: e.ID, Time: e.Time, Kind: e.Kind, Status: e.Status, Engine: e.Engine, Model: e.Model, Quant: e.Quant,
		Device: e.Device, Language: e.Language, Threads: e.Threads, Source: e.Source, Runs: e.Runs,
		Metrics: e.Metrics, TextVaries: e.TextVaries, Characters: e.Characters,
	}
	if e.Error != nil {
		s.ErrorKind, s.ErrorCode = e.Error.Kind, e.Error.Code
	}
	return s
}

// Run tek çağrıdır. "cold" süreç açılışını ve model yüklemesini içerir; "warm"
// aynı süreçte, model bellekteyken yapılan sonraki çağrıdır.
type Run struct {
	Phase     string      `json:"phase"`
	ElapsedMS core.Metric `json:"elapsed_ms"`
	RTF       core.Metric `json:"rtf"` // işlem süresi / ses süresi
}

// Metrics deneyin tamamına ait ölçümlerdir.
type Metrics struct {
	AudioMS       core.Metric `json:"audio_ms"`
	LoadMS        core.Metric `json:"model_load_ms"`
	FirstResultMS core.Metric `json:"first_result_ms"`
	TotalMS       core.Metric `json:"total_ms"`
	PeakRAMMB     core.Metric `json:"peak_ram_mb"`
	CPUMS         core.Metric `json:"cpu_ms"`
	VRAMMB        core.Metric `json:"vram_mb"`
	WER           core.Metric `json:"wer"`
	CER           core.Metric `json:"cer"`
	Normalization string      `json:"normalization,omitempty"`
}

// STTOptions aynı sesle denenecek modelleri ve ayarları belirler.
type STTOptions struct {
	Audio     audio.Clip
	Source    string
	Models    []string
	Language  string
	Threads   int
	Runs      int
	Timeout   time.Duration
	Reference string // boşsa WER/CER hesaplanmaz
	Prompt    string // bkz. stt.WordPrompt
}

// RunSTT modelleri sırayla dener. Her deney başarısız olsa da done ile
// bildirilir; done hata döndürürse kalan deneyler yapılmaz. Dönen hata ilk
// başarısız deneyin hatasıdır.
func RunSTT(ctx context.Context, eng *stt.Whisper, sys diag.System, o STTOptions, done func(Experiment) error) error {
	if o.Reference != "" && normalize(o.Reference, o.Language) == "" {
		return core.Errorf(core.KindInput, "referans metinde sözcük yok")
	}
	if err := o.Audio.Check(); err != nil {
		return err
	}
	var q core.Queue
	defer q.Close()
	var first error
	for _, model := range o.Models {
		var res *stt.Result
		job, err := q.Submit(ctx, "stt "+model, 0, func(ctx context.Context) (err error) {
			res, err = eng.Transcribe(ctx, stt.Request{
				Audio: o.Audio, Model: model, Language: o.Language,
				Threads: o.Threads, Runs: o.Runs, Timeout: o.Timeout, Prompt: o.Prompt,
			})
			return err
		})
		if err != nil {
			return err
		}
		err = job.Wait()
		e := newExperiment(eng, sys, o, model, job.Info())
		if err == nil {
			e.fill(o, res)
		} else if first == nil {
			first = err
		}
		if err := done(e); err != nil {
			return err
		}
	}
	return first
}

func newExperiment(eng *stt.Whisper, sys diag.System, o STTOptions, model string, job core.JobInfo) Experiment {
	e := Experiment{
		ID: job.ID, Time: job.Queued, Kind: "stt", Status: StatusOK, System: sys,
		Engine: "whisper.cpp " + eng.Manifest.Engine.Version, Model: model, Quant: "none", Device: "cpu",
		Language: o.Language, Threads: o.Threads, Source: o.Source, Runs: []Run{}, Prompt: o.Prompt,
	}
	e.Metrics.AudioMS = millis(o.Audio.Duration())
	for _, m := range eng.Manifest.Models.Files {
		if m.Name == model {
			e.ModelSHA = m.SHA256
		}
	}
	if i := strings.LastIndex(model, "-q"); i >= 0 {
		e.Quant = model[i+1:]
	}
	if job.Err != nil {
		e.setError(job.Err, !job.Started.IsZero())
	}
	return e
}

func (e *Experiment) setError(err error, started bool) {
	kind := core.KindOf(err)
	e.Error = &ErrorInfo{Kind: kind, Message: err.Error(), Code: core.CodeOf(err)}
	switch {
	case !started, kind == core.KindNotReady, kind == core.KindUsage:
		e.Status = core.NotRun
	case kind == core.KindTimeout:
		e.Status = StatusTimeout
	case kind == core.KindCanceled:
		e.Status = StatusCanceled
	default:
		e.Status = StatusFail
	}
}

func (e *Experiment) fill(o STTOptions, r *stt.Result) {
	for i, d := range r.Runs {
		phase := "warm"
		if i == 0 {
			phase = "cold"
		}
		e.Runs = append(e.Runs, Run{phase, millis(d), core.Measured(round(d.Seconds()/o.Audio.Duration().Seconds(), 3))})
	}
	m := &e.Metrics
	// Motor metni parça parça değil bütün olarak verir; ilk sonuç soğuk çağrının sonudur.
	m.FirstResultMS = millis(r.Runs[0])
	m.LoadMS = core.Unavailable()
	if r.Load > 0 {
		m.LoadMS = millis(r.Load)
	}
	m.TotalMS, m.CPUMS = millis(r.Total), millis(r.CPU)
	m.PeakRAMMB = core.MeasuredOrNA(round(float64(r.PeakRAM)/(1<<20), 1))
	m.VRAMMB = core.Unavailable()
	if o.Reference != "" {
		if wer, cer, err := Accuracy(o.Reference, r.Transcript.Text, r.Transcript.Language); err == nil {
			m.WER, m.CER = core.Measured(round(wer, 4)), core.Measured(round(cer, 4))
			m.Normalization = NormalizationRule
		}
	}
	e.Output, e.TextVaries = &r.Transcript, r.TextVaries
}

func millis(d time.Duration) core.Metric {
	return core.Measured(round(float64(d)/float64(time.Millisecond), 1))
}

func round(v float64, digits int) float64 {
	r, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'f', digits, 64), 64)
	return r
}

// Store deneyleri yerel klasörde, her biri ayrı JSON dosyası olarak saklar.
type Store struct{ Dir string }

func (s Store) Save(e Experiment) error {
	data, err := json.MarshalIndent(e, "", "  ")
	if err == nil {
		err = os.MkdirAll(s.Dir, 0o700)
	}
	if err == nil {
		err = core.WriteFileAtomic(filepath.Join(s.Dir, e.ID+".json"), data)
	}
	if err != nil {
		return core.Errorf(core.KindInternal, "deney kaydedilemedi: %w", err)
	}
	return nil
}

// All kayıtları eskiden yeniye döndürür. Bozuk kayıt sessizce atlanmaz.
func (s Store) All() ([]Experiment, error) {
	files, err := filepath.Glob(filepath.Join(s.Dir, "*.json"))
	if err != nil {
		return nil, core.Errorf(core.KindInternal, "deney klasörü okunamadı: %w", err)
	}
	list := []Experiment{}
	for _, f := range files { // Glob ada göre sıralıdır; kimlik zamanla başlar
		var e Experiment
		data, err := os.ReadFile(f)
		if err == nil {
			err = json.Unmarshal(data, &e)
		}
		if err != nil {
			return nil, core.Errorf(core.KindInput, "deney kaydı bozuk (%s): %w", filepath.Base(f), err)
		}
		list = append(list, e)
	}
	return list, nil
}

// Readable okunabilen kayıtları eskiden yeniye, okunamayan veya bozuk olanların
// sayısıyla birlikte döndürür. Klasör yoksa liste boştur.
func (s Store) Readable() (list []Experiment, corrupt int, err error) {
	list = []Experiment{}
	entries, err := os.ReadDir(s.Dir) // ada göre sıralıdır; kimlik zamanla başlar
	if errors.Is(err, os.ErrNotExist) {
		// Windows, yol klasör değil dosyaysa da "yok" der; o durum hatadır.
		if _, statErr := os.Stat(s.Dir); errors.Is(statErr, os.ErrNotExist) {
			return list, 0, nil
		}
	}
	if err != nil {
		return nil, 0, core.Errorf(core.KindInternal, "deney klasörü okunamadı: %w", err)
	}
	for _, f := range entries {
		if !strings.EqualFold(filepath.Ext(f.Name()), ".json") {
			continue
		}
		data, err := core.ReadFile(filepath.Join(s.Dir, f.Name()))
		if errors.Is(err, os.ErrNotExist) { // bu sırada silinmiş
			continue
		}
		var e Experiment
		if err == nil {
			err = json.Unmarshal(data, &e)
		}
		if err != nil || e.ID == "" { // "null" ve "{}" hatasız çözülür ama kayıt değildir
			corrupt++
			continue
		}
		list = append(list, e)
	}
	return list, corrupt, nil
}

// WriteJSON deneyleri tek bir JSON nesnesi olarak yazar.
func WriteJSON(w io.Writer, list []Experiment) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(map[string]any{"experiments": list})
}

// WriteCSV her çağrı için bir satır yazar; çağrısı olmayan deney tek satırdır.
// Transkript CSV'ye yazılmaz, deney kimliğiyle JSON kaydından bulunur.
func WriteCSV(w io.Writer, list []Experiment) error {
	c := csv.NewWriter(w)
	_ = c.Write([]string{"id", "time", "kind", "status", "error_kind", "engine", "model", "quantization", "device",
		"language", "threads", "source", "windows", "cpu", "run", "phase", "elapsed_ms", "rtf", "audio_ms",
		"model_load_ms", "first_result_ms", "total_ms", "peak_ram_mb", "cpu_ms", "vram_mb", "wer", "cer"})
	for _, e := range list {
		kind := ""
		if e.Error != nil {
			kind = string(e.Error.Kind)
		}
		runs := e.Runs
		if len(runs) == 0 {
			runs = []Run{{Phase: core.NotRun}}
		}
		m := e.Metrics
		for i, r := range runs {
			_ = c.Write([]string{e.ID, e.Time.Format(time.RFC3339), e.Kind, e.Status, kind, e.Engine, e.Model, e.Quant,
				e.Device, e.Language, strconv.Itoa(e.Threads), e.Source, e.System.Windows, e.System.CPU,
				strconv.Itoa(i + 1), r.Phase, r.ElapsedMS.String(), r.RTF.String(), m.AudioMS.String(),
				m.LoadMS.String(), m.FirstResultMS.String(), m.TotalMS.String(), m.PeakRAMMB.String(),
				m.CPUMS.String(), m.VRAMMB.String(), m.WER.String(), m.CER.String()})
		}
	}
	c.Flush()
	return c.Error()
}
