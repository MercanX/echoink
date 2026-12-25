# CLI sözleşmesi

## Uygulanan komutlar

```powershell
echoink --help
echoink doctor [--json]
echoink lab stt --file "kayıt.wav" --lang tr --reference "metin.txt" --json
echoink lab stt --record --record-seconds 60
echoink lab export --format csv --output "deneyler.csv"
```

Bütün seçenekler: `echoink lab stt --help`, `echoink lab export --help`.

- `--record` mikrofonu açar; Enter kaydı bitirir, Ctrl+C iptal eder.
- `lab stt` her modeli `--runs` kez çalıştırır; ilk çağrı soğuk, sonrakiler sıcak yazılır. Kayıtlar veri klasöründeki `lab` altındadır.
- Deney kaydı ve JSON çıktısı transkripti içerir; CSV içermez. Metin ilk çağrınındır; tekrarlar farklı metin üretirse JSON'da `text_varies` doğru olur ve metin çıktısında uyarı yazılır.
- `--json` ile hata da stdout'a `{"error":{"kind","message"}}` olarak yazılır. `doctor` ve başarısız deneylerde nesne yerine raporun kendisi döner; başarı çıkış kodundan anlaşılır.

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
| 8 | `device` | mikrofon hatası |

## Planlanan komutlar (uygulanmadı)

```powershell
echoink engines list
echoink models list
echoink stt --file "recording.wav" --lang tr
echoink stt --record --lang tr --clipboard
echoink tts --text "Merhaba dünya." --lang tr --voice benim-sesim --output "hello.wav"
echoink tts --input "metin.txt" --voice benim-sesim --output "metin.wav"
echoink voice list
echoink voice add --name benim-sesim --sample "reference.wav"
echoink voice remove --name benim-sesim
```

## Kurallar

- UTF-8 metin; dosya yolu ve boşluklu argüman desteği.
- TTS uzun girdilerde dosya ve stdin desteği.
- Makine tarafından tüketilen JSON sonuç seçeneği; insan tarafından okunan sade hata mesajları.
- Normal metin/JSON çıktısı stdout; tanılama stderr.
- Başarıda 0, hatada sıfır dışı çıkış kodu; iptal ve zaman aşımı ayrıştırılır.
- CLI yardımında gerçek desteklenen seçenekler listelenir.
- Hiçbir başarısız işlem başarı gibi gösterilmez.
