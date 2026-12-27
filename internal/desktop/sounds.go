package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"echoink/internal/audio"
	"echoink/internal/core"
)

const (
	soundPrefix = "echoink-"
	soundLayout = "20060102-150405"
	soundExt    = ".wav"

	// Worker üretirken <ad>.wav.partial yazar; uygulama ve worker birlikte aniden
	// kapanırsa dosya kalır. En uzun üretim 3 saattir, 1 günlük dosya sahipsizdir.
	partialExt  = ".partial"
	partialKeep = 24 // saat

	// clockJump saatin gerçek geçen süreden bu kadar sapması sıçrama sayılır;
	// olağan eşitleme düzeltmeleri çok daha küçüktür.
	clockJump = 5 * time.Minute
)

// keepHours otomatik silme seçenekleridir; 0 kapalıdır.
var keepHours = []int{0, 3, 12, 24, 72, 168}

const defaultKeepHours = 72

var (
	errSoundBusy  = errors.New("ses kullanılıyor")
	errSoundsPath = errors.New("ses klasörü normal bir klasör değil")
)

func soundName(t time.Time) string { return soundPrefix + t.Format(soundLayout) + soundExt }

// soundTime addan üretim zamanını okur. Uygulamanın verdiği adla birebir aynı
// olmayan ad kabul edilmez.
func soundTime(name string) (time.Time, bool) {
	s, ok := strings.CutPrefix(name, soundPrefix)
	if s, ok2 := strings.CutSuffix(s, soundExt); ok && ok2 && len(s) == len(soundLayout) {
		t, err := time.ParseInLocation(soundLayout, s, time.Local)
		return t, err == nil
	}
	return time.Time{}, false
}

// soundPrefs otomatik silme ayarıdır (config\sounds.json). desktop.json'dan
// ayrıdır: biri bozulunca diğeri kaybolmaz.
type soundPrefs struct {
	KeepHours int
	// Asked ilk açılış sorusu yanıtlandıysa doğrudur; öncesinde otomatik silme çalışmaz.
	Asked bool
	// Excluded kullanıcının otomatik silme dışında bıraktığı eski seslerdir.
	Excluded []string
	// Lost dosyaya yazılmaz: kayıtlı ayarda soru yanıtsızsa ayar bozulmuş ve
	// Excluded kurtarılamamıştır; soru bunu söyler.
	Lost bool
}

// exclude sesleri otomatik silme dışında bırakır.
func (p *soundPrefs) exclude(list []sound) {
	for _, x := range list {
		if !slices.Contains(p.Excluded, x.Name) {
			p.Excluded = append(p.Excluded, x.Name)
		}
	}
}

// sound listedeki bir dosyadır.
type sound struct {
	Name     string
	Made     time.Time // addaki üretim zamanı
	Modified time.Time
	Size     int64
	Duration time.Duration // başlık bozuksa 0
}

// expires sesin otomatik silineceği andır. Addaki ve dosyadaki zamandan geç olanı
// sayılır: saat değişse de ses erken silinmez.
func (s sound) expires(keep int) time.Time {
	from := s.Made
	if s.Modified.After(from) {
		from = s.Modified
	}
	return from.Add(time.Duration(keep) * time.Hour)
}

// sounds masaüstünde üretilen seslerin klasörüdür (output\desktop). Yalnız orada
// doğrudan duran, adı uygulamanın kalıbına uyan normal dosyalar görülür ve silinir.
type sounds struct {
	home   string
	now    func() time.Time
	remove func(path string) error
	// passed iki an arasında gerçekten geçen süredir. Go'nun tekdüze saatini
	// kullanır: sistem saati değişince değişmez, Windows'ta uykuyu da sayar.
	passed func(from, to time.Time) time.Duration

	mu    sync.Mutex // ayar dosyasını, inUse'u, saat denetimini ve silmeyi korur
	inUse map[string]int
	seen  time.Time // saatin son denetlendiği an
	// jumps görülen saat sıçramalarının, trusted kullanıcının saati onayladığı
	// andaki sayısıdır; farklılarsa sormadan silinmez.
	jumps, trusted int
}

