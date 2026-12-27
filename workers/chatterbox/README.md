# Chatterbox worker

Chatterbox çok dilli motorunu (T3 v3) ayrı süreçte çalıştırır. Sürüm, commit ve model dosyaları [model.json](model.json), Python paketleri [requirements.lock](requirements.lock) ile sabittir.

## Kurulum (Windows x64, PowerShell)

Gerekenler: [uv](https://github.com/astral-sh/uv) (denenen 0.11.8), yaklaşık 9 GB boş disk (ortam 5 GB, model 3,2 GB, ayrıca indirme önbelleği), GPU için güncel NVIDIA sürücüsü. Sistem Python'u, PATH ve sürücüler değiştirilmez. Komutlar depo kökünden çalıştırılır.

```powershell
$r = "$env:LOCALAPPDATA\Echoink\runtimes\chatterbox"
$m = "$env:LOCALAPPDATA\Echoink\models\chatterbox\5bb1f6ee58e50c3b8d408bc82a6d3740c2db6e18"
New-Item -ItemType Directory -Force "$r\download", "$r\python", $m

# Python 3.11.9 gömülü paketi (python.org)
curl.exe -sSfL -o "$r\download\python.zip" https://www.python.org/ftp/python/3.11.9/python-3.11.9-embed-amd64.zip
(Get-FileHash "$r\download\python.zip").Hash   # 009D6BF7E3B2DDCA3D784FA09F90FE54336D5B60F0E0F305C37F400BF83CFD3B
Expand-Archive "$r\download\python.zip" "$r\python"

# Paketler; python klasörüne dokunulmaz, worker site-packages'ı kendisi ekler
$env:UV_CACHE_DIR = "$r\uv-cache"
uv pip install --python "$r\python\python.exe" --target "$r\site-packages" --torch-backend cu124 `
  --verify-hashes --override workers\chatterbox\overrides.txt -r workers\chatterbox\requirements.lock
```

Model:

```powershell
$base = "https://huggingface.co/ResembleAI/chatterbox/resolve/5bb1f6ee58e50c3b8d408bc82a6d3740c2db6e18"
foreach ($f in "conds.pt","grapheme_mtl_merged_expanded_v1.json","ve.pt","s3gen.pt","t3_mtl23ls_v3.safetensors") {
  curl.exe -sSfL --retry 3 -o "$m\$f.partial" "$base/$f"; if ($?) { Move-Item -Force "$m\$f.partial" "$m\$f" }
}
```

Worker her `load` isteğinde dosyaların SHA-256 değerini `model.json` ile karşılaştırır.

## Deneme ve ölçüm

```powershell
& "$r\python\python.exe" workers\chatterbox\tests\test_worker.py
& "$r\python\python.exe" workers\chatterbox\measure.py --device cuda --out "$env:LOCALAPPDATA\Echoink\output\tts-deneme" --cases all --warm 3 --cancel
```

`measure.py` yalnız [cases.json](cases.json) metinlerini kullanır; `--device cpu` ile CPU ölçülür.

## Başlatma

```text
<runtime>\python\python.exe <depo>\workers\chatterbox\worker.py [--model-dir <klasör>] [--threads <n>]
```

`--threads` verilmezse CPU'da 1 iş parçacığı kullanılır; daha yüksek değerlerde süreç aralıklı olarak çökmüştür ([Motorlar](../../docs/architecture/engines.md#chatterbox)). Süreç beklenmedik kapanırsa (ör. `3221225477`) yarım `<output>.partial` dosyası kalabilir; çağıran taraf worker'ı yeniden başlatır.

`--model-dir` verilmezse `%ECHOINK_HOME%` (yoksa `%LOCALAPPDATA%\Echoink`) altındaki `models\chatterbox\<revision>` kullanılır. Python ve `site-packages` aynı `<runtime>` klasöründe yan yana olmalıdır.

## Protokol 1

stdin'e ve stdout'tan satır başına bir UTF-8 JSON nesnesi. stderr günlüktür; metin içeriği yazılmaz. Port açılmaz; süreç içinde ağ bağlantısı engellidir.

Açılışta worker kendiliğinden yazar:

```json
{"event":"ready","protocol":1,"pid":1234}
```

Her isteğin boş olmayan, bekleyen işler arasında tek bir `id` metni ve `op` alanı vardır. Her istek tam bir yanıt alır: `{"id":"..","ok":true,...}` veya `{"id":"..","ok":false,"error":{"kind":"..","message":".."}}`. Okunamayan satırın yanıtında `id` `null` olur.

| op | İstek alanları | Başarılı yanıt alanları |
|---|---|---|
| `health` | — | `ready` (dosyalar yerinde, boyutlar doğru), `loaded`, `device`, `version`, `model_revision`, `detail` |
| `load` | `device`: `"cpu"` (varsayılan) veya `"cuda"` | `device`, `already_loaded`; ilk yüklemede `import_seconds`, `verify_seconds`, `load_seconds`, `torch`, `threads`, GPU'da `gpu` |
| `synthesize` | `text`, `language` (`tr`/`fr`/`en`/`de`), `output` (tam `.wav` yolu; klasör var olmalı), isteğe bağlı `voice_ref` (tam yol), `seed` (tam sayı) | `output`, `chunks`, `elapsed_seconds`, `audio_seconds`, `sample_rate`, GPU'da `vram_peak_allocated_mb`, `vram_peak_reserved_mb` |
| `cancel` | `target`: iptal edilecek isteğin `id`'si | `found` |
| `shutdown` | — | boş; süreç 0 koduyla çıkar |

`synthesize` sürerken her parçadan önce ilerleme olayı gelir:

```json
{"event":"progress","id":"r3","chunk":1,"chunks":3}
```

Örnek:

```json
{"id":"1","op":"load","device":"cuda"}
{"id":"2","op":"synthesize","text":"Merhaba dünya.","language":"tr","output":"C:\\Temp\\ses.wav"}
{"id":"3","op":"cancel","target":"2"}
{"id":"4","op":"shutdown"}
```

Davranış:

- İstekler sırayla işlenir; yalnız `cancel` sürmekte olan iş beklenmeden yanıtlanır. `health` de sırada bekler.
- `error.kind` değerleri `core.Kind` ile aynıdır: `usage`, `input`, `not_ready`, `engine`, `canceled`.
- `cuda` istenip kullanılamıyorsa `not_ready` döner; CPU'ya düşülmez. Cihaz değiştirmek için worker yeniden başlatılır.
- Çıktı önce `<output>.partial` dosyasına yazılır, başarıda yerine taşınır. İptal ve hatada dosya kalmaz; var olan `output` başarıda üzerine yazılır.
- `load` iptal edilemez; gerekirse süreç sonlandırılır. `shutdown` bekleyen ve süren üretimi iptal eder.
- stdin kapanırsa süren üretim iptal edilir ve süreç çıkar.
- Çıktı: 24 kHz, mono, PCM16 WAV. Motor her sese duyulmayan Perth filigranı ekler.
- Metin 250 karakterlik parçalara cümle, yan cümle, sonra kelime sınırından bölünür; parçalar arasına 0,15 sn sessizlik konur. En çok 20.000 karakter. `de` dilinde sıra sayısı ("am 29. Oktober") ve sık kısaltma (`Dr.`, `bzw.`, `z. B.`) noktasında cümle bitmiş sayılmaz.

## Referans ses

`voice_ref` librosa'nın okuyabildiği bir ses dosyasıdır (öneri: WAV). Motor ses çözücü için ilk 10 saniyeyi, metin modeli için ilk 6 saniyeyi, konuşmacı kimliği için dosyanın tamamını kullanır. Öneri: en az 10 saniye, tek kişi, gürültüsüz. Yalnız izni belli örnek kullanılır. `voice_ref` boşsa motorun yerleşik sesi (`conds.pt`) kullanılır. Profil her istekte yeniden hazırlanır; hazır profil saklama henüz yoktur.
