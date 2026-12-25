# Karar kaydı

Biçim: tarih, karar, gerekçe, onaylayan. Yeni kararlar sona eklenir.

## 2026-12-25 — Kurucu kararlar
- Karar:
  - Ürün adı Echoink; ana uygulama Go.
  - STT motoru `ggml-org/whisper.cpp`; TTS ve ses klonlama motoru Resemble AI Chatterbox, çok dilli model.
  - Tek Windows uygulaması: sistem tepsisi, kısayollar, CLI.
  - Öncelikle yerel ve çevrimdışı; harici sunucu zorunlu değil. Modeller ilk kurulumda indirilebilir.
  - Ses profili yalnız kullanıcının kendi sesi veya açık izinli örnekler.
  - İlk geliştirme adımı Echoink Lab.
- Gerekçe: Kurucu proje belgesi (25 Aralık 2026). Motor seçimi onaylıdır; performans ve kalite onaylanmış değildir.
- Onaylayan: proje sahibi (kurucu proje belgesi)

## 2026-12-26 — Klasör düzeni
- Karar: Go için `cmd/` ve `internal/`, Python worker için `workers/chatterbox/`. Motor, model ve kişisel ses dosyaları depo dışında tutulur ve `.gitignore` ile engellenir.
- Gerekçe: Mimarideki katmanları birebir karşılar; büyük dosya ve kişisel verinin depoya girmesini önler.
- Onaylayan: orkestratör onayı (teknik)

## 2026-12-26 — Kurucu proje belgesinin kaldırılması
- Karar: `Echoink-PROJECT.md` kaldırıldı; içeriği `docs/` altındaki konu belgelerine taşındı.
- Gerekçe: Aynı bilginin iki yerde tutulmaması.
- Onaylayan: proje sahibi

## Açık kararlar

| Konu | Ne zaman |
|---|---|
| Varsayılan Whisper modeli | ECH-004, Lab sonucu |
| Asgari RAM, CPU ve disk | ECH-004, Lab sonucu |
| TTS gecikme ve kalite kabul sınırı | ECH-004, proje sahibi dinledikten sonra |
| GUI kütüphanesi ve paketleyici | İlk teknik prototip sonrası |
| Varsayılan kısayollar | ECH-005 |
| Yerel API/IPC | CLI'den sonra |
| Linux/VPS | İlk Windows sürümünden sonra |
| Fiyat / ticari model | Belirlenmedi |
| Sürüm numarası | İlk geliştirme tesliminde |
