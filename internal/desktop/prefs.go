package desktop

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"echoink/internal/core"
	"echoink/internal/winint"
	"echoink/locales"
)

const (
	modeHold   = "hold"
	modeToggle = "toggle"
)

// prefs yalnız masaüstünü ilgilendiren ayarlardır (config\desktop.json). Motor
// ayarları internal/app'tedir.
type prefs struct {
	UILanguage string `json:"ui_language"`
	Hotkey     string `json:"hotkey"`
	Mode       string `json:"mode"`       // "hold" veya "toggle"
	AutoPaste  bool   `json:"auto_paste"` // kapalıysa metin yalnız önizlemeye gider
}

// defaultPrefs geçici varsayılanlardır.
func defaultPrefs() prefs {
	return prefs{UILanguage: "tr", Hotkey: "Ctrl+Alt+Space", Mode: modeHold}
}

func (p prefs) validate() error {
	if _, err := winint.ParseHotkey(p.Hotkey); err != nil {
		return err
	}
	if !slices.Contains(locales.Languages, p.UILanguage) || p.Mode != modeHold && p.Mode != modeToggle {
		return core.Errorf(core.KindInput, "masaüstü ayarı geçersiz")
	}
	return nil
}

func prefsFile(home string) string { return filepath.Join(home, "config", "desktop.json") }

// loadPrefs dosya yoksa varsayılanı, bozuksa varsayılanla birlikte hatayı döndürür.
func loadPrefs(home string) (prefs, error) {
	p := defaultPrefs()
	data, err := os.ReadFile(prefsFile(home))
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &p)
	}
	if err == nil {
		err = p.validate()
	}
	if err != nil {
		return defaultPrefs(), core.Errorf(core.KindInput, "ayar dosyası okunamadı (%s): %w", prefsFile(home), err)
	}
	return p, nil
}

func savePrefs(home string, p prefs) error {
	if err := p.validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err == nil {
		err = os.MkdirAll(filepath.Dir(prefsFile(home)), 0o700)
	}
	if err == nil {
		err = core.WriteFileAtomic(prefsFile(home), append(data, '\n'))
	}
	if err != nil {
		return core.Errorf(core.KindInternal, "ayarlar kaydedilemedi: %w", err)
	}
	return nil
}