func newSounds(home string) *sounds {
	return &sounds{home: home, now: time.Now, remove: os.Remove, inUse: map[string]int{}, seen: time.Now(),
		passed: func(from, to time.Time) time.Duration { return to.Sub(from) }}
}

func (s *sounds) dir() string  { return filepath.Join(s.home, "output", "desktop") }
func (s *sounds) file() string { return filepath.Join(s.home, "config", "sounds.json") }

// spare ayarın son sağlam kopyasıdır.
func (s *sounds) spare() string { return s.file() + ".bak" }

// look sistem saatinin son denetimden beri sıçrayıp sıçramadığına bakar; s.mu tutulur.
func (s *sounds) look() {
	now := s.now()
	wall := now.Round(0).Sub(s.seen.Round(0)) // Round(0) tekdüze saati atar
	if (wall - s.passed(s.seen, now)).Abs() > clockJump {
		s.jumps++
	}
	s.seen = now
}

// clock saati denetler; ok değilse sıçramadan sonra kullanıcıya sorulmamıştır.
func (s *sounds) clock() (jump int, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.look()
	return s.jumps, s.jumps == s.trusted
}

// trust kullanıcının jump numaralı sıçrama için verdiği yanıtı kaydeder.
func (s *sounds) trust(jump int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.trusted = jump
}

// hold dosyayı bırakılana kadar silinmekten korur (çalan, üretilen, kopyalanan).
// Saat de denetlenir: ses, taramalar arasında yanlış saatle üretilmiş olabilir.
func (s *sounds) hold(name string) (release func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.look()
	s.inUse[name]++
	return sync.OnceFunc(func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.look()
		if s.inUse[name]--; s.inUse[name] == 0 {
			delete(s.inUse, name)
		}
	})
}

// check klasörün kendisinin veya üstünün başka yere bağlanmadığını doğrular;
// klasör yoksa fs.ErrNotExist döner.
func (s *sounds) check() error {
	for _, dir := range []string{filepath.Dir(s.dir()), s.dir()} {
		st, err := os.Lstat(dir)
		if err != nil {
			return err
		}
		if st.Mode().Type() != fs.ModeDir { // bağlantı ve junction burada elenir
			return core.Errorf(core.KindInput, "%w: %s", errSoundsPath, dir)
		}
	}
	return nil
}

// list sesleri en yenisi başta döndürür; süreyi yalnız durations istenirse okur.
func (s *sounds) list(durations bool) ([]sound, error) {
	out, err := s.scan(soundTime)
	if durations {
		for i := range out {
			out[i].Duration = audio.FileDuration(filepath.Join(s.dir(), out[i].Name))
		}
	}
	return out, err
}

// leftovers yarıda kesilen üretimlerden kalmış, en az 1 günlük dosyalardır.
func (s *sounds) leftovers() ([]string, error) {
	list, err := s.scan(func(name string) (time.Time, bool) {
		own, ok := strings.CutSuffix(name, partialExt)
		made, ok2 := soundTime(own)
		return made, ok && ok2
	})
	var names []string
	for _, x := range list {
		if !s.now().Before(x.expires(partialKeep)) {
			names = append(names, x.Name)
		}
	}
	return names, err
}

// scan klasörde doğrudan duran, adını parse'ın kabul ettiği normal dosyaları döndürür.
func (s *sounds) scan(parse func(name string) (time.Time, bool)) ([]sound, error) {
	err := s.check()
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(s.dir())
	if err != nil {
		return nil, err
	}
	var out []sound
	for _, e := range entries {
		made, ok := parse(e.Name())
		if !ok || !e.Type().IsRegular() {
			continue
		}
		st, err := e.Info()
		if err != nil || !st.Mode().IsRegular() {
			continue // bu arada silindi veya değişti
		}
		out = append(out, sound{Name: e.Name(), Made: made, Modified: st.ModTime(), Size: st.Size()})
	}
	slices.SortFunc(out, func(a, b sound) int { return strings.Compare(b.Name, a.Name) }) // ad zamandır
	return out, nil
}

