// Package voice izinli ses profillerini yerel klasörde saklar.
package voice

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"echoink/internal/audio"
	"echoink/internal/core"
	"echoink/internal/tts"
)

// ConsentStatement kullanıcının onayladığı ve profille saklanan beyandır.
const ConsentStatement = "Bu ses bana ait ya da sahibi, sesinin Echoink ile klonlanmasına bilgilendirilmiş ve açık izin verdi."

const consentEnglish = "This voice is mine, or its owner has given informed and explicit consent to having it cloned with Echoink."

// ConsentText beyanın "tr" (boşsa da) veya "en" metnidir; başka dilde boştur.
func ConsentText(lang string) string {
	switch lang {
	case "", "tr":
		return ConsentStatement
	case "en":
		return consentEnglish
	}
	return ""
}

// Geçici sınırlar; kesin değerler Lab sonuçlarından sonra belirlenir.
const (
	MinSample   = 5 * time.Second
	MaxSample   = 2 * time.Minute
	maxNameRune = 64
	// maxSampleSize 2 dakikalık 192 kHz stereo 32 bit sese yeter.
	maxSampleSize = 200 << 20
	// tempAge geçen kilitsiz biçimdeki yarım eklemenin sahibi ölmüş sayılır; ekleme saniyeler sürer.
	tempAge = time.Hour
)

const (
	profileFile = "profile.json"
	sampleFile  = "sample.wav"
	tempPrefix  = ".tmp-"
	// Bu önekli klasörün sahibi, ekleme sürerken yanındaki ".lock" dosyasını kilitli tutar.
	ownedPrefix = tempPrefix + "kilit-"
)

// Consent açık izin beyanının kaydıdır.
type Consent struct {
	Statement   string    `json:"statement"`
	ConfirmedAt time.Time `json:"confirmed_at"`
}

// Profile bir ses profilidir. Klasör adı üretilmiş kimliktir; kullanıcının
// verdiği ad hiçbir zaman dosya yolu olmaz.
type Profile struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Language  string    `json:"language"`
	Engine    string    `json:"engine"`
	Created   time.Time `json:"created"`
	SampleMS  int64     `json:"sample_ms"`
	SampleSHA string    `json:"sample_sha256"`
	Consent   Consent   `json:"consent"`
	Problem   string    `json:"problem,omitempty"` // doluysa kayıt bozuktur
}

// AddRequest eklenecek profildir.
type AddRequest struct {
	Name     string
	Language string // "tr", "fr", "en" veya "de"
	Sample   string // kopyalanacak WAV dosyası
	Consent  bool   // kullanıcı beyanı açıkça onayladı
	// ConsentLanguage kullanıcıya gösterilen beyanın dilidir (bkz. ConsentText);
	// profille o dildeki metin saklanır.
	ConsentLanguage string
}

// Store profillerin klasörüdür; her profil kendi alt klasöründedir.
type Store struct{ Dir string }

// CheckName adın harf veya rakamla başladığını ve yalnız harf, rakam, boşluk,
// '-' ve '_' içerdiğini denetler.
func CheckName(name string) error {
	ok := name != "" && utf8.RuneCountInString(name) <= maxNameRune && strings.TrimSpace(name) == name
	for i, r := range name {
		letter := unicode.IsLetter(r) || unicode.IsDigit(r)
		ok = ok && (letter || i > 0 && (r == ' ' || r == '-' || r == '_' || unicode.IsMark(r)))
	}
	if !ok {
		return core.Errorf(core.KindUsage, "geçersiz profil adı %q; harf veya rakamla başlamalı, en çok %d karakter olmalı ve yalnız harf, rakam, boşluk, - ve _ içermeli", name, maxNameRune)
	}
	return nil
}

// List profilleri ada göre sıralı döndürür; bozuk kayıt Problem ile bildirilir.
func (s Store) List() ([]Profile, error) {
	list := []Profile{}
	entries, err := os.ReadDir(s.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return list, nil
	}
	if err != nil {
		return nil, core.Errorf(core.KindInternal, "ses profilleri okunamadı: %w", err)
	}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		var p Profile
		data, err := core.ReadFile(filepath.Join(s.Dir, e.Name(), profileFile))
		if err == nil {
			err = json.Unmarshal(data, &p)
		}
		if err == nil {
			err = CheckName(p.Name)
		}
		if err == nil && p.Consent.ConfirmedAt.IsZero() {
			err = errors.New("izin kaydı yok")
		}
		if err != nil {
			p = Profile{Name: e.Name(), Problem: "profil kaydı bozuk: " + err.Error()}
		}
		p.ID = e.Name() // dosyadaki kimliğe değil gerçek klasöre güvenilir
		list = append(list, p)
	}
	slices.SortStableFunc(list, func(a, b Profile) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return list, nil
}

