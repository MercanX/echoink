# Son oturum (2026-12-26)

## Mevcut durum
- ECH-001 bitti. ECH-002 sürüyor: gerçek whisper.cpp ve dokuz model çalışıyor, ölçümler [Lab](lab.md#stt-ölçümü-2026-12-26) belgesinde. Komutlar: [CLI](architecture/cli.md).
- ECH-003 sürüyor: [Chatterbox worker'ı](../workers/chatterbox/README.md) yazıldı ve ölçüldü ([sonuçlar](lab.md#tts-ölçümü-2026-12-26), [riskler](architecture/engines.md#chatterbox)). Go bağlantısı yok.
- Motorlar ve modeller `%LOCALAPPDATA%\Echoink` altında kurulu. `doctor` whisper.cpp için "ok" gösteriyor; Chatterbox `doctor` kapsamında değil.
- Bilgisayarda Go 1.26.5 ve Python 3.14 kurulu. Chatterbox kendi yalıtılmış Python 3.11 ortamını kullanır.
- Dinlenecek örnekler: `%LOCALAPPDATA%\Echoink\output\tts-deneme` (`*_cuda.wav`).

## Testler
- ECH-002: `go build`, `go vet ./...`, `go test -count=1 ./...` ve gerçek motorla `TestRealEngine` geçti (ECH-003'te Go kodu değişmedi, yeniden çalıştırılmadı).
- ECH-003: 10 worker testi geçti; gerçek motorla CPU ve GPU denemesi yapıldı.
- NOT RUN: Türkçe doğruluk (WER/CER), gerçek mikrofon, konsolda Ctrl+C, `go test -race` (cgo kapalı), izinli sesle klonlama, TTS dinleme değerlendirmesi.

## Görevler
- Taşınacak dosyalar (çalışanın taşıma yetkisi yoktu): `todo/ech-001-…` → `done/202612260112-ech-001-cekirdek-ve-lab-iskeleti.md`, `todo/ech-002-…` → `doing/`, `todo/ech-003-…` → `doing/`. Taşınınca [görev tablosundaki](tasks/README.md) bağlantılar düzeltilir.

## Sıradaki iş
- [ECH-002](tasks/todo/ech-002-whisper-stt.md): Türkçe kayıtlarla transkripsiyon ve WER/CER, mikrofon denemesi.
- [ECH-003](tasks/todo/ech-003-chatterbox-tts.md): izinli sesle profil, dinleme değerlendirmesi, CPU çökmesinin kök nedeni. Go tarafında `tts.Engine` adapter'ı.

## Beklenenler
- Proje sahibinden: gerçek Türkçe WAV kayıtları ve doğru metinleri (UTF-8); mikrofon denemesi; izinli ses örneği (en az 10 sn, tek kişi); TTS örneklerini dinlemesi.

## Commit edilmemiş değişiklikler
Bütün Go kodu, `go.mod`, `workers/chatterbox` ve bu günün belge değişiklikleri.
