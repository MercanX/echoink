package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	service "echoink/internal/app"
	"echoink/internal/audio"
	"echoink/internal/core"
	"echoink/internal/diag"
	"echoink/internal/lab"
	"echoink/internal/stt"
	"echoink/internal/tts"
)

// result sonucu --json verildiyse JSON, verilmediyse metin olarak yazar.
func (a *app) result(v any, text string) error {
	if a.json {
		return a.writeJSON(v)
	}
	return a.print(text)
}

func (a *app) warn(list []string) {
	for _, w := range list {
		fmt.Fprintln(a.err, "Uyarı:", w)
	}
}

// table satırları hizalar; hücreler sekmeyle ayrılır.
func table(rows ...string) string {
	var b strings.Builder
	w := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	for _, r := range rows {
		fmt.Fprintln(w, r)
	}
	_ = w.Flush()
	return b.String()
}

func state(ready bool) string {
	if ready {
		return "ok"
	}
	return "not_ready"
}

func (a *app) stt(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("stt", flag.ContinueOnError)
	file := fs.String("file", "", "çevrilecek WAV `dosyası`; - ise stdin")
	rec := fs.Bool("record", false, "mikrofondan kaydet; Enter kaydı bitirir, Ctrl+C iptal eder")
	mic := fs.String("mic", "", "mikrofon `kimliği` (bkz. microphones list); boşsa ayar, - ise Windows varsayılanı")
	limit := fs.Int("record-seconds", 60, "en uzun kayıt süresi, saniye")
	lang := fs.String("lang", "", "konuşma dili: "+strings.Join(stt.Languages, ", ")+"; boşsa ayar")
	model := fs.String("model", "", "STT modeli; boşsa ayar")
	threads := fs.Int("threads", 0, "iş parçacığı sayısı; verilmezse ayar")
	translate := fs.Bool("translate", false, "metni konuşma dilinde değil İngilizceye çevirerek ver")
	clipboard := fs.Bool("clipboard", false, "metni panoya da koy")
	timeout := fs.Duration("timeout", 10*time.Minute, "zaman aşımı")
	noWords := fs.Bool("no-words", false, "kelime listesini motora verme")
	local := localFlag(fs)
	if err := a.parse(fs, args); err != nil {
		return ignoreHelp(err)
	}
	threadsGiven := false
	fs.Visit(func(f *flag.Flag) { threadsGiven = threadsGiven || f.Name == "threads" })
	switch {
	case (*file == "") == !*rec:
		return core.Errorf(core.KindUsage, "--file veya --record seçeneklerinden yalnız birini verin")
	case *mic != "" && !*rec:
		return core.Errorf(core.KindUsage, "--mic yalnız --record ile kullanılır")
	case threadsGiven && (*threads < 1 || *threads > runtime.NumCPU()):
		return core.Errorf(core.KindUsage, "--threads 1 ile %d arasında olmalı", runtime.NumCPU())
	case *timeout <= 0:
		return core.Errorf(core.KindUsage, "--timeout sıfırdan büyük olmalı")
	case *limit < 1 || *limit > maxRecordSeconds:
		return core.Errorf(core.KindUsage, "--record-seconds 1 ile %d arasında olmalı", maxRecordSeconds)
	}
	s, err := service.Open()
	if err != nil {
		return err
	}
	defer s.Close()
	req := service.STTRequest{Language: *lang, Model: *model, Threads: *threads, Timeout: *timeout, NoWords: *noWords, Translate: *translate}
	// Kullanıcı boşuna konuşmasın diye motor ve ayarlar sesten önce denetlenir.
	jobs := a.forwarder(s, *local)
	if err := jobs.do(func(e engine) error { return e.CheckSTT(ctx, req) }); err != nil {
		return err
	}
	switch {
	case *rec:
		from := recorder(s.Record) // ayardaki mikrofon
		if *mic != "" {
			from = fromMic(*mic)
		}
		req.Audio, err = a.record(ctx, time.Duration(*limit)*time.Second, from)
	case *file == "-":
		req.Audio, _, err = audio.DecodeFrom(a.in)
	default:
		req.Audio, err = audio.ReadWAV(*file)
	}
	if err != nil {
		return err
	}
	jobs.recorded = *rec
	var r *service.STTResult
	if err := jobs.do(func(e engine) (err error) { r, err = e.Transcribe(ctx, req); return err }); err != nil {
		return err
	}
	return a.sttResult(r, *translate, *clipboard)
}