// removal silme işinin sonucudur.
type removal struct {
	removed []string
	busy    []string // çalan, üretilen veya kopyalanan
	failed  []string
	err     error // ilk hata

	// unsure saat sıçradığı için silinmeyip sorulacak seslerdir; jump sıçramanın numarasıdır.
	unsure []string
	jump   int
}

// delete adları tek tek siler; silinemeyen diğerlerini durdurmaz.
func (s *sounds) delete(ctx context.Context, names []string) (r removal) {
	for _, name := range names {
		if ctx.Err() != nil {
			return r
		}
		switch err := s.deleteOne(name); {
		case err == nil:
			r.removed = append(r.removed, name)
		case errors.Is(err, errSoundBusy):
			r.busy = append(r.busy, name)
		default:
			r.failed = append(r.failed, name)
			if r.err == nil {
				r.err = err
			}
		}
	}
	return r
}

func (s *sounds) deleteOne(name string) error {
	own := strings.TrimSuffix(name, partialExt) // yarım dosya sesinin adıyla korunur
	if _, ok := soundTime(own); !ok {
		return core.Errorf(core.KindInput, "uygulamanın sesi değil: %s", name)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.inUse[own] > 0 {
		return errSoundBusy
	}
	if err := s.check(); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	path := filepath.Join(s.dir(), name)
	st, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil // kullanıcı Gezgin'den silmiş
	}
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return core.Errorf(core.KindInput, "normal bir dosya değil: %s", name)
	}
	return s.remove(path)
}

// prefs ayarı okur. Dosya hiç yazılmamışsa soru sorulmamış varsayılan döner;
// okunamaz, geçersiz veya kopyası dururken kaybolmuşsa hata döner ve otomatik
// silme çalışmaz.
func (s *sounds) prefs() (soundPrefs, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.read(s.file())
	if errors.Is(err, fs.ErrNotExist) {
		if _, spareErr := os.Lstat(s.spare()); errors.Is(spareErr, fs.ErrNotExist) {
			return soundPrefs{KeepHours: defaultKeepHours}, nil
		}
	}
	return p, err
}

// known bilinen son ayardır: dosya, o okunamazsa kopyası, o da yoksa soru
// sorulmamış varsayılan. Yalnız kullanıcı ayarı yeniden kaydederken kullanılır.
func (s *sounds) known() soundPrefs {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastGood()
}

func (s *sounds) lastGood() soundPrefs {
	for _, path := range []string{s.file(), s.spare()} {
		if p, err := s.read(path); err == nil {
			return p
		}
	}
	return soundPrefs{KeepHours: defaultKeepHours}
}

func (s *sounds) read(path string) (soundPrefs, error) {
	data, err := os.ReadFile(path)
	// Eksik alan varsayılan sayılmaz: yarım dosya eski sesleri sildirmesin.
	var v struct {
		KeepHours *int      `json:"keep_hours"`
		Asked     *bool     `json:"asked"`
		Excluded  *[]string `json:"excluded"`
	}
	if err == nil {
		d := json.NewDecoder(bytes.NewReader(data))
		if err = d.Decode(&v); err == nil && d.More() {
			err = errors.New("dosyanın sonunda fazladan veri var")
		}
	}
	if err == nil && (v.KeepHours == nil || v.Asked == nil || v.Excluded == nil || !slices.Contains(keepHours, *v.KeepHours) ||
		slices.ContainsFunc(*v.Excluded, func(n string) bool { _, ok := soundTime(n); return !ok })) {
		err = errors.New("alan eksik veya geçersiz")
	}
	if err != nil {
		return soundPrefs{}, core.Errorf(core.KindInput, "otomatik silme ayarı okunamadı (%s): %w", path, err)
	}
	return soundPrefs{KeepHours: *v.KeepHours, Asked: *v.Asked, Excluded: *v.Excluded, Lost: !*v.Asked}, nil
}

