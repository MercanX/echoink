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

	mu    sync.Mutex // ayar dosyasını, inUse'u ve silmeyi korur
	inUse map[string]int
}

func newSounds(home string) *sounds {
	return &sounds{home: home, now: time.Now, remove: os.Remove, inUse: map[string]int{}}
}

func (s *sounds) dir() string  { return filepath.Join(s.home, "output", "desktop") }
func (s *sounds) file() string { return filepath.Join(s.home, "config", "sounds.json") }

// hold dosyayı bırakılana kadar silinmekten korur (çalan, üretilen, kopyalanan).
func (s *sounds) hold(name string) (release func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.inUse[name]++
	return sync.OnceFunc(func() {
		s.mu.Lock()
		defer s.mu.Unlock()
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
		made, ok := soundTime(e.Name())
		if !ok || !e.Type().IsRegular() {
			continue
		}
		st, err := e.Info()
		if err != nil || !st.Mode().IsRegular() {
			continue // bu arada silindi veya değişti
		}
		x := sound{Name: e.Name(), Made: made, Modified: st.ModTime(), Size: st.Size()}
		if durations {
			x.Duration = audio.FileDuration(filepath.Join(s.dir(), x.Name))
		}
		out = append(out, x)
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
	if _, ok := soundTime(name); !ok {
		return core.Errorf(core.KindInput, "uygulamanın sesi değil: %s", name)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.inUse[name] > 0 {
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

// prefs ayarı okur. Dosya yoksa soru sorulmamış varsayılan döner; okunamaz veya
// geçersizse hata döner ve otomatik silme çalışmaz.
func (s *sounds) prefs() (soundPrefs, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(s.file())
	if errors.Is(err, fs.ErrNotExist) {
		return soundPrefs{KeepHours: defaultKeepHours}, nil
	}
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
		return soundPrefs{}, core.Errorf(core.KindInput, "otomatik silme ayarı okunamadı (%s): %w", s.file(), err)
	}
	return soundPrefs{*v.KeepHours, *v.Asked, *v.Excluded}, nil
}

func (s *sounds) savePrefs(p soundPrefs) error {
	if p.Excluded == nil {
		p.Excluded = []string{}
	}
	data, err := json.MarshalIndent(map[string]any{"keep_hours": p.KeepHours, "asked": p.Asked, "excluded": p.Excluded}, "", "  ")
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err = os.MkdirAll(filepath.Dir(s.file()), 0o700); err == nil {
		err = core.WriteFileAtomic(s.file(), append(data, '\n'))
	}
	if err != nil {
		return core.Errorf(core.KindInternal, "otomatik silme ayarı kaydedilemedi: %w", err)
	}
	return nil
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

// clean süresi dolan sesleri siler. Ayar her seferinde diskten okunur; okunamazsa
// hiçbir şey silinmez.
func (s *sounds) clean(ctx context.Context) (removal, error) {
	p, err := s.prefs()
	if err != nil || !p.Asked || p.KeepHours == 0 {
		return removal{}, err
	}
	list, err := s.list(false)
	if err != nil {
		return removal{}, err
	}
	return s.delete(ctx, s.expired(list, p)), nil
}

// inside path'in bu klasörde olup olmadığını söyler; kopya buraya yazılmaz, yoksa
// o da otomatik silinebilir.
func (s *sounds) inside(path string) bool {
	a, errA := os.Stat(filepath.Dir(path))
	b, errB := os.Stat(s.dir())
	return errA == nil && errB == nil && os.SameFile(a, b)
}
