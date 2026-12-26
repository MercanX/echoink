# CLI sözleşmesi

## Uygulanan komutlar

```powershell
echoink --help
echoink doctor [--json]
echoink stt --file "kayıt.wav" --lang tr --json
echoink stt --record --record-seconds 60 --mic "KİMLİK"
echoink stt --file "kayıt.wav" --translate --clipboard
echoink microphones list
echoink tts --text "Merhaba dünya." --lang tr --output "merhaba.wav"
echoink tts --input "metin.txt" --voice "Benim sesim" --output "metin.wav" --seed 42 --json
echoink voice add --name "Benim sesim" --sample "örnek.wav" --lang tr --consent --consent-lang tr
echoink voice list
echoink voice play --name "Benim sesim"
echoink voice rename --name "Benim sesim" --to "Yeni ad"
echoink voice remove --name "Yeni ad"
echoink engines list
echoink models list
echoink models install --name base
echoink settings show
echoink settings set --lang tr --stt-model base --tts-device cuda --voice "Benim sesim"
echoink settings set --microphone "KİMLİK" --threads 4
echoink settings reset
echoink lab stt --file "kayıt.wav" --lang tr --reference "metin.txt" --words "kelimeler.txt" --json
echoink lab tts --text "Merhaba dünya." --lang tr --device cuda --runs 2
echoink lab export --format csv --output "deneyler.csv"
```

Bütün seçenekler: komutun sonuna `--help`. Hepsi `--json` kabul eder.

### Başka programdan kullanım
1. Argümanları ayrı ayrı verin; uzun metni `tts --input -` ile stdin'den UTF-8 gönderin. `stt --file -` WAV'ı stdin'den okur.
2. Önce çıkış koduna bakın, sonra stdout'taki JSON'u okuyun. İlerleme ve uyarılar stderr'dedir; uyarılar JSON'da `warnings` içinde de bulunur.

| Komut | JSON alanları |
|---|---|
| `stt` | `text`, `language`, `segments`, `model`, `audio_ms`, `elapsed_ms`, `warnings`, `notices`, `translated`, `copied` |
| `tts` | `output`, `device`, `voice`, `language`, `chunks`, `audio_ms`, `elapsed_ms`, `warnings`, `notices` |
| `microphones list`, `models install` | `microphones`, `installed` |
| `voice list` / `add`, `rename` / `play` / `remove` | `voices` / `voice` / `played` / `removed`; `rename` ve `remove` ayrıca `warnings` |
| `engines list`, `models list` | `engines`, `models` |
| `settings show`, `set`, `reset` | `settings`, `words_file`; `reset` ayrıca `backup` (eski dosya yoksa boş) |

### Davranış
- Verilmeyen dil, model, aygıt ve ses `settings` değerlerinden gelir. `--voice -` motorun kendi sesidir.
- `tts --output` zorunludur; dosya varsa üzerine yazılır. CUDA kullanılamazsa CPU'ya kendiliğinden geçilmez, hata döner.
- `voice add` için `--consent` zorunludur; beyan metni ve zamanı profile kaydedilir. Örnek 5 sn - 2 dk WAV olmalıdır.
- Kelime listesi `settings show` çıktısındaki dosyadır: satır başına bir kelime, `#` yorum. Motora ipucu olarak verilir; en çok 600 karakter kullanılır, sığmayan ve ASCII dışı kelimeler atlanır ve uyarı yazılır; işlem durmaz. Doğruluğa etkisi NOT RUN. `stt --no-words` listeyi kapatır.
- Bozuk `settings.json` ezilmez: ayarı okuyan komutlar ve `settings set` 4 ile biter. `settings reset` dosyayı aynı klasörde `settings-<kimlik>.bak` adına taşıyıp varsayılanları yazar; kelime listesine ve profillere dokunmaz.
- `voice rename` ve `voice remove` işlemi yapıp ayardaki seçimi güncelleyemezse 0 ile biter ve `warnings` yazar.
- Yalnız `[Bell]` gibi köşeli ses etiketinden oluşan bölümler metne alınmaz; konuşmayla karışık bölüm olduğu gibi kalır.
- `doctor` çıkış kodu yalnız STT'nin hazır olmasına bağlıdır; TTS durumu JSON'da `tts_ready` alanındadır.
- `lab tts` metni değil uzunluğunu kaydeder; WAV'lar veri klasöründeki `output/lab-tts` altındadır.
- `--record` mikrofonu açar; Enter kaydı bitirir, Ctrl+C iptal eder. `--mic` verilmezse `stt` ayardaki mikrofonu, `lab stt` Windows varsayılanını kullanır; `--mic -` Windows varsayılanıdır. Seçili mikrofon takılı değilse başka mikrofona geçilmez, 8 ile biter. `microphones list` mikrofonu açmaz.
- Ekran kilidi, uyku, kullanıcı değişimi, uzak bağlantının kopması ve oturum kapatma süren kaydı iptal eder: ses atılır, yazıya çevrilmez, 7 ile biter. Kayıt bittikten sonraki yazıya çevirme sürer. Bu olaylar izlenemiyorsa kayıt başlarken stderr'e uyarı yazılır.
- `models list --json` hazır olmayan modelde `code` yazar: `model_missing` (kurulu değil), `model_corrupt` (bozuk, yarım veya farklı sürüm); başka nedenlerde hata türü, örneğin `not_ready`. `download_bytes` model listesindeki indirme boyutudur; alan yoksa boyut bilinmiyor. Bugün yalnız Chatterbox'ta vardır ve Python ortamını içermez.
- `models install` modeli internetten indirir ([kurallar](security.md)); başka hiçbir komut model indirmez. Model kurulu ve sağlamsa ağa çıkmaz. Hata veya iptalde yarım dosya silinir; yeniden deneme baştan indirir.
- `stt --threads` verilmezse ayar, ayar 0 ise 4 kullanılır (işlemci sayısını aşmaz). TTS'i etkilemez.
- `stt --translate` metni İngilizce verir; varsayılan konuşulan dilde yazmaktır.
- `stt --clipboard` metni panoya da koyar. Pano hatasında metin yine çıktıya yazılır, JSON'a `error` eklenir ve 1 ile biter.
- `tts --seed` 0 ile 4294967295 arasıdır; aynı tohumun aynı sesi verdiği NOT RUN.
- `voice add --consent-lang` onaylanan ve profille saklanan beyanın dilidir (`tr` veya `en`).
- `lab stt` her modeli `--runs` kez çalıştırır; ilk çağrı soğuk, sonrakiler sıcak yazılır. Kayıtlar veri klasöründeki `lab` altındadır. `lab export` bozuk kayıt varsa dosyanın adını yazıp 4 ile biter.
- Deney kaydı ve JSON çıktısı transkripti içerir; CSV içermez. Metin ilk çağrınındır; tekrarlar farklı metin üretirse JSON'da `text_varies` doğru olur ve metin çıktısında uyarı yazılır.
- `--json` ile hata da stdout'a `{"error":{"kind","message","code"}}` olarak yazılır. `code` çeviri için kararlı ayrıntıdır (liste: `internal/core/errors.go`); ayrıntı yoksa `kind` ile aynıdır. `notices` uyarıların `code` ve `message` alanlı halidir. `doctor` ve başarısız deneylerde nesne yerine raporun kendisi döner; başarı çıkış kodundan anlaşılır.

