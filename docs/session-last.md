# Son oturum (2026-12-26)

## Biten ve doğrulananlar
- ECH-001 bitti: `doctor` iki motoru ve dokuz STT modelini "ok" gösteriyor. Komutlar: [CLI](architecture/cli.md).
- ECH-002: gerçek whisper.cpp ve dokuz model çalışıyor ve ölçüldü ([Lab](lab.md#stt-ölçümü-2026-12-26)); `TestRealEngine` geçti (ECH-006 değişikliğinden sonra yeniden çalıştırılmadı).
- ECH-003: [Chatterbox worker'ı](../workers/chatterbox/README.md) yazıldı, 10 testi geçti. Gerçek motorla RTX 2060'ta TR/FR/EN ve uzun TR metin üretildi; CPU'da tek iş parçacığıyla TR/FR/EN üretildi (RTF 14–17). İptal ve kapanış iki cihazda denendi ([sonuçlar](lab.md#tts-ölçümü-2026-12-26)). Go'ya bağlandı (`internal/tts`, `lab tts`).
- ECH-006: kullanıcı komutları, ses profilleri, ayarlar, kelime listesi ve `internal/app` yazıldı. `go build`, `go vet ./...`, `go test -count=1 ./...` ve `TestRealCUDA` geçti; `echoink tts` (cuda) ve `echoink stt` (base) birer kez çalıştı. Geçici varsayılanlar [karar kaydında](project-decisions.md).

## Yarım kalanlar ve devam noktası
- [ECH-002](tasks/todo/ech-002-whisper-stt.md): Türkçe kayıtlarla transkripsiyon ve WER/CER, mikrofon denemesi.
- [ECH-003](tasks/todo/ech-003-chatterbox-tts.md): izinli sesle profil (kayıt ve onay gelince), dinleme değerlendirmesi, CPU çökmesinin kök nedeni (worker günlüğünü okuma izni gerekiyor).
- [ECH-006](tasks/todo/ech-006-cli-ve-ses-profilleri.md): masaüstünün `internal/app` servisini kullanması, açık uygulamaya iletme (IPC) kararı, `stt --clipboard`.
- NOT RUN: izinli sesle klonlama, TTS dinleme değerlendirmesi, Türkçe doğruluk (WER/CER), kelime listesinin etkisi, gerçek mikrofon, hoparlörden çalma, konsolda Ctrl+C, Go üzerinden CPU üretimi, CPU'da sayı/tarih ve teknik metin, ikinci makinede kurulum, `gofmt -l cmd internal`, `go test -race` (cgo kapalı).
- Taşınacak görev dosyaları (çalışanın taşıma yetkisi yoktu): `todo/ech-001-…` → `done/202612260112-ech-001-cekirdek-ve-lab-iskeleti.md`; `ech-002`, `ech-003`, `ech-006` → `doing/`. Sonra [görev tablosundaki](tasks/README.md) bağlantılar düzeltilir.

## CPU çökmesinin kanıtı
- Ölçüm betiğinin hata metni: `RuntimeError: worker kapandı, çıkış kodu 3221225477` (`0xC0000005`, erişim ihlali).
- torch varsayılanı (6 iş parçacığı): 4 süreçte 7 üretim denemesi, 3 çökme; 3 süreç çöktü (sırasıyla 1., 2. ve 3. çağrıda), 1 süreç tek çağrıyla geçti.
- Tek iş parçacığı (worker'ın yeni varsayılanı): 3 süreçte 10 başarılı üretim, çökme yok.
- Kök neden bilinmiyor; hatalı modül N/A. Tek iş parçacığı kararlılık güvencesi değildir.

## Dinlenecek Türkçe dosyalar
`C:\Users\M3rc4nS\AppData\Local\Echoink\output\tts-deneme\` altında:
- `tr_kisa_cuda.wav`
- `tr_sayi_tarih_cuda.wav`
- `tr_teknik_cuda.wav`
- `tr_uzun_cuda.wav`
- `cpu-tek-is-parcacigi\tr_uzun_cpu.wav`

## Kullanıcının yapacakları
- 15–20 saniyelik kendi ses kaydı (tek kişi, gürültüsüz) ve kullanım onayı.
- Yukarıdaki dosyaları dinleyip telaffuz, sayı/tarih okunuşu, İngilizce terimler, atlanan kelime ve doğallığı değerlendirmek.
- CPU hızının kabul edilip edilmeyeceğine karar vermek.
- Gerçek Türkçe WAV kayıtları ve doğru metinleri (UTF-8); mikrofon denemesi.

## Commit edilmemiş değişiklikler
Bütün Go kodu, `go.mod`, `workers/chatterbox` ve bu günün belge değişiklikleri.
