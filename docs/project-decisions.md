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

## 2026-12-26 — Çekirdek ve STT teknik kararları (ECH-001, ECH-002)
- Karar:
  - Yalnız Go standart kütüphanesi kullanılır; yeni bağımlılık yok. Windows çağrıları `syscall` ile yapılır.
  - Motor dosyaları `internal/stt/manifest.json` içindeki SHA-256 değerleriyle doğrulanır; listede olmayan veya özeti tutmayan dosya kullanılmaz.
  - Alt süreçler Windows Job Object içinde çalışır. Süreç başladıktan sonra işe atandığı için arada kısa bir boşluk vardır; whisper-cli alt süreç açmadığından kabul edildi.
  - Soğuk/sıcak ölçüm, aynı sesin tek whisper-cli sürecine N kez verilmesiyle yapılır; yerel sunucu ve port açılmaz.
  - STT ilk sürümde yalnız CPU ile çalışır (`-ng`).
  - Çıkış kodları sabit sözleşmedir (bkz. [CLI](architecture/cli.md)).
- Gerekçe: Lisans ve kurulum yükünü azaltır; değiştirilmiş dosyayı ve artık süreci önler; port açmadan sıcak çağrı ölçülmesini hedefler.
- Doğrulama: Soğuk/sıcak yöntemi gerçek whisper.cpp b5907 ile çalıştı; her sesin çıktısı o ses bitince yazılıyor, model bir kez yükleniyor. Motor sürümü değişirse yeniden denenir.
- Geçici sınırlar: WAV 1 GiB, kayıt 600 sn, sessizlik eşiği 0.001, en kısa ses 100 ms, mikrofon kesintisi 2 sn. Lab sonuçlarından sonra gözden geçirilir.
- Onaylayan: geliştirici (teknik); proje sahibi onayı yok

## 2026-12-26 — whisper.cpp ve model sürümlerinin sabitlenmesi (ECH-002)
- Karar:
  - Motor: resmî depodaki b5907 derlemesi, commit `5eaee0cc9024eb9e9a99469199920c8b7f5cb9ec`, paket `whisper-bin-x64.zip` (9168428 bayt, SHA-256 `ecca07b277d943e9b9f4712856a144b857271a6b333104e511e1988e80db582b`, GitHub'ın yayımladığı değerle aynı).
  - Modeller: `ggerganov/whisper.cpp` (Hugging Face), revizyon `5359861c739e955e79d9a303bcbc70fb988958b1`; tiny, base, small ve bunların q5_1, q8_0 sürümleri. Özetler yayımlanan değerlerle aynı.
  - Dosya özetleri ve kaynak adresleri `internal/stt/manifest.json` içindedir.
  - Motor klasöründe listede olmayan bir DLL varsa motor "hazır değil" sayılır; doğrulanmamış kitaplığın yüklenmesi böylece önlenir.
- Sürüm farkı: v1.9.6 etiketinde hazır Windows paketi yok, sürüm notu b5907'yi gösteriyor. b5907 GitHub'da ön sürüm olarak işaretli ve v1.9.6'dan bir commit geride; bu yüzden sürüm "v1.9.6 (derleme b5907)" yazılır.
- Lisans: motor ve modeller MIT (model lisansı model kartından). Paketteki LICENSE dosyasının SHA-256 değeri `94f29bbed6a22c35b992c5c6ebf0e7c92f13b836b90f36f461c9cf2f0f1d010d`; içeriği geliştirici tarafından okunmadı, dağıtımdan önce (ECH-007) okunmalı.
- Risk: Paketten çıkan tek tek dosyaların özetleri için yayımlanmış değer yok; indirme sırasında, özeti doğrulanan paketten hesaplandı.
- Onaylayan: geliştirici (teknik); proje sahibi onayı yok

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
