package stt

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"echoink/internal/core"
)

//go:embed manifest.json
var manifestJSON []byte

// File SHA-256 ile sabitlenmiş dosyadır; Path kurulum klasörüne göredir.
type File struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// Model sabitlenmiş çok dilli modeldir.
type Model struct {
	Name string `json:"name"`
	File
}

// Manifest hangi motor ve model dosyalarının kabul edildiğini belirler.
// Listede olmayan veya özeti tutmayan dosya çalıştırılmaz.
type Manifest struct {
	Engine struct {
		Version string `json:"version"`
		Source  string `json:"source"`
		License string `json:"license"`
		Files   []File `json:"files"` // ilki çalıştırılan programdır, diğerleri DLL'lerdir
	} `json:"engine"`
	Models struct {
		Source  string  `json:"source"`
		License string  `json:"license"`
		Files   []Model `json:"files"`
	} `json:"models"`
}

// DefaultManifest uygulamaya gömülü listeyi döndürür.
func DefaultManifest() (Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(manifestJSON, &m); err != nil {
		return m, core.Errorf(core.KindInternal, "gömülü manifest okunamadı: %w", err)
	}
	return m, nil
}

func (m Manifest) model(name string) (Model, bool) {
	for _, x := range m.Models.Files {
		if x.Name == name {
			return x, true
		}
	}
	return Model{}, false
}

var errMismatch = errors.New("dosya bozuk veya farklı sürüm (SHA-256 uyuşmuyor)")

// verifyFile dosyanın varlığını ve SHA-256 özetini denetler.
func verifyFile(ctx context.Context, dir string, f File) error {
	path := filepath.Join(dir, f.Path)
	r, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return core.Errorf(core.KindNotReady, "kurulu değil: %s", path)
	}
	if err != nil {
		return core.Errorf(core.KindNotReady, "dosya açılamadı: %w", err)
	}
	defer r.Close()
	h := sha256.New()
	buf := make([]byte, 1<<20)
	for {
		if ctx.Err() != nil {
			return core.ContextError(ctx)
		}
		n, err := r.Read(buf)
		h.Write(buf[:n])
		if err == io.EOF {
			break
		}
		if err != nil {
			return core.Errorf(core.KindNotReady, "dosya okunamadı: %w", err)
		}
	}
	if got := hex.EncodeToString(h.Sum(nil)); !strings.EqualFold(got, f.SHA256) {
		return core.Errorf(core.KindNotReady, "%w: %s", errMismatch, path)
	}
	return nil
}

const (
	ggmlMagic = 0x67676d6c
	// Çok dilli Whisper modellerinin sözcük sayısı en az budur; ".en" modellerinde 51864'tür.
	multilingualVocab = 51865
)

// checkModelHeader dosyanın çok dilli bir ggml Whisper modeli olduğunu denetler.
// Özet denetiminden önce çalışır ve daha anlaşılır bir hata verir.
func checkModelHeader(path string) error {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return core.CodedErrorf(core.CodeModelMissing, core.KindNotReady, "kurulu değil: %s", path)
	}
	if err != nil {
		return core.Errorf(core.KindNotReady, "model açılamadı: %w", err)
	}
	defer f.Close()
	var head [2]uint32
	if err := binary.Read(f, binary.LittleEndian, &head); err != nil || head[0] != ggmlMagic {
		return core.CodedErrorf(core.CodeModelCorrupt, core.KindNotReady, "geçerli bir Whisper modeli değil: %s", path)
	}
	if head[1] < multilingualVocab {
		return core.Errorf(core.KindNotReady, "yalnız İngilizce (.en) model desteklenmiyor: %s", path)
	}
	return nil
}