// sttResult sonucu yazar. Pano hatasında metin kaybolmaz: yine çıktıya yazılır,
// JSON'a "error" eklenir ve hata döner.
func (a *app) sttResult(r *service.STTResult, translated, clipboard bool) error {
	a.warn(r.Warnings)
	v := map[string]any{
		"text": r.Transcript.Text, "language": r.Transcript.Language, "segments": r.Transcript.Segments,
		"model": r.Model, "audio_ms": r.Audio.Milliseconds(), "elapsed_ms": r.Elapsed.Milliseconds(),
		"warnings": r.Warnings, "notices": r.Notices, "translated": translated, "copied": false,
	}
	var failure error
	if clipboard {
		if err := a.copy(r.Transcript.Text); err != nil {
			failure = core.CodedErrorf(core.CodeClipboardFailed, core.KindInternal, "metin panoya konamadı: %w", err)
			v["error"] = errorInfo(failure)
		} else {
			v["copied"] = true
		}
	}
	if err := a.result(v, r.Transcript.Text+"\n"); err != nil {
		return err
	}
	return failure
}

// inputText --text veya --input ile verilen metni döndürür.
func (a *app) inputText(text, input string) (string, error) {
	if (text == "") == (input == "") {
		return "", core.Errorf(core.KindUsage, "--text veya --input seçeneklerinden yalnız birini verin")
	}
	if text != "" {
		return text, nil
	}
	if input != "-" {
		return readText(input)
	}
	data, err := io.ReadAll(io.LimitReader(a.in, 1<<20))
	if err != nil {
		return "", core.Errorf(core.KindInput, "stdin okunamadı: %w", err)
	}
	return decodeText(data, "stdin")
}

func (a *app) tts(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("tts", flag.ContinueOnError)
	text := fs.String("text", "", "seslendirilecek metin")
	input := fs.String("input", "", "UTF-8 metin `dosyası`; - ise stdin")
	output := fs.String("output", "", "yazılacak WAV `dosyası`; varsa üzerine yazılır")
	lang := fs.String("lang", "", "dil: "+strings.Join(tts.Languages, ", ")+"; boşsa ayar")
	voice := fs.String("voice", "", "ses profili; boşsa ayar, - ise motorun kendi sesi")
	device := fs.String("device", "", "aygıt: "+strings.Join(tts.Devices, ", ")+"; boşsa ayar")
	timeout := fs.Duration("timeout", 0, "üretim zaman aşımı; 0 ise cuda 30 dk, cpu 3 saat")
	var seed *int64
	fs.Func("seed", fmt.Sprintf("rastgelelik `tohumu`, 0 ile %d arası; verilmezse motor seçer", int64(tts.MaxSeed)), func(s string) error {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return errors.New("tam sayı olmalı")
		}
		seed = &n
		return nil
	})
	local := localFlag(fs)
	if err := a.parse(fs, args); err != nil {
		return ignoreHelp(err)
	}
	t, err := a.inputText(*text, *input)
	if err != nil {
		return err
	}
	s, err := service.Open()
	if err != nil {
		return err
	}
	defer s.Close()
	req := service.TTSRequest{
		Text: t, Language: *lang, Voice: *voice, Device: *device, Output: *output, Timeout: *timeout, Seed: seed,
		Progress: func(p service.Progress) {
			switch p.Stage {
			case service.StageLoading:
				fmt.Fprintln(a.err, "Model yükleniyor...")
			case service.StageGenerating:
				fmt.Fprintf(a.err, "Üretiliyor: %d/%d\n", p.Chunk, p.Chunks)
			}
		},
	}
	var r *service.TTSResult
	if err := a.forwarder(s, *local).do(func(e engine) (err error) { r, err = e.Speak(ctx, req); return err }); err != nil {
		return err
	}
	a.warn(r.Warnings)
	return a.result(map[string]any{
		"output": r.Output, "device": r.Device, "voice": r.Voice, "language": r.Language, "chunks": r.Chunks,
		"audio_ms": r.Audio.Milliseconds(), "elapsed_ms": r.Elapsed.Milliseconds(), "warnings": r.Warnings, "notices": r.Notices,
	}, r.Output+"\n")
}

