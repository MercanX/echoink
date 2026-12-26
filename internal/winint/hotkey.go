// Package winint Windows ile bütünleşmeyi içerir: genel kısayol, sistem tepsisi,
// pano, başka uygulamaya metin aktarma ve açılışta başlatma.
package winint

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Kısayol değiştiricileri; değerler RegisterHotKey'in MOD_* değerleridir.
const (
	ModAlt   = 1
	ModCtrl  = 2
	ModShift = 4
	ModWin   = 8
)

var (
	// ErrHotkeyInvalid yazılan kısayol anlaşılamadığında döner.
	ErrHotkeyInvalid = errors.New("geçersiz kısayol")
	// ErrHotkeyTaken kısayolu başka bir uygulama kullanırken döner.
	ErrHotkeyTaken = errors.New("kısayol başka bir uygulama tarafından kullanılıyor")
)

// Hotkey genel kısayoldur; Key bir sanal tuş kodudur.
type Hotkey struct {
	Mods uint32
	Key  uint32
}

var (
	modNames = []struct {
		mod  uint32
		name string
	}{{ModCtrl, "Ctrl"}, {ModAlt, "Alt"}, {ModShift, "Shift"}, {ModWin, "Win"}}

	namedKeys = map[string]uint32{
		"Space": 0x20, "PageUp": 0x21, "PageDown": 0x22, "End": 0x23, "Home": 0x24, "Insert": 0x2D, "Pause": 0x13,
	}
)

// ParseHotkey "Ctrl+Alt+Space" gibi bir yazıyı çözer. F1-F24 dışındaki tuşlar
// Ctrl, Alt veya Win ister; yoksa kısayol sıradan yazmayı bozardı.
func ParseHotkey(s string) (Hotkey, error) {
	var h Hotkey
	bad := fmt.Errorf("%w: %q", ErrHotkeyInvalid, s)
	parts := strings.Split(s, "+")
	for i, p := range parts {
		p = strings.TrimSpace(p)
		if i == len(parts)-1 {
			h.Key = parseKey(p)
			break
		}
		var mod uint32
		for _, m := range modNames {
			if strings.EqualFold(p, m.name) {
				mod = m.mod
			}
		}
		if mod == 0 || h.Mods&mod != 0 {
			return Hotkey{}, bad
		}
		h.Mods |= mod
	}
	function := h.Key >= 0x70 && h.Key <= 0x87
	if h.Key == 0 || !function && h.Mods&(ModCtrl|ModAlt|ModWin) == 0 {
		return Hotkey{}, bad
	}
	return h, nil
}

func parseKey(p string) uint32 {
	for name, vk := range namedKeys {
		if strings.EqualFold(p, name) {
			return vk
		}
	}
	if len(p) == 1 {
		c := p[0]
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		if c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			return uint32(c)
		}
		return 0
	}
	if p != "" && (p[0] == 'F' || p[0] == 'f') {
		if n, err := strconv.Atoi(p[1:]); err == nil && n >= 1 && n <= 24 {
			return uint32(0x70 + n - 1)
		}
	}
	return 0
}

func (h Hotkey) String() string {
	var parts []string
	for _, m := range modNames {
		if h.Mods&m.mod != 0 {
			parts = append(parts, m.name)
		}
	}
	key := string(rune(h.Key))
	if h.Key >= 0x70 && h.Key <= 0x87 {
		key = fmt.Sprintf("F%d", h.Key-0x70+1)
	}
	for name, vk := range namedKeys {
		if vk == h.Key {
			key = name
		}
	}
	return strings.Join(append(parts, key), "+")
}
