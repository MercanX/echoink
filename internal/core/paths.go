package core

import (
	"os"
	"path/filepath"
	"strings"
	"time"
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

const (
	atomicPrefix, atomicSuffix = ".echoink-", ".tmp"
	// abandonedAfter geçici seçimdir; WriteFileAtomic'in yazımı çok daha kısa sürer.
	abandonedAfter = time.Hour
)

// CleanTemp yarıda kesilmiş WriteFileAtomic'in home\temp içinde bıraktığı
// dosyaları siler. Dosyanın sahibi bilinemediği için yalnız bir saatten eskiler
// silinir; başka süreçte açık olanı Windows sildirmez. Alt klasörlere ve temp
// başka yere bağlanmışsa oraya bakmaz, klasör oluşturmaz.
func CleanTemp(home string) {
	dir := filepath.Join(home, "temp")
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		id, ok := strings.CutPrefix(e.Name(), atomicPrefix)
		id, tmp := strings.CutSuffix(id, atomicSuffix)
		if !ok || !tmp || id == "" || strings.Trim(id, "0123456789") != "" || !e.Type().IsRegular() {
			continue
		}
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > abandonedAfter {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

// WriteFileAtomic yarım kalan yazmanın geçerli dosya gibi görünmesini önler;
// içerik yerine taşınmadan önce diske boşaltılır.
func WriteFileAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), atomicPrefix+"*"+atomicSuffix)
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
