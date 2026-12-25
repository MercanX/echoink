# ECH-002: whisper.cpp adapter ve Lab STT

- Durum: sürüyor (doing); Türkçe kayıtlar ve mikrofon denemesi bekleniyor. Dosya `doing/` altına taşınmayı bekliyor.
- Önce bitmesi gereken: ECH-001
- Kaynak: [Motorlar](../../architecture/engines.md), [Ürün kapsamı](../../product-scope.md), [Lab](../../lab.md)

## Kapsam
- [x] whisper.cpp sürümünü ve model dosyalarını SHA-256 ile sabitleme; lisans kaydı ([karar kaydı](../../project-decisions.md))
- [x] Alt süreç olarak çalıştırma; dil seçimi, iptal, zaman aşımı
- [x] Yalnız çok dilli modeller (`.en` değil); istenmeden İngilizceye çeviri yapılmaması
- [x] WAV ve mikrofon girdisi (gerçek mikrofon NOT RUN)
- [x] tiny, base, small ve nicemlenmiş sürümlerin ölçümü; soğuk ve sıcak çağrı ayrı ([sonuçlar](../../lab.md#stt-ölçümü-2026-12-26), tek İngilizce örnek)
- [x] Referans metin varsa WER/CER ve normalizasyon kuralı (gerçek kayıtla ölçüm NOT RUN)
- [x] Hata durumları: sessizlik, boş kayıt, mikrofon kesintisi (yalnız sahte aygıtla), yanlış veya bozuk model

## Çıkış koşulu
Gerçek Türkçe transkripsiyon ve ölçüm çıktısı oluşturulabiliyor. **Henüz sağlanmadı:** Türkçe kayıt yok.

## Gerçek motorla doğrulananlar (2026-12-26)
- Dokuz model İngilizce örneği doğru yazdı; Türkçe karakterli ve boşluklu model yolu çalıştı.
- Zaman aşımı ve iptal sonrasında artık whisper-cli süreci ve geçici dosya kalmadı.
- Yarım model `engine`, özeti tutmayan model `not_ready`, boş ve sessiz ses `input` hatası verdi.

## Kalanlar
- Türkçe kayıtlarla transkripsiyon ve WER/CER.
- Gerçek mikrofon ve konsolda Ctrl+C denemesi.