// Find profili adıyla bulur; bozuk kaydı da Problem dolu olarak döndürür.
func (s Store) Find(name string) (Profile, error) {
	list, err := s.List()
	if err != nil {
		return Profile{}, err
	}
	for _, p := range list {
		if strings.EqualFold(p.Name, name) {
			return p, nil
		}
	}
	return Profile{}, core.Errorf(core.KindInput, "ses profili bulunamadı: %q", name)
}

// Get kullanılabilir profili adıyla bulur; büyük-küçük harf ayrımı yapmaz.
func (s Store) Get(name string) (Profile, error) {
	p, err := s.Find(name)
	if err == nil && p.Problem != "" {
		err = core.Errorf(core.KindInput, "%s", p.Problem)
	}
	return p, err
}

// Sample örneğin tam yolunu, dosya eklendiği gibi duruyorsa döndürür.
func (s Store) Sample(p Profile) (string, error) {
	path := filepath.Join(s.Dir, p.ID, sampleFile)
	data, err := os.ReadFile(path)
	if err != nil {
		return "", core.Errorf(core.KindInput, "ses örneği okunamadı: %w", err)
	}
	if digest(data) != p.SampleSHA {
		return "", core.Errorf(core.KindInput, "ses örneği değişmiş veya bozuk; profili silip yeniden ekleyin: %q", p.Name)
	}
	return path, nil
}

func (s Store) checkFree(name, exceptID string) error {
	list, err := s.List()
	if err != nil {
		return err
	}
	for _, p := range list {
		if p.ID != exceptID && strings.EqualFold(p.Name, name) {
			return core.Errorf(core.KindInput, "bu adla bir ses profili var: %q", p.Name)
		}
	}
	return nil
}

// Add örneği denetler ve kopyalar. İzin beyanı yoksa hiçbir şey yazmaz.
func (s Store) Add(r AddRequest) (Profile, error) {
	statement := ConsentText(r.ConsentLanguage)
	if statement == "" {
		return Profile{}, core.Errorf(core.KindUsage, "desteklenmeyen beyan dili %q; seçenekler: tr, en", r.ConsentLanguage)
	}
	if !r.Consent {
		return Profile{}, core.CodedErrorf(core.CodeConsentRequired, core.KindUsage, "açık izin beyanı olmadan ses profili eklenemez. Beyan: %s", statement)
	}
	if err := CheckName(r.Name); err != nil {
		return Profile{}, err
	}
	if !slices.Contains(tts.Languages, r.Language) {
		return Profile{}, core.Errorf(core.KindUsage, "desteklenmeyen profil dili %q; seçenekler: %s", r.Language, strings.Join(tts.Languages, ", "))
	}
	if err := s.checkFree(r.Name, ""); err != nil {
		return Profile{}, err
	}
	clip, data, err := audio.LoadWAVLimited(r.Sample, maxSampleSize, MaxSample)
	if err != nil {
		return Profile{}, err
	}
	if err := clip.Check(); err != nil {
		return Profile{}, err
	}
	if d := clip.Duration(); d < MinSample || d > MaxSample {
		return Profile{}, core.Errorf(core.KindInput, "ses örneği %v ile %v arasında olmalı (bu dosya %.1f sn)", MinSample, MaxSample, d.Seconds())
	}
	now := time.Now().UTC()
	p := Profile{
		ID: core.NewID(), Name: r.Name, Language: r.Language, Engine: "chatterbox", Created: now,
		SampleMS: clip.Duration().Milliseconds(), SampleSHA: digest(data),
		Consent: Consent{Statement: statement, ConfirmedAt: now},
	}
	if err := s.create(p, data); err != nil {
		return Profile{}, core.Errorf(core.KindInternal, "ses profili kaydedilemedi: %w", err)
	}
	return p, nil
}

// create profili geçici klasörde hazırlayıp yerine taşır; yarım profil görünmez.
func (s Store) create(p Profile, sample []byte) error {
	tmp, release, err := s.tempDir(p.ID)
	if err != nil {
		return err
	}
	defer release()
	if err := os.WriteFile(filepath.Join(tmp, sampleFile), sample, 0o600); err != nil {
		return err
	}
	if err := writeProfile(tmp, p); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.Dir, p.ID))
}

