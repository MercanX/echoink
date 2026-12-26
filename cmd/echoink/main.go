// Echoink komut satırı giriş noktası.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"echoink/internal/audio"
	"echoink/internal/config"
	"echoink/internal/core"
	"echoink/internal/diag"
	"echoink/internal/lab"
	"echoink/internal/stt"
	"echoink/internal/tts"
)

// exitCodes diğer programların güvendiği sözleşmedir; değerleri değiştirilmez.
var exitCodes = map[core.Kind]int{
	core.KindInternal: 1,
	core.KindUsage:    2,
	core.KindNotReady: 3,
	core.KindInput:    4,
	core.KindEngine:   5,
	core.KindTimeout:  6,
	core.KindCanceled: 7,
	core.KindDevice:   8,
}

const usage = `Echoink - yerel konuşma ve yazı araçları

Kullanım:
  echoink stt         Konuşmayı yazıya çevirir (dosya, stdin veya mikrofon)
  echoink tts         Metni WAV dosyasına seslendirir (metin, dosya veya stdin)
  echoink voice       Ses profilleri: list, add, play, rename, remove
  echoink engines list
                      Motorların durumu
  echoink models      STT modelleri: list, install (internetten indirir)
  echoink microphones list
                      Takılı mikrofonlar; mikrofonu açmaz
  echoink settings    Ayarlar: show, set, reset
  echoink doctor      Ortamı, motorları ve modelleri denetler
  echoink lab stt     Konuşmayı yazıya çevirir ve ölçer
  echoink lab tts     Metni seslendirir ve ölçer
  echoink lab export  Kayıtlı deneyleri JSON veya CSV olarak verir

Her komut --json ve --help kabul eder; ör. echoink tts --help

Çıkış kodları: 0 başarı, 1 iç hata, 2 hatalı kullanım, 3 motor veya model hazır
değil, 4 geçersiz girdi, 5 motor hatası, 6 zaman aşımı, 7 iptal, 8 ses aygıtı hatası
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	a := &app{in: os.Stdin, out: os.Stdout, err: os.Stderr, copy: copyText, watch: watchSession}
	code := a.main(ctx, os.Args[1:])
	stop()
	os.Exit(code)
}

// app komutların giriş ve çıkışlarını taşır. Sonuç out'a, tanılama err'e yazılır.
type app struct {
	in       io.Reader
	out, err io.Writer
	json     bool
	answered bool // --json sonucu zaten yazıldı
	// copy stt --clipboard ile metni panoya koyar; testler gerçek panoya dokunmaz.
	copy func(text string) error
	// watch kayıt sürerken oturum olaylarını bildirir; bkz. watchSession.
	watch func(event func()) (stop func(), err error)
}

func errorInfo(err error) lab.ErrorInfo {
	return lab.ErrorInfo{Kind: core.KindOf(err), Message: err.Error(), Code: core.CodeOf(err)}
}

func (a *app) main(ctx context.Context, args []string) int {
	err := a.dispatch(ctx, args)
	if err == nil {
		return 0
	}
	kind := core.KindOf(err)
	fmt.Fprintln(a.err, "Hata:", err)
	if a.json && !a.answered {
		_ = a.writeJSON(map[string]any{"error": errorInfo(err)})
	}
	if code, ok := exitCodes[kind]; ok {
		return code
	}
	return 1
}

func (a *app) dispatch(ctx context.Context, args []string) error {
	a.json = slices.Contains(args, "--json") || slices.Contains(args, "-json")
	switch {
	case len(args) == 0:
		fmt.Fprint(a.err, usage)
		return core.Errorf(core.KindUsage, "komut verilmedi")
	case args[0] == "--help" || args[0] == "-h" || args[0] == "help":
		return a.print(usage)
	case args[0] == "doctor":
		return a.doctor(ctx, args[1:])
	case args[0] == "stt":
		return a.stt(ctx, args[1:])
	case args[0] == "tts":
		return a.tts(ctx, args[1:])
	case args[0] == "voice":
		return a.voice(ctx, args[1:])
	case args[0] == "engines":
		return a.engines(ctx, args[1:])
	case args[0] == "models":
		return a.models(ctx, args[1:])
	case args[0] == "microphones":
		return a.microphones(ctx, args[1:])
	case args[0] == "settings":
		return a.settings(args[1:])
	case args[0] == "lab" && len(args) > 1 && args[1] == "tts":
		return a.labTTS(ctx, args[2:])
	case args[0] == "lab" && len(args) > 1 && args[1] == "stt":
		return a.labSTT(ctx, args[2:])
	case args[0] == "lab" && len(args) > 1 && args[1] == "export":
		return a.labExport(args[2:])
	case args[0] == "lab":
		return core.Errorf(core.KindUsage, "lab için alt komut verin: stt, tts veya export")
	}
	return core.Errorf(core.KindUsage, "bilinmeyen komut %q; yardım: echoink --help", args[0])
}

func (a *app) print(s string) error {
	if _, err := io.WriteString(a.out, s); err != nil {
		return core.Errorf(core.KindInternal, "çıktı yazılamadı: %w", err)
	}
	return nil
}

func (a *app) writeJSON(v any) error {
	a.answered = true
	enc := json.NewEncoder(a.out)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return core.Errorf(core.KindInternal, "çıktı yazılamadı: %w", err)
	}
	return nil
}

var errHelp = errors.New("yardım gösterildi")

// parse seçenekleri okur; --help istendiyse yardımı yazar ve errHelp döndürür.
func (a *app) parse(fs *flag.FlagSet, args []string) error {
	var text bytes.Buffer
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	fs.Bool("json", false, "sonucu JSON olarak yaz")
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintf(&text, "Kullanım: echoink %s [seçenekler]\n\n", fs.Name())
		fs.SetOutput(&text)
		fs.PrintDefaults()
		if err := a.print(text.String()); err != nil {
			return err
		}
		return errHelp
	}
	if err != nil {
		return core.Errorf(core.KindUsage, "%w", err)
	}
	if fs.NArg() > 0 {
		return core.Errorf(core.KindUsage, "beklenmeyen argüman %q", fs.Arg(0))
	}
	a.json = fs.Lookup("json").Value.String() == "true"
	return nil
}

type component struct {
	Name   string `json:"name"`
	Status string `json:"status"` // "ok" veya "not_ready"
	Detail string `json:"detail,omitempty"`
}

func newComponent(name string, err error) component {
	if err != nil {
		return component{name, "not_ready", err.Error()}
	}
	return component{name, "ok", ""}
}

func (a *app) doctor(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	if err := a.parse(fs, args); err != nil {
		return ignoreHelp(err)
	}
	home, err := core.Home()
	if err != nil {
		return err
	}
	w, err := stt.NewWhisper(home)
	if err != nil {
		return err
	}
	report := struct {
		System   diag.System `json:"system"`
		Home     string      `json:"home"`
		STTReady bool        `json:"stt_ready"`
		TTSReady bool        `json:"tts_ready"` // CUDA'nın çalıştığını göstermez
		Engines  []component `json:"engines"`
		Models   []component `json:"models"`
	}{System: diag.Collect(home), Home: home, Models: []component{}}

	h := w.Health(ctx)
	engine := component{Name: strings.TrimSpace("whisper.cpp " + h.Version), Status: "ok"}
	if !h.Ready {
		engine.Status, engine.Detail = "not_ready", h.Detail
	}
	c := tts.NewChatterbox(home)
	defer c.Close()
	ch := c.Health(ctx)
	report.TTSReady = ch.Ready
	report.Engines = []component{engine, {strings.TrimSpace("chatterbox " + ch.Version), state(ch.Ready), ch.Detail}}
	usable := false
	for _, m := range w.Manifest.Models.Files {
		err := w.Load(ctx, m.Name)
		usable = usable || err == nil
		report.Models = append(report.Models, newComponent(m.Name, err))
	}
	if ctx.Err() != nil {
		return core.ContextError(ctx)
	}
	report.STTReady = h.Ready && usable

	if a.json {
		err = a.writeJSON(report)
	} else {
		var b strings.Builder
		s := report.System
		gpu := strings.Join(s.GPUs, ", ")
		if gpu == "" {
			gpu = "bulunamadı"
		}
		fmt.Fprintf(&b, "Windows : %s, %s\nİşlemci : %s (%d mantıksal)\nBellek  : %v MB toplam, %v MB boş\nEkran   : %s\nDisk    : %v MB boş (%s)\nVeri    : %s\n",
			s.Windows, s.Arch, s.CPU, s.Threads, s.RAMTotalMB, s.RAMFreeMB, gpu, s.DiskFreeMB, s.DiskPath, report.Home)
		for _, g := range []struct {
			title string
			list  []component
		}{{"Motorlar", report.Engines}, {"Modeller", report.Models}} {
			fmt.Fprintf(&b, "\n%s:\n", g.title)
			for _, c := range g.list {
				fmt.Fprintf(&b, "  %-22s %-9s %s\n", c.Name, c.Status, c.Detail)
			}
			if len(g.list) == 0 {
				b.WriteString("  sabitlenmiş model yok\n")
			}
		}
		err = a.print(b.String())
	}
	if err == nil && !report.STTReady {
		err = core.Errorf(core.KindNotReady, "konuşmadan yazıya özelliği hazır değil")
	}
	return err
}

func ignoreHelp(err error) error {
	if errors.Is(err, errHelp) {
		return nil
	}
	return err
}

// maxRecordSeconds geçici kaynak sınırıdır; kesin değer Lab sonuçlarından sonra belirlenir.
const maxRecordSeconds = 600

func (a *app) labSTT(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("lab stt", flag.ContinueOnError)
	file := fs.String("file", "", "çevrilecek WAV `dosyası`")
	rec := fs.Bool("record", false, "mikrofondan kaydet; Enter kaydı bitirir, Ctrl+C iptal eder")
	mic := fs.String("mic", "", "mikrofon `kimliği` (bkz. microphones list); boşsa Windows varsayılanı")
	seconds := fs.Int("record-seconds", 60, "en uzun kayıt süresi, saniye")
	lang := fs.String("lang", "tr", "konuşma dili: "+strings.Join(stt.Languages, ", "))
	models := fs.String("models", "", "virgülle ayrılmış modeller; boşsa kurulu olanların hepsi")
	threads := fs.Int("threads", min(4, runtime.NumCPU()), "iş parçacığı sayısı")
	runs := fs.Int("runs", 3, "çağrı sayısı; ilki soğuk, sonrakiler sıcak ölçülür")
	timeout := fs.Duration("timeout", 10*time.Minute, "model başına zaman aşımı")
	reference := fs.String("reference", "", "WER/CER için doğru metni içeren UTF-8 `dosya`")
	words := fs.String("words", "", "motora ipucu verilecek kelimeler, her satırda bir tane, UTF-8 `dosya`")
	if err := a.parse(fs, args); err != nil {
		return ignoreHelp(err)
	}
	switch {
	case (*file == "") == !*rec:
		return core.Errorf(core.KindUsage, "--file veya --record seçeneklerinden yalnız birini verin")
	case *mic != "" && !*rec:
		return core.Errorf(core.KindUsage, "--mic yalnız --record ile kullanılır")
	case !slices.Contains(stt.Languages, *lang):
		return core.Errorf(core.KindUsage, "desteklenmeyen dil %q; seçenekler: %s", *lang, strings.Join(stt.Languages, ", "))
	case *threads < 1 || *threads > runtime.NumCPU():
		return core.Errorf(core.KindUsage, "--threads 1 ile %d arasında olmalı", runtime.NumCPU())
	case *runs < 1 || *runs > 20:
		return core.Errorf(core.KindUsage, "--runs 1 ile 20 arasında olmalı")
	case *timeout <= 0:
		return core.Errorf(core.KindUsage, "--timeout sıfırdan büyük olmalı")
	case *seconds < 1 || *seconds > maxRecordSeconds:
		return core.Errorf(core.KindUsage, "--record-seconds 1 ile %d arasında olmalı", maxRecordSeconds)
	}

	home, err := core.Home()
	if err != nil {
		return err
	}
	w, err := stt.NewWhisper(home)
	if err != nil {
		return err
	}
	o := lab.STTOptions{Source: "file", Language: *lang, Threads: *threads, Runs: *runs, Timeout: *timeout}
	// Model ve referans, kullanıcı boşuna konuşmasın diye kayıttan önce denetlenir.
	if o.Models, err = chooseModels(ctx, w, *models); err != nil {
		return err
	}
	if *reference != "" {
		if o.Reference, err = readText(*reference); err != nil {
			return err
		}
	}
	if *words != "" {
		text, err := readText(*words)
		if err != nil {
			return err
		}
		list, err := config.ParseWords([]byte(text))
		if err != nil {
			return err
		}
		var unsupported, overflow []string
		o.Prompt, unsupported, overflow = stt.WordPrompt(list)
		a.warn(stt.WordWarnings(unsupported, overflow))
	}
	if *rec {
		o.Source = "microphone"
		o.Audio, err = a.record(ctx, time.Duration(*seconds)*time.Second, fromMic(*mic))
	} else {
		o.Audio, err = audio.ReadWAV(*file)
	}
	if err != nil {
		return err
	}

	store := lab.Store{Dir: filepath.Join(home, "lab")}
	list := []lab.Experiment{}
	runErr := lab.RunSTT(ctx, w, diag.Collect(home), o, func(e lab.Experiment) error {
		if err := store.Save(e); err != nil {
			return err
		}
		fmt.Fprintf(a.err, "%s: %s\n", e.Model, e.Status)
		list = append(list, e)
		if a.json {
			return nil
		}
		return a.print(describe(e))
	})
	if a.json && len(list) > 0 {
		a.answered = true
		if err := lab.WriteJSON(a.out, list); err != nil {
			return core.Errorf(core.KindInternal, "çıktı yazılamadı: %w", err)
		}
	}
	return runErr
}

// chooseModels adı verilen modelleri, ad verilmediyse kurulu olanları döndürür.
func chooseModels(ctx context.Context, w *stt.Whisper, list string) ([]string, error) {
	var names []string
	if list != "" {
		for _, n := range strings.Split(list, ",") {
			n = strings.TrimSpace(n)
			if !slices.ContainsFunc(w.Manifest.Models.Files, func(m stt.Model) bool { return m.Name == n }) {
				return nil, core.Errorf(core.KindUsage, "bilinmeyen model %q", n)
			}
			if !slices.Contains(names, n) {
				names = append(names, n)
			}
		}
		return names, nil
	}
	for _, m := range w.Manifest.Models.Files {
		if w.Load(ctx, m.Name) == nil {
			names = append(names, m.Name)
		}
	}
	if ctx.Err() != nil {
		return nil, core.ContextError(ctx)
	}
	if len(names) == 0 {
		return nil, core.Errorf(core.KindNotReady, "kurulu model yok; ayrıntı: echoink doctor")
	}
	return names, nil
}

func readText(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", core.Errorf(core.KindInput, "metin dosyası okunamadı: %w", err)
	}
	return decodeText(data, path)
}

func decodeText(data []byte, source string) (string, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(data) {
		return "", core.Errorf(core.KindInput, "metin UTF-8 değil: %s", source)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return "", core.Errorf(core.KindInput, "metin boş: %s", source)
	}
	return string(data), nil
}

type recorder func(ctx context.Context, stop <-chan struct{}, limit time.Duration) (audio.Clip, error)

// fromMic verilen mikrofondan kaydeder; "" ve "-" Windows varsayılanıdır.
func fromMic(id string) recorder {
	if id == "-" {
		id = ""
	}
	return func(ctx context.Context, stop <-chan struct{}, limit time.Duration) (audio.Clip, error) {
		return audio.RecordFrom(ctx, id, stop, limit)
	}
}

var errInterrupted = errors.New("oturum olayı")

// micCloseWait oturum olayının mikrofonun kapanmasını bekleyeceği en uzun süredir;
// Windows uykudan önce yaklaşık iki saniye tanır.
const micCloseWait = 1500 * time.Millisecond

// record kullanıcı --record verdiğinde mikrofonu açar. Ekran kilitlenir,
// bilgisayar uyur veya oturum değişirse kayıt atılır ve iptal hatası döner.
func (a *app) record(ctx context.Context, limit time.Duration, from recorder) (audio.Clip, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	closed := make(chan struct{})
	unwatch, err := a.watch(func() {
		cancel(errInterrupted)
		select {
		case <-closed:
		case <-time.After(micCloseWait):
		}
	})
	if err != nil {
		fmt.Fprintln(a.err, "Uyarı: ekran kilidi, uyku ve oturum değişimi izlenemiyor; bu durumlarda kayıt kendiliğinden durmaz.")
		unwatch = func() {}
	}
	stop := make(chan struct{})
	go func() { // okuma iptal edilemez; süreç kapanınca biter
		if _, err := bufio.NewReader(a.in).ReadString('\n'); err == nil {
			close(stop)
		}
	}()
	fmt.Fprintf(a.err, "KAYIT SÜRÜYOR (en çok %v). Bitirmek için Enter, iptal için Ctrl+C.\n", limit)
	clip, err := from(ctx, stop, limit)
	close(closed)
	unwatch()
	switch { // kayıt biterken gelen olay ve Ctrl+C de sesi attırır
	case context.Cause(ctx) == errInterrupted:
		return audio.Clip{}, core.Errorf(core.KindCanceled, "ekran kilidi, uyku veya oturum değişimi nedeniyle kayıt iptal edildi; ses atıldı")
	case err != nil:
		return audio.Clip{}, err
	case ctx.Err() != nil:
		return audio.Clip{}, core.ContextError(ctx)
	}
	fmt.Fprintf(a.err, "Kayıt bitti: %.1f sn.\n", clip.Duration().Seconds())
	return clip, nil
}

func describe(e lab.Experiment) string {
	var b strings.Builder
	fmt.Fprintf(&b, "[%s] %s  %s\n", e.ID, e.Model, e.Status)
	if e.Error != nil {
		fmt.Fprintf(&b, "  %s\n\n", e.Error.Message)
		return b.String()
	}
	if e.Output != nil {
		fmt.Fprintf(&b, "  %s\n", e.Output.Text)
	}
	for _, f := range e.Files {
		fmt.Fprintf(&b, "  %s\n", f)
	}
	for _, r := range e.Runs {
		name := "sıcak"
		if r.Phase == "cold" {
			name = "soğuk"
		}
		fmt.Fprintf(&b, "  %s: %v ms (RTF %v)\n", name, r.ElapsedMS, r.RTF)
	}
	if e.TextVaries {
		b.WriteString("  uyarı: çağrılar farklı metin verdi; yukarıdaki metin ilk çağrınındır\n")
	}
	m := e.Metrics
	fmt.Fprintf(&b, "  ses %v ms, model yükleme %v ms, toplam %v ms, tepe bellek %v MB, işlemci %v ms\n  WER %v, CER %v\n\n",
		m.AudioMS, m.LoadMS, m.TotalMS, m.PeakRAMMB, m.CPUMS, m.WER, m.CER)
	return b.String()
}

func (a *app) labExport(args []string) error {
	fs := flag.NewFlagSet("lab export", flag.ContinueOnError)
	format := fs.String("format", "json", "json veya csv")
	output := fs.String("output", "", "yazılacak `dosya`; boşsa stdout")
	if err := a.parse(fs, args); err != nil {
		return ignoreHelp(err)
	}
	write := lab.WriteJSON
	switch *format {
	case "json":
	case "csv":
		write = lab.WriteCSV
	default:
		return core.Errorf(core.KindUsage, "bilinmeyen biçim %q; json veya csv verin", *format)
	}
	if a.json && *format != "json" && *output == "" {
		return core.Errorf(core.KindUsage, "--json, stdout'a yazılan csv ile birlikte kullanılamaz")
	}
	home, err := core.Home()
	if err != nil {
		return err
	}
	list, err := lab.Store{Dir: filepath.Join(home, "lab")}.All()
	if err != nil {
		return err
	}
	var b bytes.Buffer
	if err := write(&b, list); err != nil {
		return core.Errorf(core.KindInternal, "dışa aktarılamadı: %w", err)
	}
	if *output == "" {
		a.answered = true
		return a.print(b.String())
	}
	path, err := filepath.Abs(*output)
	if err == nil {
		err = core.WriteFileAtomic(path, b.Bytes())
	}
	if err != nil {
		return core.Errorf(core.KindInput, "çıktı dosyası yazılamadı: %w", err)
	}
	if a.json {
		return a.writeJSON(map[string]any{"output": path, "experiments": len(list)})
	}
	return a.print(fmt.Sprintf("%d deney yazıldı: %s\n", len(list), path))
}
