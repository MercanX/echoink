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
	"unicode/utf8"

	"echoink/internal/core"
	"echoink/internal/stt"
	"echoink/internal/tts"
)

// Settings kalıcı ayarlardır.
type Settings struct {
	Language  string `json:"language"`   // "tr", "fr", "en" veya "auto"
	STTModel  string `json:"stt_model"`  // ör. "base"
	TTSDevice string `json:"tts_device"` // "cuda" veya "cpu"
	Voice     string `json:"voice"`      // ses profili adı; boşsa motorun kendi sesi
}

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
	data, err := os.ReadFile(s.file())
	if errors.Is(err, fs.ErrNotExist) {
		return v, nil
	}
	if err == nil {
		err = json.Unmarshal(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")), &v)
	}
	if err == nil {
		err = v.Validate()
	}
	if err != nil {
		return Settings{}, core.Errorf(core.KindInput, "ayar dosyası okunamadı (%s): %w", s.file(), err)
	}
	return v, nil
}

// Save ayarları denetler ve yazar.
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
	data, err := os.ReadFile(s.WordsFile())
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