| Çıkış kodu | `kind` | Anlam |
|---|---|---|
| 0 | - | başarı |
| 1 | `internal` | iç hata |
| 2 | `usage` | hatalı kullanım |
| 3 | `not_ready` | motor veya model hazır değil |
| 4 | `input` | geçersiz girdi |
| 5 | `engine` | motor hatası |
| 6 | `timeout` | zaman aşımı |
| 7 | `canceled` | kullanıcı iptali |
| 8 | `device` | ses aygıtı hatası (mikrofon veya hoparlör) |

## Açık uygulamaya iletme
Durum: masaüstü uygulaması sunucuyu (`internal/ipc`) başlatıyor; taklit servisle sınandı, gerçek uygulama ve motorla NOT RUN. Uygulama kapalıyken her iş komutun kendisinde çalışır ve her `tts` çağrısı modeli yeniden yükler (süreler: [Lab](../lab.md#tts-ölçümü-2026-12-26)).

- `stt` ve `tts` işi önce aynı kullanıcı, oturum ve veri kökündeki (`ECHOINK_HOME`) açık uygulamaya verir. `--local` bunu kapatır. Öbür komutlar iletilmez; `lab` ölçümü her zaman kendi sürecinde yapılır.
- Kaydı her durumda CLI yapar; uygulamaya yalnız kaydedilmiş ses gider.
- İşin nerede çalıştığı stderr'e yazılır. Stdout, JSON alanları ve hata türleri iki yolda aynıdır. Göreli `--output` komutun klasörüne göre çözülür.

| Durum | Davranış |
|---|---|
| Uygulama kapalı | Komutun kendisinde çalışır |
| Bağlantı sürümü farklı, uygulama erişilemiyor veya doğrulanamadı (başka kullanıcı, CLI'dan düşük yetki; [kurallar](security.md)) | stderr'e uyarı yazıp komutun kendisinde çalışır |
| İş iletilemeyecek kadar büyük veya `--output` ağ ya da aygıt yolu (`\\sunucu\...`, `\\?\...`) | stderr'e uyarı yazıp komutun kendisinde çalışır; ağ klasörüne yazılabilir |
| Uygulama açık ama yanıt vermiyor | 6 (`app_busy`); yerelde kendiliğinden çalışmaz, `--local` önerilir. `stt --record` kaydı bittiyse kayıt kaybolmasın diye uyarıyla komutun kendisinde yazıya çevrilir |
| Uygulamanın ses belleği dolu | Yer açılana kadar bekler; ses bu sırada gönderilmez |
| Yazıya çevirmede ses gönderilmeden bağlantı koptu | İş başlamamıştır; komutun kendisinde çalışır |
| `tts` işi veya `stt` sesi gönderilirken ya da sonra bağlantı koptu | 5 (`app_connection_lost`); yeniden çalıştırılmaz |
| Uygulama iş sürerken kapatıldı | 7; yeniden çalıştırılmaz |
| Ctrl+C | 7; uygulamadaki iş de iptal edilir |

## Kurallar

- UTF-8 metin; dosya yolu ve boşluklu argüman desteği.
- TTS uzun girdilerde dosya ve stdin desteği.
- Makine tarafından tüketilen JSON sonuç seçeneği; insan tarafından okunan sade hata mesajları.
- Normal metin/JSON çıktısı stdout; tanılama stderr.
- Başarıda 0, hatada sıfır dışı çıkış kodu; iptal ve zaman aşımı ayrıştırılır.
- CLI yardımında gerçek desteklenen seçenekler listelenir.
- Hiçbir başarısız işlem başarı gibi gösterilmez.