func (a *app) voice(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return core.Errorf(core.KindUsage, "voice için alt komut verin: list, add, play, rename veya remove")
	}
	fs := flag.NewFlagSet("voice "+args[0], flag.ContinueOnError)
	var name, to, sample, lang, consentLang string
	var consent bool
	if args[0] != "list" {
		fs.StringVar(&name, "name", "", "profil adı")
	}
	switch args[0] {
	case "list", "play", "remove":
	case "add":
		fs.StringVar(&sample, "sample", "", "ses örneği, WAV `dosyası` (5 sn - 2 dk)")
		fs.StringVar(&lang, "lang", "tr", "örneğin dili: "+strings.Join(tts.Languages, ", "))
		fs.BoolVar(&consent, "consent", false, "zorunlu açık izin beyanı: "+service.ConsentStatement+" / "+service.ConsentText("en"))
		fs.StringVar(&consentLang, "consent-lang", "tr", "onaylanan ve profille saklanan beyanın dili: tr, en")
	case "rename":
		fs.StringVar(&to, "to", "", "yeni ad")
	default:
		return core.Errorf(core.KindUsage, "bilinmeyen alt komut: voice %q", args[0])
	}
	if err := a.parse(fs, args[1:]); err != nil {
		return ignoreHelp(err)
	}
	if args[0] != "list" && name == "" {
		return core.Errorf(core.KindUsage, "--name verin")
	}
	s, err := service.Open()
	if err != nil {
		return err
	}
	defer s.Close()
	switch args[0] {
	case "add":
		p, err := s.AddVoice(service.NewVoice{Name: name, Language: lang, Sample: sample, Consent: consent, ConsentLanguage: consentLang})
		if err != nil {
			return err
		}
		return a.result(map[string]any{"voice": p}, "Eklendi: "+p.Name+"\n")
	case "play":
		if err := s.PlayVoice(ctx, name); err != nil {
			return err
		}
		return a.result(map[string]any{"played": name}, "")
	case "rename":
		p, warnings, err := s.RenameVoiceWithWarnings(name, to)
		if err != nil {
			return err
		}
		a.warn(warnings)
		return a.result(map[string]any{"voice": p, "warnings": warnings}, "Yeni ad: "+p.Name+"\n")
	case "remove":
		warnings, err := s.RemoveVoiceWithWarnings(name)
		if err != nil {
			return err
		}
		a.warn(warnings)
		return a.result(map[string]any{"removed": name, "warnings": warnings}, "Silindi: "+name+"\n")
	}
	list, err := s.Voices()
	if err != nil {
		return err
	}
	rows := []string{}
	for _, p := range list {
		rows = append(rows, fmt.Sprintf("%s\t%s\t%.1f sn\t%s\t%s", p.Name, p.Language, float64(p.SampleMS)/1000, p.Created.Local().Format("2006-01-02"), p.Problem))
	}
	if len(rows) == 0 {
		fmt.Fprintln(a.err, "Kayıtlı ses profili yok.")
	}
	return a.result(map[string]any{"voices": list}, table(rows...))
}

func (a *app) engines(ctx context.Context, args []string) error {
	return a.list(ctx, "engines list", args, func(s *service.App) (any, []string, error) {
		list, err := s.Engines(ctx)
		rows := []string{}
		for _, e := range list {
			rows = append(rows, fmt.Sprintf("%s\t%s\t%s\t%s\t%s", e.Name, e.Kind, state(e.Ready), e.Version, e.Detail))
		}
		return map[string]any{"engines": list}, rows, err
	})
}

