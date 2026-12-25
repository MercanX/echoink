# Son oturum (2026-12-26)

## Mevcut durum
- ECH-001 bitti. ECH-002 sürüyor: gerçek whisper.cpp ve dokuz model çalışıyor, ölçümler [Lab](lab.md#stt-ölçümü-2026-12-26) belgesinde. Komutlar: [CLI](architecture/cli.md).
- Motor ve modeller `%LOCALAPPDATA%\Echoink` altında kurulu; `doctor` hepsini "ok" gösteriyor.
- Bilgisayarda Go 1.26.5 ve Python 3.14 kurulu. Chatterbox belgeleri Python 3.11'e dayanıyor; ECH-003'te ayrı 3.11 ortamı gerekebilir.

## Testler
- `go build`, `go vet ./...`, `go test -count=1 ./...` ve gerçek motorla `TestRealEngine` geçti.
- NOT RUN: Türkçe doğruluk (WER/CER), gerçek mikrofon, konsolda Ctrl+C, `go test -race` (cgo kapalı).

## Görevler
- Taşınacak dosyalar (çalışanın taşıma yetkisi yoktu): `todo/ech-001-…` → `done/202612260112-ech-001-cekirdek-ve-lab-iskeleti.md`, `todo/ech-002-…` → `doing/`. Taşınınca [görev tablosundaki](tasks/README.md) iki bağlantı düzeltilir.

## Sıradaki iş
[ECH-002](tasks/todo/ech-002-whisper-stt.md): Türkçe kayıtlarla transkripsiyon ve WER/CER, mikrofon denemesi.

## Beklenenler
- Proje sahibinden: gerçek Türkçe WAV kayıtları ve doğru metinleri (UTF-8); mikrofon denemesi.

## Commit edilmemiş değişiklikler
Bütün Go kodu, `go.mod` ve bu oturumun belge değişiklikleri.
