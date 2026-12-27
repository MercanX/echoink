// Package config kullanıcı ayarlarını ve teknik kelime listesini saklar.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"echoink/internal/core"
	"echoink/internal/stt"
	"echoink/internal/tts"
)

// Settings kalıcı ayarlardır.
type Settings struct {
	Language  string `json:"language"`   // "tr", "fr", "en", "de" veya "auto"
	STTModel  string `json:"stt_model"`  // ör. "base"
	TTSDevice string `json:"tts_device"` // "cuda" veya "cpu"
	Voice     string `json:"voice"`      // ses profili adı; boşsa motorun kendi sesi

	Microphone string `json:"microphone"`  // audio.Device.ID; boşsa Windows'un varsayılanı
	STTThreads int    `json:"stt_threads"` // whisper iş parçacığı; 0 ise uygulama seçer
}

// maxThreads yalnız bozuk değeri ayıklar; makinenin çekirdek sayısına app bakar,
// çünkü ayar dosyası daha güçlü bir bilgisayardan gelmiş olabilir.
const maxThreads = 1024

// Default geçici varsayılanlardır; STT modeli ve aygıt ECH-004'te kesinleşir.
func Default() Settings {
	return Settings{Language: "tr", STTModel: "base", TTSDevice: tts.DeviceCUDA}
}

// Validate seçeneklerin geçerli olduğunu denetler; model ve profilin var olup
// olmadığına bakmaz.
func (s Settings) Validate() error {
	switch {
	case !slices.Contains(stt.Languages, s.Language):
		return core.Errorf(core.KindUsage, "desteklenmeyen dil %q; seçenekler: %s", s.Language, strings.Join(stt.Languages, ", "))
	case s.STTModel == "":
		return core.Errorf(core.KindUsage, "STT modeli boş olamaz")
	case !slices.Contains(tts.Devices, s.TTSDevice):
		return core.Errorf(core.KindUsage, "desteklenmeyen TTS aygıtı %q; seçenekler: %s", s.TTSDevice, strings.Join(tts.Devices, ", "))
	case s.STTThreads < 0 || s.STTThreads > maxThreads:
		return core.CodedErrorf(core.CodeThreadsInvalid, core.KindUsage, "geçersiz iş parçacığı sayısı %d", s.STTThreads)
	}
	return nil
}

// Store ayar klasörüdür.
type Store struct{ Dir string }

func (s Store) file() string { return filepath.Join(s.Dir, "settings.json") }

// WordsFile her satırında bir kelime olan UTF-8 dosyadır; # ile başlayan satır açıklamadır.
func (s Store) WordsFile() string { return filepath.Join(s.Dir, "words.txt") }

// Load ayarları okur; dosyada olmayan alanlar varsayılan değeri alır. Bozuk
// dosya sessizce varsayılana çevrilmez.
func (s Store) Load() (Settings, error) {
	v := Default()
	data, err := core.ReadFile(s.file())
	if errors.Is(err, fs.ErrNotExist) {
		return v, nil
	}
	if err != nil { // içerik bozuk olmayabilir; sıfırlama önerilmez
		return Settings{}, core.Errorf(core.KindInput, "ayar dosyası açılamadı: %w", err)
	}
	err = json.Unmarshal(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")), &v)
	if err == nil {
		err = v.Validate()
	}
	if err != nil {
		return Settings{}, core.Errorf(core.KindInput, "ayar dosyası bozuk (%s): %w. Dosyayı düzeltin veya 'echoink settings reset' ile varsayılana dönün", s.file(), err)
	}
	return v, nil
}

// lockWait kısa süren bir ayar yazmasını beklemeye yeter.
const lockWait = 5 * time.Second

func (s Store) lock() (func(), error) {
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return nil, core.Errorf(core.KindInternal, "ayar klasörü oluşturulamadı: %w", err)
	}
	return core.LockFile(filepath.Join(s.Dir, "settings.lock"), lockWait)
}

// Update güncel ayarları okur, fn ile değiştirir ve kaydeder; araya başka bir
// Update veya Reset giremez, başka süreçteki de. Dosya bozuksa veya fn hata
// dönerse hiçbir şey yazılmaz. fn iki kez çağrılır: önce kilitsiz denenir, böylece
// başarısız değişiklik klasör oluşturmaz; bu yüzden yan etkisi olmamalıdır.
func (s Store) Update(fn func(*Settings) error) (Settings, error) {
	change := func() (Settings, error) {
		v, err := s.Load()
		if err == nil {
			err = fn(&v)
		}
		if err == nil {
			err = v.Validate()
		}
		return v, err
	}
	if _, err := change(); err != nil {
		return Settings{}, err
	}
	unlock, err := s.lock()
	if err != nil {
		return Settings{}, err
	}
	defer unlock()
	v, err := change()
	if err == nil {
		err = s.Save(v)
	}
	if err != nil {
		return Settings{}, err
	}
	return v, nil
}

// Reset varsayılan ayarları yazar. Eski dosya silinmez, yedeğe taşınır; backup
// yedeğin yoludur, dosya yoksa boştur.
func (s Store) Reset() (v Settings, backup string, err error) {
	unlock, err := s.lock()
	if err != nil {
		return Settings{}, "", err
	}
	defer unlock()
	backup = filepath.Join(s.Dir, "settings-"+core.NewID()+".bak")
	if err := core.Rename(s.file(), backup); errors.Is(err, fs.ErrNotExist) {
		backup = ""
	} else if err != nil {
		return Settings{}, "", core.Errorf(core.KindInternal, "eski ayar dosyası yedeklenemedi: %w", err)
	}
	v = Default()
	return v, backup, s.Save(v)
}

// Save ayarları denetler ve var olan dosyaya bakmadan yazar; değişiklik için
// Update kullanılır.
func (s Store) Save(v Settings) error {
	if err := v.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err == nil {
		err = s.write(s.file(), append(data, '\n'))
	}
	if err != nil {
		return core.Errorf(core.KindInternal, "ayarlar kaydedilemedi: %w", err)
	}
	return nil
}

func (s Store) write(path string, data []byte) error {
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	return core.WriteFileAtomic(path, data)
}

// Words kelime listesini okur; dosya yoksa liste boştur.
func (s Store) Words() ([]string, error) {
	data, err := core.ReadFile(s.WordsFile())
	if errors.Is(err, fs.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, core.Errorf(core.KindInput, "kelime listesi okunamadı: %w", err)
	}
	return ParseWords(data)
}

// ParseWords kelime dosyasının içeriğini çözer.
func ParseWords(data []byte) ([]string, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(data) {
		return nil, core.Errorf(core.KindInput, "kelime listesi UTF-8 değil")
	}
	words := []string{}
	for _, l := range strings.Split(string(data), "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") && !slices.Contains(words, l) {
			words = append(words, l)
		}
	}
	return words, nil
}

// SaveWords listeyi yazar.
func (s Store) SaveWords(words []string) error {
	var b strings.Builder
	for _, w := range words {
		w = strings.TrimSpace(w)
		if strings.ContainsAny(w, "\r\n") || strings.HasPrefix(w, "#") {
			return core.Errorf(core.KindUsage, "geçersiz kelime %q", w)
		}
		if w != "" {
			b.WriteString(w + "\n")
		}
	}
	if err := s.write(s.WordsFile(), []byte(b.String())); err != nil {
		return core.Errorf(core.KindInternal, "kelime listesi kaydedilemedi: %w", err)
	}
	return nil
}