func (a *app) microphones(ctx context.Context, args []string) error {
	return a.list(ctx, "microphones list", args, func(s *service.App) (any, []string, error) {
		list, err := s.Microphones()
		rows := []string{}
		for _, d := range list {
			rows = append(rows, d.Name+"\t"+d.ID)
		}
		if err == nil && len(rows) == 0 {
			fmt.Fprintln(a.err, "Takılı mikrofon yok.")
		}
		return map[string]any{"microphones": list}, rows, err
	})
}

func (a *app) installModel(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("models install", flag.ContinueOnError)
	name := fs.String("name", "", "internetten indirilip kurulacak STT modeli (bkz. models list)")
	if err := a.parse(fs, args); err != nil {
		return ignoreHelp(err)
	}
	if *name == "" {
		return core.Errorf(core.KindUsage, "--name verin")
	}
	s, err := service.Open()
	if err != nil {
		return err
	}
	defer s.Close()
	shown := int64(-1)
	err = s.InstallModel(ctx, *name, func(done, total int64) {
		if total <= 0 {
			return
		}
		if step := done * 10 / total; step != shown {
			shown = step
			fmt.Fprintf(a.err, "İndiriliyor: %%%d (%d/%d MB)\n", step*10, done>>20, total>>20)
		}
	})
	if err != nil {
		return err
	}
	return a.result(map[string]any{"installed": *name}, "Kuruldu: "+*name+"\n")
}

func (a *app) models(ctx context.Context, args []string) error {
	if len(args) > 0 && args[0] == "install" {
		return a.installModel(ctx, args[1:])
	}
	return a.list(ctx, "models list", args, func(s *service.App) (any, []string, error) {
		list, err := s.Models(ctx)
		rows := []string{}
		for _, m := range list {
			def := ""
			if m.Default {
				def = "(seçili)"
			}
			rows = append(rows, fmt.Sprintf("%s\t%s\t%s\t%s\t%s", m.Name, m.Engine, state(m.Ready), def, m.Detail))
		}
		return map[string]any{"models": list}, rows, err
	})
}

func (a *app) list(ctx context.Context, name string, args []string, get func(*service.App) (any, []string, error)) error {
	if len(args) == 0 || args[0] != "list" {
		return core.Errorf(core.KindUsage, "kullanım: echoink %s", name)
	}
	if err := a.parse(flag.NewFlagSet(name, flag.ContinueOnError), args[1:]); err != nil {
		return ignoreHelp(err)
	}
	s, err := service.Open()
	if err != nil {
		return err
	}
	defer s.Close()
	v, rows, err := get(s)
	if err != nil {
		return err
	}
	return a.result(v, table(rows...))
}