// tempDir eklemenin geçici klasörünü açar; önce çökmeden kalanları siler. release
// klasörü siler (taşındıysa bir şey yapmaz) ve kilidi bırakır. Kilit klasörden
// önce alınır, sonra bırakılır; başka bir süreç klasörü hiçbir an sahipsiz görmez.
func (s Store) tempDir(id string) (dir string, release func(), err error) {
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return "", nil, err
	}
	s.CleanTemp()
	dir = filepath.Join(s.Dir, ownedPrefix+id)
	unlock, err := core.LockFile(tempLock(dir), 0)
	if err != nil {
		return "", nil, err
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		unlock()
		return "", nil, err
	}
	return dir, func() { _ = os.RemoveAll(dir); unlock() }, nil
}

func tempLock(dir string) string { return dir + ".lock" }

// CleanTemp süreç yarıda ölünce kalan geçici ekleme klasörlerini, içlerindeki ses
// örneğiyle birlikte siler. Kilidi tutulan klasör süren bir eklemedir, yaşı ne
// olursa olsun ona dokunmaz. Kilit bilmeyen eski sürümün klasörünü ancak tempAge
// geçmişse ve içinde yalnız create'in yazdıkları varsa siler. Tamamlanmış
// profillere bakmaz, klasör oluşturmaz.
func (s Store) CleanTemp() {
	entries, _ := os.ReadDir(s.Dir)
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), ownedPrefix) {
			cleanOwned(filepath.Join(s.Dir, e.Name()))
			continue
		}
		digits, ok := strings.CutPrefix(e.Name(), tempPrefix)
		if !ok || digits == "" || strings.Trim(digits, "0123456789") != "" || !e.IsDir() {
			continue
		}
		dir := filepath.Join(s.Dir, e.Name())
		files, err := os.ReadDir(dir)
		if err != nil || !stale(e) || slices.ContainsFunc(files, func(f fs.DirEntry) bool { return !ownFile(f) || !stale(f) }) {
			continue
		}
		removeOwn(dir, files)
	}
}

// cleanOwned kilidi alınabilen, yani sahibi ölmüş klasörü siler. Kilit alınamazsa
// klasör kalır, sonraki temizlikte yeniden denenir.
func cleanOwned(dir string) {
	unlock, err := core.LockFile(tempLock(dir), 0)
	if err != nil {
		return
	}
	defer unlock()
	files, _ := os.ReadDir(dir)
	removeOwn(dir, files)
}

// removeOwn yalnız create'in yazdığı dosyaları, sonra boş kaldıysa klasörü siler.
func removeOwn(dir string, files []fs.DirEntry) {
	for _, f := range files {
		if ownFile(f) {
			_ = os.Remove(filepath.Join(dir, f.Name()))
		}
	}
	_ = os.Remove(dir) // boş değilse silinmez
}

func stale(e fs.DirEntry) bool {
	st, err := e.Info()
	return err == nil && time.Since(st.ModTime()) > tempAge
}

func ownFile(e fs.DirEntry) bool {
	n := e.Name()
	return e.Type().IsRegular() && (n == sampleFile || n == profileFile ||
		strings.HasPrefix(n, ".echoink-") && strings.HasSuffix(n, ".tmp"))
}

func writeProfile(dir string, p Profile) error {
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return core.WriteFileAtomic(filepath.Join(dir, profileFile), data)
}

// Rename yalnız adı değiştirir; klasör ve izin kaydı aynı kalır.
func (s Store) Rename(from, to string) (Profile, error) {
	if err := CheckName(to); err != nil {
		return Profile{}, err
	}
	p, err := s.Get(from)
	if err != nil {
		return Profile{}, err
	}
	if err := s.checkFree(to, p.ID); err != nil {
		return Profile{}, err
	}
	p.Name = to
	if err := writeProfile(filepath.Join(s.Dir, p.ID), p); err != nil {
		return Profile{}, core.Errorf(core.KindInternal, "ses profili kaydedilemedi: %w", err)
	}
	return p, nil
}

// Remove profili ve ses örneğini kalıcı olarak siler; bozuk kayıt da silinebilir.
func (s Store) Remove(name string) error {
	p, err := s.Find(name)
	if err != nil {
		return err
	}
	// p.ID klasör listesinden gelir; Dir dışına çıkamaz.
	if err := os.RemoveAll(filepath.Join(s.Dir, p.ID)); err != nil {
		return core.Errorf(core.KindInternal, "ses profili tamamen silinemedi: %w", err)
	}
	return nil
}

func digest(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
