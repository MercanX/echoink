package stt

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"echoink/internal/core"
)

const (
	// installStall boyunca veri gelmezse indirme kesilmiş sayılır.
	installStall = 60 * time.Second
	// maxModelBytes hatalı bir sunucunun diski doldurmasını önler; listedeki en
	// büyük modelden çok daha büyüktür.
	maxModelBytes = 4 << 30
	partPrefix    = "install-"
	partSuffix    = ".part"

	errDiskFull       = syscall.Errno(112) // ERROR_DISK_FULL
	errHandleDiskFull = syscall.Errno(39)  // ERROR_HANDLE_DISK_FULL
)

var errStalled = errors.New("sunucudan veri gelmiyor")

// Progress indirilen ve toplam baytı bildirir; sunucu boyutu söylemezse total 0'dır.
// İndirmeyi yapan goroutine'den çağrılır, uzun sürmemelidir.
type Progress func(done, total int64)

// Install modeli manifestteki sabit https adresinden indirir. Yalnız açık
// kullanıcı işlemiyle çağrılmalıdır. Model kurulu ve sağlamsa ağa çıkmaz. Dosya
// ancak SHA-256 özeti tutunca yerine konur; hata ve iptalde yarım dosya silinir
// ve varsa eski dosyaya dokunulmaz. Yeniden deneme baştan indirir.
func (w *Whisper) Install(ctx context.Context, name string, progress Progress) error {
	m, ok := w.Manifest.model(name)
	if !ok {
		return core.CodedErrorf(core.CodeModelUnknown, core.KindUsage, "model listede yok: %q", name)
	}
	if err := w.Load(ctx, name); err == nil || ctx.Err() != nil {
		return err
	}
	if err := os.MkdirAll(w.ModelDir, 0o700); err != nil {
		return core.Errorf(core.KindInternal, "model klasörü oluşturulamadı: %w", err)
	}
	unlock, err := core.LockFile(filepath.Join(w.ModelDir, "install.lock"), 0)
	if core.KindOf(err) == core.KindTimeout {
		return core.CodedErrorf(core.CodeInstallBusy, core.KindNotReady, "başka bir model kurulumu sürüyor; bitince yeniden deneyin")
	}
	if err != nil {
		return err
	}
	defer unlock()
	if err := w.Load(ctx, name); err == nil || ctx.Err() != nil { // kilitten hemen önce başkası kurmuş olabilir
		return err
	}
	w.removeParts()

	part, err := os.CreateTemp(w.ModelDir, partPrefix+"*"+partSuffix)
	if err != nil {
		return core.Errorf(core.KindInternal, "geçici model dosyası açılamadı: %w", err)
	}
	defer os.Remove(part.Name()) // başarılıysa dosya zaten taşınmıştır
	err = w.download(ctx, w.Manifest.Models.Source+m.Path, m.SHA256, part, progress)
	if err == nil {
		err = diskError(part.Sync())
	}
	if cerr := part.Close(); err == nil {
		err = diskError(cerr)
	}
	if err == nil {
		err = checkModelHeader(part.Name())
	}
	if err != nil {
		return err
	}
	if ctx.Err() != nil {
		return core.ContextError(ctx)
	}
	if err := core.Rename(part.Name(), filepath.Join(w.ModelDir, m.Path)); err != nil {
		return core.Errorf(core.KindInternal, "indirilen model yerine konamadı: %w", err)
	}
	return nil
}

// removeParts çökme sonrası kalan yarım dosyaları siler; kurulum kilidi altında
// çağrılır.
func (w *Whisper) removeParts() {
	entries, _ := os.ReadDir(w.ModelDir)
	for _, e := range entries {
		if n := e.Name(); strings.HasPrefix(n, partPrefix) && strings.HasSuffix(n, partSuffix) {
			_ = os.Remove(filepath.Join(w.ModelDir, n))
		}
	}
}

func (w *Whisper) download(parent context.Context, url, sum string, out io.Writer, progress Progress) error {
	ctx, cancel := context.WithCancelCause(parent)
	defer cancel(nil)
	stall := w.stall
	if stall == 0 {
		stall = installStall
	}
	watchdog := time.AfterFunc(stall, func() { cancel(errStalled) })
	defer watchdog.Stop()
	fail := func(err error) error {
		switch {
		case parent.Err() != nil:
			return core.ContextError(parent)
		case context.Cause(ctx) == errStalled:
			err = errStalled
		}
		return core.CodedErrorf(core.CodeDownloadFailed, core.KindNotReady, "model indirilemedi; bağlantıyı denetleyip yeniden deneyin: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fail(err)
	}
	if req.URL.Scheme != "https" {
		return fail(errors.New("adres https değil"))
	}
	// Sıkıştırma istenmez: boyut bilinsin ve özet ham dosyadan alınsın.
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := w.httpsClient().Do(req)
	if err != nil {
		return fail(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fail(fmt.Errorf("sunucu yanıtı %d", resp.StatusCode))
	}
	total := max(resp.ContentLength, 0)
	if total > maxModelBytes {
		return fail(errors.New("dosya beklenenden çok büyük"))
	}
	freeDisk := w.freeDisk
	if freeDisk == nil {
		freeDisk = core.FreeDisk
	}
	// Boş yer ölçülemezse yazma hatası yine yakalanır.
	if free, err := freeDisk(w.ModelDir); err == nil && free < uint64(total) {
		return core.CodedErrorf(core.CodeDiskFull, core.KindNotReady, "diskte yeterli yer yok: %d MB gerekli, %d MB boş", total>>20+1, free>>20)
	}

	report := func(done int64) {
		if progress != nil {
			progress(done, total)
		}
	}
	report(0)
	h := sha256.New()
	buf := make([]byte, 256<<10)
	var done int64
	last := time.Now()
	for {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			watchdog.Reset(stall)
			if done += int64(n); done > maxModelBytes {
				return fail(errors.New("dosya beklenenden çok büyük"))
			}
			h.Write(buf[:n])
			if _, err := out.Write(buf[:n]); err != nil {
				return diskError(err)
			}
			if time.Since(last) >= 100*time.Millisecond {
				last = time.Now()
				report(done)
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return fail(err)
		}
	}
	if got := hex.EncodeToString(h.Sum(nil)); !strings.EqualFold(got, sum) {
		return core.CodedErrorf(core.CodeChecksumMismatch, core.KindNotReady, "indirilen dosya beklenen model değil (SHA-256 uyuşmuyor); kullanılmadı")
	}
	report(done)
	return nil
}

// httpsClient yönlendirmede de https'ten ayrılmaz ve çerez taşımaz.
func (w *Whisper) httpsClient() *http.Client {
	c := http.Client{}
	if w.Client != nil {
		c = *w.Client
	}
	c.Jar = nil
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" {
			return errors.New("sunucu https olmayan bir adrese yönlendirdi")
		}
		if len(via) >= 5 {
			return errors.New("çok fazla yönlendirme")
		}
		return nil
	}
	return &c
}

func diskError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, errDiskFull), errors.Is(err, errHandleDiskFull):
		return core.CodedErrorf(core.CodeDiskFull, core.KindNotReady, "disk doldu; yer açıp yeniden deneyin: %w", err)
	}
	return core.Errorf(core.KindInternal, "model dosyası yazılamadı: %w", err)
}
