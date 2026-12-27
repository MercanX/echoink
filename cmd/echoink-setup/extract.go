package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// extract paketi boş dir klasörüne açar. Klasörün dışına çıkabilecek tek bir ad
// varsa hiçbir şey yazmaz.
func extract(data []byte, dir string) error {
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return fmt.Errorf("paket okunamadı: %w", err)
	}
	names := make([]string, len(r.File))
	for i, f := range r.File {
		// PowerShell 5.1 ayırıcı olarak ters eğik çizgi yazar.
		name := strings.ReplaceAll(f.Name, `\`, "/")
		mode := f.Mode()
		if !filepath.IsLocal(filepath.FromSlash(name)) || !mode.IsRegular() && !mode.IsDir() {
			return fmt.Errorf("pakette izin verilmeyen yol: %q", f.Name)
		}
		names[i] = name
	}
	for i, f := range r.File {
		path := filepath.Join(dir, filepath.FromSlash(names[i]))
		if strings.HasSuffix(names[i], "/") {
			if err := os.MkdirAll(path, 0o700); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		if err := extractFile(f, path); err != nil {
			return fmt.Errorf("%s açılamadı: %w", names[i], err)
		}
	}
	return nil
}

func extractFile(f *zip.File, path string) error {
	in, err := f.Open()
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// licenseText paketteki lisans dosyalarını tek metinde birleştirir.
func licenseText(data []byte) (string, error) {
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, want := range []string{"licenses/echoink.txt", "licenses.md", "licenses/go.txt"} {
		found := false
		for _, f := range r.File {
			if strings.ReplaceAll(f.Name, `\`, "/") != want {
				continue
			}
			in, err := f.Open()
			if err != nil {
				return "", err
			}
			text, err := io.ReadAll(in)
			in.Close()
			if err != nil {
				return "", err
			}
			fmt.Fprintf(&b, "===== %s =====\n\n%s\n\n", want, bytes.TrimPrefix(text, []byte("\ufeff")))
			found = true
		}
		if !found {
			return "", fmt.Errorf("pakette lisans dosyası yok: %s", want)
		}
	}
	return strings.ReplaceAll(strings.ReplaceAll(b.String(), "\r\n", "\n"), "\n", "\r\n"), nil
}