func (a *app) settings(args []string) error {
	if len(args) == 0 || args[0] != "show" && args[0] != "set" && args[0] != "reset" {
		return core.Errorf(core.KindUsage, "settings için alt komut verin: show, set veya reset")
	}
	fs := flag.NewFlagSet("settings "+args[0], flag.ContinueOnError)
	var lang, model, device, voice, mic string
	var threads int
	if args[0] == "set" {
		fs.StringVar(&mic, "microphone", "", "mikrofon `kimliği` (bkz. microphones list); - ise Windows varsayılanı")
		fs.IntVar(&threads, "threads", 0, "STT iş parçacığı sayısı; 0 ise uygulama seçer")
		fs.StringVar(&lang, "lang", "", "dil: "+strings.Join(stt.Languages, ", "))
		fs.StringVar(&model, "stt-model", "", "STT modeli")
		fs.StringVar(&device, "tts-device", "", "TTS aygıtı: "+strings.Join(tts.Devices, ", "))
		fs.StringVar(&voice, "voice", "", "ses profili; - ise motorun kendi sesi")
	}
	if err := a.parse(fs, args[1:]); err != nil {
		return ignoreHelp(err)
	}
	s, err := service.Open()
	if err != nil {
		return err
	}
	defer s.Close()
	var v service.Settings
	result := map[string]any{"words_file": s.WordsFile()}
	switch args[0] {
	case "show":
		v, err = s.Settings()
	case "reset":
		var backup string
		if v, backup, err = s.ResetSettings(); backup != "" {
			fmt.Fprintln(a.err, "Eski ayar dosyası:", backup)
		}
		result["backup"] = backup
	case "set":
		changed := false
		fs.Visit(func(f *flag.Flag) { changed = changed || f.Name != "json" })
		if !changed {
			return core.Errorf(core.KindUsage, "değiştirilecek en az bir ayar verin")
		}
		v, err = s.UpdateSettings(func(v *service.Settings) {
			fs.Visit(func(f *flag.Flag) {
				switch f.Name {
				case "lang":
					v.Language = lang
				case "stt-model":
					v.STTModel = model
				case "tts-device":
					v.TTSDevice = device
				case "microphone":
					if v.Microphone = mic; mic == "-" {
						v.Microphone = ""
					}
				case "threads":
					v.STTThreads = threads
				case "voice":
					if v.Voice = voice; voice == service.BuiltinVoice {
						v.Voice = ""
					}
				}
			})
		})
	}
	if err != nil {
		return err
	}
	result["settings"] = v
	micText, threadsText := v.Microphone, strconv.Itoa(v.STTThreads)
	if micText == "" {
		micText = "(Windows varsayılanı)"
	}
	if v.STTThreads == 0 {
		threadsText = "(uygulama seçer)"
	}
	return a.result(result, table(
		"lang\t"+v.Language, "stt-model\t"+v.STTModel, "tts-device\t"+v.TTSDevice, "voice\t"+orNone(v.Voice),
		"microphone\t"+micText, "threads\t"+threadsText, "kelime listesi\t"+s.WordsFile()))
}

func orNone(s string) string {
	if s == "" {
		return "(motorun kendi sesi)"
	}
	return s
}

func (a *app) labTTS(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("lab tts", flag.ContinueOnError)
	text := fs.String("text", "", "seslendirilecek metin")
	input := fs.String("input", "", "UTF-8 metin `dosyası`; - ise stdin")
	lang := fs.String("lang", "tr", "dil: "+strings.Join(tts.Languages, ", "))
	device := fs.String("device", tts.DeviceCUDA, "aygıt: "+strings.Join(tts.Devices, ", "))
	runs := fs.Int("runs", 2, "üretim sayısı; ilki model yüklemeyi içerir")
	timeout := fs.Duration("timeout", 0, "üretim başına zaman aşımı; 0 ise cuda 30 dk, cpu 3 saat")
	if err := a.parse(fs, args); err != nil {
		return ignoreHelp(err)
	}
	if *runs < 1 || *runs > 20 {
		return core.Errorf(core.KindUsage, "--runs 1 ile 20 arasında olmalı")
	}
	t, err := a.inputText(*text, *input)
	if err != nil {
		return err
	}
	home, err := core.Home()
	if err != nil {
		return err
	}
	eng := tts.NewChatterbox(home)
	defer eng.Close()
	e, runErr := lab.RunTTS(ctx, eng, diag.Collect(home), lab.TTSOptions{
		Text: t, Language: *lang, Device: *device, Runs: *runs, Timeout: *timeout, Dir: filepath.Join(home, "output", "lab-tts"),
	})
	if e == nil {
		return runErr
	}
	if err := (lab.Store{Dir: filepath.Join(home, "lab")}).Save(*e); err != nil {
		return err
	}
	if a.json {
		a.answered = true
		if err := lab.WriteJSON(a.out, []lab.Experiment{*e}); err != nil {
			return core.Errorf(core.KindInternal, "çıktı yazılamadı: %w", err)
		}
	} else if err := a.print(describe(*e)); err != nil {
		return err
	}
	return runErr
}
