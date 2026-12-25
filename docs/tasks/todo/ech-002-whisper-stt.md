# ECH-002: whisper.cpp adapter ve Lab STT

- Durum: bekliyor (todo)
- Önce bitmesi gereken: ECH-001
- Kaynak: [Motorlar](../../architecture/engines.md), [Ürün kapsamı](../../product-scope.md), [Lab](../../lab.md)

## Kapsam
- [ ] whisper.cpp sürümünü ve model dosyalarını SHA-256 ile sabitleme; lisans kaydı
- [ ] Alt süreç olarak çalıştırma; dil seçimi, iptal, zaman aşımı
- [ ] Yalnız çok dilli modeller (`.en` değil); istenmeden İngilizceye çeviri yapılmaması
- [ ] WAV ve mikrofon girdisi
- [ ] tiny, base, small ve nicemlenmiş sürümlerin ölçümü; soğuk ve sıcak çağrı ayrı
- [ ] Referans metin varsa WER/CER ve normalizasyon kuralı
- [ ] Hata durumları: sessizlik, boş kayıt, mikrofon kesintisi, yanlış veya bozuk model

## Çıkış koşulu
Gerçek Türkçe transkripsiyon ve ölçüm çıktısı oluşturulabiliyor.
