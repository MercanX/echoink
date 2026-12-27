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

## 2026-12-26 — Chatterbox ortamının sabitlenmesi (ECH-003)
- Karar:
  - Motor: `resemble-ai/chatterbox` commit `ab55923c27757c90cfcc407baa57dc25a7d25217` (paket sürümü 0.1.7). PyPI'daki 0.1.7 çok dilli V3'ten önce yayımlandığı için depo arşivi kullanılır.
  - Model: `ResembleAI/chatterbox` revizyon `5bb1f6ee58e50c3b8d408bc82a6d3740c2db6e18`, T3 v3; yalnız beş dosya. Özetler `workers/chatterbox/model.json` içindedir ve Hugging Face LFS kimlikleriyle eşleşti.
  - Çalıştırıcı: python.org Python 3.11.9 gömülü paketi (imza "Python Software Foundation", geçerli). 3.11.9, ikili dağıtımı olan son 3.11 sürümüdür.
  - Paketler: `workers/chatterbox/requirements.lock` (özetli). torch ve torchaudio 2.6.0+cu124 (download.pytorch.org); tek ortam hem CPU hem GPU çalıştırır. Kurulum aracı uv.
  - `resemble-perth` depodaki gibi `master` yerine commit `ff1c8ac55a976971245cdd53c18d6131ca00d993` ile sabitlenir.
