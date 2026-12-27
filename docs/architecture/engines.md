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

Chatterbox çok dilli ses üretimi ve referans sesle klonlama sunar. Türkçe, Fransızca, İngilizce ve Almanca desteklenen dil listesindedir. Kod ve model kartı MIT lisansını belirtmektedir. Çok dilli V3 modeli 500 milyon parametreli olarak tanımlanmıştır. Nano ve Turbo İngilizce seçenekleridir; Türkçe gereksinimini tek başına karşılamazlar.

**Önemli risk:** Resmî GitHub açıklaması, Ağustos 2026 itibarıyla araştırma projesinin bakımının durdurulduğunu bildiriyor. Kullanımı yasaklanmış değildir; ancak yeni düzeltmeler ve destek garanti edilmez. Geliştirme ortamı Python 3.11/Debian 11 olarak belgelenmiştir. Windows'ta Python/PyTorch ve CPU/GPU uyumluluğu gerçek kurulumla doğrulanmalıdır. Resmî Windows desteği veya belirli donanımda çalışması doğrulanmış kabul edilemez.

Sürümü, commit'i, model revizyonunu ve transitive bağımlılıkları sabitle. Çalışan kurulumun yeniden üretilebilir olmasını sağla. Sonradan motor değişikliği gerektiğinde ana uygulama etkilenmemelidir.

### Windows'ta doğrulanan durum (2026-12-26, ECH-003)

Sabitlenen sürüm [karar kaydında](../project-decisions.md), sayılar [Lab](../lab.md#tts-ölçümü-2026-12-26) belgesinde, worker sözleşmesi [worker README](../../workers/chatterbox/README.md) içinde.

- RTX 2060 (6 GB): TR, FR, EN ve 3 parçalı uzun metin üretildi; denenen çağrılarda çökme görülmedi.
- Disk (2026-12-27, geliştirme makinesindeki kurulum, `du`, MiB): paketler 5140 (torch 4480; içinde `*.lib` 770, `include` 52), model 3059 (`t3` yaklaşık 2045, `s3gen` 1008), Python 21, indirilen embed ZIP'i 11, `uv-cache` 149 ek. Toplam 8380 MiB (yaklaşık 8,8 GB). `uv-cache` tek başına 5186 görünür ama dosyaları `site-packages` ile sabit bağlantılıdır; silmek yalnız yaklaşık 149 MiB açar. İndirme boyutu ölçülmedi (N/A).
- Küçültme adayları (hiçbiri denenmedi, motor değişmez):
  1. Kurulumdan sonra torch `*.lib` ve `include` silinir: yaklaşık 820 MiB. Risk: yalnız C++ eklentisi derlemede gerektikleri tahmin; TTS denemesi ister. İş: küçük (kurulum betiği; sabit bağlantılı önbellek kopyası da silinmeli, dosya listesi silmeden sonra yazılmalı).
  2. Çalıştırıcı klasörüne NTFS sıkıştırması (`compact /exe:lzx`): kazanç tahminen 2 GiB veya üstü. Risk: ilk yükleme yavaşlayabilir; güncellemede yeniden uygulanır. İş: küçük, ölçüm ister.
  3. `uv-cache` ve embed ZIP'i silinir: yaklaşık 160 MiB. Risk: sonraki güncelleme paketleri yeniden indirir. İş: çok küçük.
  4. Model ağırlıklarını daha düşük hassasiyete çevirmek: kazanç tahminen 1–1,5 GiB (dosyadaki veri türü doğrulanmadı). Risk: ses kalitesi ve sabit SHA-256 düzeni bozulur. İş: büyük.
  5. Kullanılmadığı sanılan CUDA DLL'lerini silmek: torch yüklenemeyebilir; önerilmez.
- CPU: torch'un varsayılan iş parçacığı sayısıyla worker aralıklı olarak `0xC0000005` (erişim ihlali) ile kapandı. Worker CPU'da tek iş parçacığı kullanır; bu ayarda çökme görülmedi, fakat kök neden bilinmiyor. Go tarafı worker'ın her an kapanabileceğini varsaymalıdır.
- CPU üretimi sesten çok daha yavaştır (RTF 14–17); etkileşimli kullanım için uygunluğu proje sahibinin kararıdır.
- Model yüklemesi `load` sırasında iptal edilemez.
- Model dosyaları SHA-256 ile doğrulanmadan yüklenmez. Doğrulamayı paralelleştirmek veya içe aktarmayla aynı anda yürütmek denendi, toplam süre kısalmadı ([Lab](../lab.md#yükleme-hazırlığı-aşama-aşama-2026-12-27)).
- Yüklemede, checkpoint'in hemen üzerine yazdığı rastgele başlangıç ağırlıkları atlanır (2026-12-27): CUDA'da `engine.load` ortancası 27,12 sn'den 18,61 sn'ye indi ([Lab](../lab.md#tam-yükleme-cuda-2026-12-27)). Risk: model veya torch sürümü değişirse checkpoint'in yazmadığı bir tensör ilklenmemiş kalabilir; tensör karşılaştırması yinelenmelidir.
- Sayı ve tarih için ayrı bir Türkçe normalizasyon katmanı eklenmedi; telaffuz dinlenerek değerlendirilecek.
- Almanca (2026-12-27): motorun kendi sesiyle CPU'da üretilen iki cümlelik sentetik WAV, whisper.cpp `base` ile `de` ve `auto` seçiminde `de` olarak yazıya döndü. Duman denemesidir; dinlenerek telaffuz değerlendirmesi, CUDA'da Almanca üretim ve gerçek konuşmayla WER/CER NOT RUN.