// change bilinen son ayarı fn ile değiştirip kaydeder. Okuma ve yazma tek
// kilittedir: aynı anda yapılan iki değişiklik birbirini ezmez.
func (s *sounds) change(fn func(p *soundPrefs)) (soundPrefs, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.lastGood()
	fn(&p)
	if p.Excluded == nil {
		p.Excluded = []string{}
	}
	data, err := json.MarshalIndent(map[string]any{"keep_hours": p.KeepHours, "asked": p.Asked, "excluded": p.Excluded}, "", "  ")
	if err != nil {
		return p, err
	}
	data = append(data, '\n')
	if err = os.MkdirAll(filepath.Dir(s.file()), 0o700); err == nil {
		// Önce kopya: yarıda kesilirse kopya eski kalıp ayrılan sesleri unutmaz.
		if err = core.WriteFileAtomic(s.spare(), data); err == nil {
			err = core.WriteFileAtomic(s.file(), data)
		}
	}
	if err != nil {
		return p, core.Errorf(core.KindInternal, "otomatik silme ayarı kaydedilemedi: %w", err)
	}
	return p, nil
}

// ensureSpare sağlam ayarın sağlam kopyası yoksa (ör. önceki sürümden) yazar.
// Yazılamaması silmeyi etkilemez; o durumda soru listenin kaybolduğunu söyler.
func (s *sounds) ensureSpare() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.read(s.spare()); err == nil {
		return
	}
	if _, err := s.read(s.file()); err != nil {
		return
	}
	if data, err := os.ReadFile(s.file()); err == nil {
		_ = core.WriteFileAtomic(s.spare(), data)
	}
}

// expired p ile şu anda otomatik silinecek adlardır.
func (s *sounds) expired(list []sound, p soundPrefs) []string {
	var names []string
	for _, x := range list {
		if p.Asked && p.KeepHours > 0 && !slices.Contains(p.Excluded, x.Name) && !s.now().Before(x.expires(p.KeepHours)) {
			names = append(names, x.Name)
		}
	}
	return names
}

// deleteExpired names'ten hâlâ süresi dolmuş olanları siler. names kullanıcının
// onayladığı seslerdir; onay sırasında süresi dolan başkaları silinmez.
func (s *sounds) deleteExpired(ctx context.Context, names []string) (removal, error) {
	p, err := s.prefs()
	if err != nil {
		return removal{}, err
	}
	list, err := s.list(false)
	if err != nil {
		return removal{}, err
	}
	due := slices.DeleteFunc(s.expired(list, p), func(n string) bool { return !slices.Contains(names, n) })
	return s.delete(ctx, due), nil
}

// clean süresi dolan sesleri ve sahipsiz yarım dosyaları siler. Ayar her seferinde
// diskten okunur; okunamazsa hiçbir şey silinmez. Saat sıçradıysa da silinmez,
// süresi dolmuş görünenler unsure olarak döner.
func (s *sounds) clean(ctx context.Context) (removal, error) {
	p, err := s.prefs()
	if err != nil || !p.Asked || p.KeepHours == 0 {
		return removal{}, err
	}
	list, err := s.list(false)
	if err != nil {
		return removal{}, err
	}
	due := s.expired(list, p)
	left, err := s.leftovers()
	if err != nil {
		return removal{}, err
	}
	// Saate adlar belirlendikten sonra bakılır; aradaki sıçrama da görülür.
	if jump, ok := s.clock(); !ok {
		return removal{unsure: due, jump: jump}, nil
	}
	return s.delete(ctx, append(due, left...)), nil
}

// inside path'in bu klasörde olup olmadığını söyler; kopya buraya yazılmaz, yoksa
// o da otomatik silinebilir.
func (s *sounds) inside(path string) bool {
	a, errA := os.Stat(filepath.Dir(path))
	b, errB := os.Stat(s.dir())
	return errA == nil && errB == nil && os.SameFile(a, b)
}