- Kurulmayanlar: `gradio` (yalnız örnek web arayüzü), `pykakasi` (GPL-3.0; yalnız Japonca). `spacy-pkuseg` kurulur ama worker yüklemez (Çince modelini ağdan indirir).
- Lisanslar (paket üst verisinden; metinler okunmadı, dağıtımdan önce ECH-007'de okunmalı):
  - Chatterbox kodu ve modeli, Perth: MIT. Python: PSF. uv: MIT/Apache-2.0.
  - Doğrudan kullanılan ana bağımlılıklar: torch, torchaudio, scikit-learn, scipy, numpy, soundfile (BSD); transformers, diffusers, tokenizers, huggingface-hub, safetensors (Apache-2.0); librosa (ISC); conformer, omegaconf, pyloudnorm, s3tokenizer, spacy-pkuseg (MIT/BSD/Apache-2.0).
  - Dikkat: `soxr` LGPL-2.1+; `certifi` ve `tqdm` MPL-2.0 içerir. Diğer geçişli paketler MIT, BSD, Apache-2.0, ISC veya PSF; `llvmlite` üst verisinde lisans alanı yok.
- CPU'da worker varsayılan olarak tek iş parçacığı kullanır: torch varsayılanıyla 4 süreçten 3'ü `0xC0000005` ile çöktü, tek iş parçacığında görülmedi (kök neden bilinmiyor, [Lab](lab.md#tts-ölçümü-2026-12-26)).
- Risk: Chatterbox deposunun bakımı durdurulmuş olarak bildiriliyor ([Motorlar](architecture/engines.md#chatterbox)).
- Onaylayan: geliştirici (teknik); proje sahibi onayı yok

## 2026-12-26 — Ortak servis, CLI ve ses profilleri (ECH-006)
- Karar:
  - CLI ve masaüstü motorlara yalnız `internal/app` üzerinden erişir. STT ve TTS kuyrukları ayrıdır; TTS modeli servis kapanana kadar bellekte kalır.
  - Geçici varsayılanlar: dil `tr`, STT `base`, TTS `cuda`, ses profili yok. Lab kararı değildir; ECH-004 açık kalır.
  - CUDA hatasında CPU'ya kendiliğinden geçilmez: CPU ölçümde çok daha yavaş ve çökme kaydı var.
  - Ses profili `--consent` olmadan eklenmez; beyan metni ve zamanı profille saklanır. Profil klasörü rastgele kimlik taşır, ad dosya yoluna girmez.
  - Kelime ipucunda ASCII dışı kelimeler atlanır ve uyarı verilir.
- Geçici sınırlar (ölçüme dayanmaz): örnek 5 sn - 2 dk; kelime ipucu 600 karakter; model yükleme 5 dk; üretim cuda 30 dk, cpu 3 saat; iptal yanıtı 10 sn.
- Yeni bağımlılık: yok.
- Onaylayan: geliştirici (teknik); proje sahibi onayı yok

## 2026-12-26 — Masaüstü geçici seçimleri (ECH-005)
- Karar (geçici):
  - Arayüz doğrudan Win32 API ve Go standart kütüphanesiyle yazıldı. Kalıcı GUI kararı proje sahibinindir.
  - Varsayılan kısayol Ctrl+Alt+Space, bas-konuş; otomatik yapıştırma kapalı; dikte en çok 5 dk.
- Gerekçe: Yeni bağımlılık, WebView kurulumu, web sunucusu ve ağ portu gerektirmez. Bedeli: görünüm sade Windows denetimleriyle sınırlı, koyu tema yok.
- Yeni bağımlılık: yok.
- Onaylayan: geliştirici (teknik); proje sahibi onayı yok

## 2026-12-26 — Paketleme geçici seçimi (ECH-007)
- Karar (geçici): ZIP klasörü ve PowerShell 5.1 betikleri. Program `%LOCALAPPDATA%\Programs\Echoink`, veri `%LOCALAPPDATA%\Echoink` altında; çevrimdışı kit ayrı klasör; uv 0.11.8 pakete konur.
- Ek (geçici): Kurulum ve güncelleme yan klasörde hazırlanıp ad değiştirerek yapılır; Chatterbox çalıştırıcısı `echoink-pin.txt` ile sürümlenir, işaretsiz kurulum `-ReplaceManual` olmadan değiştirilmez. Yeni bağımlılık yok. Lisans satırları kapanana kadar paket ve kit yalnız kendi bilgisayarında kullanılır (`setup.exe` için 27 Aralık'taki [deneme kararı](#2026-12-27--setupexe-deneme-için-verilebilir) geçerlidir).
- Doğrulama: betikler çalıştırılmadı (NOT RUN).
- Onaylayan: proje sahibi onayı yok

## 2026-12-26 — Servis işlevleri geçici seçimleri (ECH-006)
- Karar (geçici):
  - Hata ve uyarılar kararlı `Code` taşır; arayüz metni koda göre çevirir. Tür ve çıkış kodları değişmedi.
  - İzin beyanı TR/EN; profilde kullanıcının gördüğü metin saklanır.
  - Kesilen model indirmesi baştan başlar; 60 saniye veri gelmezse kesilmiş sayılır.
  - Çıkarılmış mikrofon ayarda kalır; kayıt hata verir, öbür ayarlar değiştirilebilir.
  - Bozuk Lab kaydı `LabResults` işlevinde hata verir. Sonradan eklenen `LabResultsNotices` sağlam kayıtları listeler ve atlananı uyarıyla bildirir; masaüstü bunu kullanır.
- Gerekçe: Sessiz geçiş ve gizlenen hata olmaması; var olan imzaların korunması.
- Yeni bağımlılık: yok.
- Onaylayan: geliştirici (teknik); proje sahibi onayı yok

## 2026-12-26 — CLI açık uygulamaya named pipe ile bağlanır (ECH-006)
- Karar: CLI, masaüstü uygulaması açıkken seslendirme ve yazıya çevirme işini ona iletir. Yalnız aynı Windows kullanıcısına açık named pipe kullanılır; ağ portu yok.
- Gerekçe: Her CLI çağrısı TTS modelini yeniden yüklüyor.
- Teknik seçimler (geçici, geliştirici):
  - Protokol sürümü birebir eşleşmelidir; uyuşmazsa komut uyarıp işi kendisi yapar. Uygulama ve CLI aynı paketle dağıtıldığından geriye uyum katmanı yazılmadı.
  - Gönderilmiş iş yeniden çalıştırılmaz: aynı çıktı iki kez üretilebilirdi.
  - Yanıt vermeyen uygulamada iş yerelde kendiliğinden çalışmaz; model ikinci kez yüklenirdi.
  - Boyut, bağlantı ve süre sınırları (`internal/ipc/ipc.go`) ölçüme dayanmaz.
- Risk: Aynı kullanıcının başka süreçleri de uygulamaya iş verebilir. Yönetici olarak açılmış uygulamaya sıradan CLI erişemez, işi kendisi yapar (NOT RUN).
- Yeni bağımlılık: yok (Win32 ve standart kütüphane).
- Onaylayan: proje sahibi (iletme, named pipe, ağ portu olmaması; 2026-12-26). Teknik seçimler: geliştirici.

## 2026-12-27 — STT ve TTS'e Almanca
- Karar: Konuşma-yazı ve yazı-ses dillerine Almanca (`de`) eklenir. Arayüz dili (TR/EN) değişmez; çeviri özelliği, motor ve model değişmez.
- Gerekçe: Kullanıcı istedi.
- Yeni bağımlılık: yok.
- Onaylayan: kullanıcı (G-24)

## 2026-12-27 — Tek dosyalık kurulum programı
- Karar: `cmd/echoink-setup`, paket ZIP'ini içinde taşıyan küçük bir Go/Win32 programıdır; ZIP'i geçici klasöre açıp mevcut `install.ps1` betiğini çalıştırır. Motor ve modeller içine girmez.
- Gerekçe: Teknik olmayan kişiler PowerShell komutu yazmadan deneyebilsin; kurulum kuralları ve SHA-256 denetimi tek yerde, betiklerde kalsın.
- Ek (lisans incelemesi): uv artık pakete konmaz (26 Aralık'taki geçici seçimin yerine geçer); Chatterbox kurulumunda resmî sürüm ZIP'inden iner, ZIP ve `uv.exe` özeti tutmadan çalışmaz. Böylece uv'nin üçüncü taraf bildirimleri paketin yükümlülüğü olmaz. Echoink'in kullanım metni `packaging/licenses/echoink.txt` dosyasından gelir; metin yoksa paket oluşmaz.
- Risk: Dosya imzasızdır, Windows uyarı gösterebilir. uv'nin resmî sürüm sayfası kapanırsa internetten Chatterbox kurulumu durur; çevrimdışı kit etkilenmez.
- Yeni bağımlılık: yok.
- Onaylayan: müdür görevi (G-32)

## 2026-12-27 — setup.exe deneme için verilebilir
- Karar: Proje sahibi `echoink-setup.exe` dosyasını denemeleri için başkalarına verebilir. Dosyayı yalnız kendisi verir; alan kişi yalnızca denemek için kullanır, başkasına veremez, dağıtamaz. Koşullar `packaging/licenses/echoink.txt` içindedir.
- Sınır: Çevrimdışı kit başkasına verilmez; ZIP paketi de yalnız kendi bilgisayarında kullanılır. `-EchoinkLicense` ile üretilen deneme çıktısı verilmez.
- Gerekçe: `setup.exe` motor, model, Python paketi ve uv taşımaz; bunlar alıcının bilgisayarına resmî kaynaktan iner. Logoyu proje sahibi kendisi yaptı.
- Risk: [Lisans envanterindeki](licenses.md) açık satırlar kapanmadı; hazır sesin (`conds.pt`) kime ait olduğu bilinmiyor, kurulum penceresi bunu söyler. İzin metnini hukukçu incelemedi. Dosya imzasızdır.
- Yeni bağımlılık: yok.
- Onaylayan: kullanıcı (2026-12-27)

## Açık kararlar

| Konu | Ne zaman |
|---|---|
| Varsayılan Whisper modeli | ECH-004, Lab sonucu |
| Asgari RAM, CPU ve disk | ECH-004, Lab sonucu |
| TTS gecikme ve kalite kabul sınırı | ECH-004, proje sahibi dinledikten sonra |
| GUI kütüphanesi ve paketleyici | İlk teknik prototip sonrası; geçici seçimler yukarıda, proje sahibinin kararı bekleniyor |
| Varsayılan kısayollar | ECH-005; geçici seçim yukarıda |
| Linux/VPS | İlk Windows sürümünden sonra |
| Fiyat / ticari model | Belirlenmedi |
| Sürüm numarası | İlk geliştirme tesliminde |
