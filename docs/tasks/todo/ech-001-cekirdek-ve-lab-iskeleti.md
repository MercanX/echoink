# ECH-001: Go çekirdek, ortam tanılama ve Lab iskeleti

- Durum: bitti (2026-12-26). Dosya `done/202612260112-ech-001-cekirdek-ve-lab-iskeleti.md` olarak taşınmayı bekliyor.
- Önce bitmesi gereken: -
- Kaynak: [Mimari](../../architecture/overview.md), [CLI](../../architecture/cli.md), [Lab](../../lab.md)

## Kapsam
- [x] Go modülü ve `echoink` giriş noktası; `--help` yalnız gerçekten desteklenen komutları listeler
- [x] İş kimliği, durum, süre, hata ve iptal yönetimi; alt süreç başlatma ve kapatma
- [x] STT ve TTS adapter sözleşmeleri
- [x] `echoink doctor`: Windows sürümü, CPU, RAM, GPU, boş disk, motor ve model durumu
- [x] Lab deney kaydı; JSON ve CSV dışa aktarma; "NOT RUN" ve "N/A" ayrımı
- [x] stdout/stderr ayrımı ve çıkış kodları
- [x] Değişen kısmın testleri ve doğrulama komutunun CLAUDE.md'ye eklenmesi

## Çıkış koşulu
Gerçek ortam ve hata durumları görülebiliyor.

## Sonuç
- Ortam bilgisi gerçek makineden okundu (`TestCollectReadsRealMachine`); hata durumları ve çıkış kodları CLI testleriyle denendi.
- Derlenmiş `echoink.exe` ile `doctor`, `lab stt` ve `lab export` çalıştırıldı; 0, 2, 4 ve 6 çıkış kodları görüldü.
- NOT RUN: `go test -race` (cgo kapalı).
