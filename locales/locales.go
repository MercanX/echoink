// Package locales arayüz metinlerini içerir. Yeni dil için aynı anahtarlarla bir
// <dil>.json dosyası eklenir ve Languages listesine yazılır.
package locales

import (
	"embed"
	"encoding/json"
	"fmt"
)

//go:embed *.json
var files embed.FS

// Languages kullanılabilir arayüz dilleridir.
var Languages = []string{"tr", "en"}

// Load bir dilin metinlerini okur.
func Load(lang string) (map[string]string, error) {
	data, err := files.ReadFile(lang + ".json")
	if err != nil {
		return nil, fmt.Errorf("arayüz dili yok: %q", lang)
	}
	texts := map[string]string{}
	if err := json.Unmarshal(data, &texts); err != nil {
		return nil, fmt.Errorf("dil dosyası bozuk (%s): %w", lang, err)
	}
	return texts, nil
}
