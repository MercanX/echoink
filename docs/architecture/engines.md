# Motorlar: araştırma ve kaynaklar

Araştırma tarihi: 2026-12-25. Echoink ölçümleri: [Lab](../lab.md#stt-ölçümü-2026-12-26). Sabitlenen sürümler: [karar kaydı](../project-decisions.md).

## Whisper.cpp

- Resmî depo: https://github.com/ggml-org/whisper.cpp
- Sürümler: https://github.com/ggml-org/whisper.cpp/releases
- CLI: https://github.com/ggml-org/whisper.cpp/blob/master/examples/cli/README.md
- Yerel HTTP sunucusu: https://github.com/ggml-org/whisper.cpp/blob/master/examples/server/README.md
- Go bağları: https://github.com/ggml-org/whisper.cpp/tree/master/bindings/go
- Modeller: https://huggingface.co/ggerganov/whisper.cpp

25 Aralık 2026 araştırmasında resmî sürüm sayfasında v1.9.6 en güncel kararlı sürüm olarak görünüyordu. C/C++ tabanlı motor CPU üzerinde çalışabilmekte, çeşitli donanım hızlandırma yöntemleri ve nicemlenmiş modeller sunmaktadır. Windows dağıtımı ve CLI/sunucu örnekleri mevcuttur. Türkçe için yalnızca İngilizceye özel .en modelleri kullanılmamalıdır. MIT lisansı ve kullanılan model/yedek kitaplık lisansları dağıtım öncesi ayrıca kaydedilmelidir.

| Çok dilli model | Resmî dokümandaki yaklaşık disk | Yaklaşık model çalışma belleği |
|---|---:|---:|
| tiny | 75 MiB | 273 MB |
| base | 142 MiB | 388 MB |
| small | 466 MiB | 852 MB |
| medium | 1.5 GiB | 2.1 GB |
| large | 2.9 GiB | 3.9 GB |

Bu değerler upstream dokümanından alınmıştır; Echoink'in ölçülmüş tüketimi değildir. Nicemleme, işlemci, iş parçacığı, bağlam ve diğer süreçler sonucu değiştirir.

## Chatterbox

- Resmî depo: https://github.com/resemble-ai/chatterbox
- Kurulum ve açıklamalar: https://github.com/resemble-ai/chatterbox/blob/master/README.md
- Çok dilli motor: https://github.com/resemble-ai/chatterbox/blob/master/src/chatterbox/mtl_tts.py
- Model kartı: https://huggingface.co/ResembleAI/chatterbox
- Bağımlılıklar: https://github.com/resemble-ai/chatterbox/blob/master/pyproject.toml
- Windows/CPU sorunu örneği: https://github.com/resemble-ai/chatterbox/issues/533

Chatterbox çok dilli ses üretimi ve referans sesle klonlama sunar. Türkçe, Fransızca ve İngilizce desteklenen dil listesindedir. Kod ve model kartı MIT lisansını belirtmektedir. Çok dilli V3 modeli 500 milyon parametreli olarak tanımlanmıştır. Nano ve Turbo İngilizce seçenekleridir; Türkçe gereksinimini tek başına karşılamazlar.

**Önemli risk:** Resmî GitHub açıklaması, Ağustos 2026 itibarıyla araştırma projesinin bakımının durdurulduğunu bildiriyor. Kullanımı yasaklanmış değildir; ancak yeni düzeltmeler ve destek garanti edilmez. Geliştirme ortamı Python 3.11/Debian 11 olarak belgelenmiştir. Windows'ta Python/PyTorch ve CPU/GPU uyumluluğu gerçek kurulumla doğrulanmalıdır. Resmî Windows desteği veya belirli donanımda çalışması doğrulanmış kabul edilemez.

Sürümü, commit'i, model revizyonunu ve transitive bağımlılıkları sabitle. Çalışan kurulumun yeniden üretilebilir olmasını sağla. Sonradan motor değişikliği gerektiğinde ana uygulama etkilenmemelidir.
