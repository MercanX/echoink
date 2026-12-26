package core

import (
	"os"
	"path/filepath"
)

// HomeEnv ayarlanmışsa çalışma verisi %LOCALAPPDATA%\Echoink yerine orada tutulur.
const HomeEnv = "ECHOINK_HOME"

// Home çalışma verisinin kök klasörünü döndürür; klasörü oluşturmaz.
func Home() (string, error) {
	if h := os.Getenv(HomeEnv); h != "" {
		abs, err := filepath.Abs(h)
		if err != nil {
			return "", Errorf(KindUsage, "%s geçersiz: %w", HomeEnv, err)
		}
		return abs, nil
	}
	dir, err := os.UserCacheDir() // Windows'ta %LOCALAPPDATA%
	if err != nil {
		return "", Errorf(KindInternal, "yerel veri klasörü bulunamadı: %w", err)
	}
	return filepath.Join(dir, "Echoink"), nil
}

// WriteFileAtomic yarım kalan yazmanın geçerli dosya gibi görünmesini önler;
// içerik yerine taşınmadan önce diske boşaltılır.
func WriteFileAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".echoink-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = Rename(tmp, path)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}
