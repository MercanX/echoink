// Package core, motorlardan ve CLI'dan bağımsız iş ve süreç yönetimini içerir.
package core

import (
	"context"
	"errors"
	"fmt"
)

// Kind bir hatanın türüdür. CLI çıkış kodları ve JSON "error.kind" buna dayanır.
type Kind string

const (
	KindInternal Kind = "internal"
	KindUsage    Kind = "usage"     // hatalı komut veya seçenek
	KindNotReady Kind = "not_ready" // motor veya model kurulu değil ya da doğrulanamadı
	KindInput    Kind = "input"     // geçersiz, boş veya sessiz girdi
	KindEngine   Kind = "engine"    // motor başlatılamadı veya hata verdi
	KindTimeout  Kind = "timeout"
	KindCanceled Kind = "canceled"
	KindDevice   Kind = "device" // mikrofon yok veya kayıt kesildi
)

// Ayrıntılı hata ve uyarı kodları. Değerler sözleşmedir: arayüz ve betikler iletiyi
// değil kodu tanır. Kodu olmayan hatanın kodu türünün adıdır (bkz. CodeOf).
const (
	CodeMicrophoneNotFound = "microphone_not_found" // seçili mikrofon yok ya da hiç mikrofon yok
	CodeMicrophoneOpen     = "microphone_open"      // mikrofon açılamadı
	CodeMicrophoneLost     = "microphone_lost"      // kayıt sırasında kesildi
	CodeConsentRequired    = "consent_required"
	CodeNoSpeech           = "no_speech"        // seste konuşma bulunamadı
	CodeModelUnknown       = "model_unknown"    // listede olmayan ad
	CodeModelMissing       = "model_missing"    // kurulu değil
	CodeModelCorrupt       = "model_corrupt"    // dosya bozuk veya farklı sürüm
	CodeInstallBusy        = "install_busy"     // başka bir model kurulumu sürüyor
	CodeDownloadFailed     = "download_failed" // bağlantı veya sunucu hatası, kesinti
	CodeChecksumMismatch   = "checksum_mismatch"
	CodeDiskFull           = "disk_full"
	CodeClipboardFailed    = "clipboard_failed"
	CodeThreadsInvalid     = "threads_invalid"
)

// Error türü belli bir hatadır.
type Error struct {
	Kind Kind
	Err  error
	Code string // boş olabilir; CodeOf ile okunur
}

func (e *Error) Error() string { return e.Err.Error() }
func (e *Error) Unwrap() error { return e.Err }

// Errorf türü belli bir hata üretir; %w ile sarılan hata korunur.
func Errorf(kind Kind, format string, args ...any) error {
	return &Error{Kind: kind, Err: fmt.Errorf(format, args...)}
}

// CodedErrorf, Errorf gibidir; hataya ayrıca kararlı bir kod verir.
func CodedErrorf(code string, kind Kind, format string, args ...any) error {
	return &Error{Kind: kind, Err: fmt.Errorf(format, args...), Code: code}
}

// CodeOf hata zincirindeki ilk ayrıntılı kodu, yoksa hatanın türünü döndürür.
// Hata nil ise boştur.
func CodeOf(err error) string {
	for rest := err; ; {
		var e *Error
		if !errors.As(rest, &e) {
			return string(KindOf(err))
		}
		if e.Code != "" {
			return e.Code
		}
		rest = e.Err
	}
}

// KindOf hatanın türünü döndürür. Türsüz context hataları da tanınır.
func KindOf(err error) Kind {
	var e *Error
	switch {
	case err == nil:
		return ""
	case errors.As(err, &e):
		return e.Kind
	case errors.Is(err, context.DeadlineExceeded):
		return KindTimeout
	case errors.Is(err, context.Canceled):
		return KindCanceled
	}
	return KindInternal
}

// ContextError biten bir context'i iptal veya zaman aşımı hatasına çevirir.
func ContextError(ctx context.Context) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return Errorf(KindTimeout, "işlem zaman aşımına uğradı: %w", ctx.Err())
	}
	return Errorf(KindCanceled, "işlem iptal edildi: %w", ctx.Err())
}

// Notice işi durdurmayan, kodu kararlı bir uyarıdır. Message Türkçedir.
type Notice struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
