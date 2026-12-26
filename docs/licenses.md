# Lisans envanteri

Belge türü: yalnız aranır

Durum: 2026-12-26 tarihinde web okumasıyla kontrol edildi. **Hukuki görüş değildir.** Metinler bir web okuma aracının özetiyle görüldü; kelimesi kelimesine inceleme yapılmadı. İndirilen paketlerin ve kurulu wheel'lerin içindeki lisans dosyaları açılmadı.

"Sürüm metni" sütunu:

- **Evet:** sabitlenen sürüm, commit veya revizyondaki metin görüldü.
- **Başka:** metin ana daldan veya "latest" sayfadan görüldü.
- **Yalnız beyan:** metin görülmedi; yalnız paket veya model sayfasındaki lisans adı görüldü.
- **Doğrulanmadı:** kaynak görülmedi.

## Ana bileşenler

| Bileşen | Sabit sürüm | Lisans | Sürüm metni | Yeniden dağıtımda istenen | Kaynak |
|---|---|---|---|---|---|
| Go çalışma zamanı ve standart kitaplık (EXE içinde) | derleme sürümü kaydedilmemiş | BSD-3 | Başka (master) | Bildirim, koşullar ve ret metni belgelerde yer alır | [LICENSE](https://raw.githubusercontent.com/golang/go/master/LICENSE) |
| Go üçüncü taraf modülü | yok ([karar kaydı](project-decisions.md)) | | | | |
| whisper.cpp + ggml | v1.9.6 (b5907), `5eaee0cc` | MIT | Evet (kaynak ağacı; sürüm ZIP'indeki LICENSE açılmadı) | Telif ve izin bildirimi kopyalarla gider | [LICENSE](https://raw.githubusercontent.com/ggml-org/whisper.cpp/5eaee0cc9024eb9e9a99469199920c8b7f5cb9ec/LICENSE) |
| Whisper model ağırlıkları (GGML) | rev `5359861c` | MIT | Yalnız beyan (HF sayfası); OpenAI MIT metni: Başka (main) | MIT bildirimi; bu revizyonda lisans metni görülmedi, OpenAI'nin metni eklenir | [HF](https://huggingface.co/ggerganov/whisper.cpp/raw/5359861c739e955e79d9a303bcbc70fb988958b1/README.md), [OpenAI](https://raw.githubusercontent.com/openai/whisper/main/LICENSE) |
| Chatterbox kodu | 0.1.7, `ab55923c` | MIT (Resemble AI) | Evet | MIT bildirimi | [LICENSE](https://raw.githubusercontent.com/resemble-ai/chatterbox/ab55923c27757c90cfcc407baa57dc25a7d25217/LICENSE) |
| Chatterbox modeli (T3 v3) | rev `5bb1f6ee` | MIT | Yalnız beyan (model kartı; revizyonda LICENSE dosyası yok) | MIT bildirimi. Kartta ayrıca kötüye kullanmama uyarısı var | [kart](https://huggingface.co/ResembleAI/chatterbox/raw/5bb1f6ee58e50c3b8d408bc82a6d3740c2db6e18/README.md) |
| Hazır ses (`conds.pt`) | rev `5bb1f6ee` | **Doğrulanmadı** | Doğrulanmadı | Kartta sesin kime ait olduğuna veya kullanım iznine dair ifade yok | aynı kart |
| resemble-perth (filigran) | `ff1c8ac5` | MIT | Evet | MIT bildirimi | [depo](https://github.com/resemble-ai/Perth/tree/ff1c8ac55a976971245cdd53c18d6131ca00d993) |
| Gömülü Python | 3.11.9 | PSF v2 ve geçmiş lisanslar | Evet (kaynak ağacı; embed ZIP'indeki LICENSE.txt açılmadı) | PSF sözleşmesi ve telif bildirimi korunur; değişiklik yapılırsa özetlenir (Echoink değiştirmiyor) | [LICENSE](https://raw.githubusercontent.com/python/cpython/v3.11.9/LICENSE) |
| Python ile gelen Microsoft çalışma dosyaları | 3.11.9 | Microsoft Distributable Code koşulları | Evet (kaynak ağacı) | Alıcılar en az o kadar koruyucu koşulları kabul eder; bildirimler değişmez; MS markası kullanılmaz; yalnız Windows; kötü amaçlı kullanım yok | [crtlicense.txt](https://raw.githubusercontent.com/python/cpython/v3.11.9/PC/crtlicense.txt) |
| Embed paketindeki OpenSSL, libffi vb. | 3.11.9 ile gelen | çeşitli | Doğrulanmadı | | |
| uv (`tools\uv.exe`) | 0.11.8 | MIT veya Apache-2.0 | Evet | Seçilen lisansın metni ve bildirimi | [MIT](https://raw.githubusercontent.com/astral-sh/uv/0.11.8/LICENSE-MIT), [Apache](https://raw.githubusercontent.com/astral-sh/uv/0.11.8/LICENSE-APACHE) |
| uv ikilisine derlenmiş Rust kitaplıkları | 0.11.8 ile gelen | çeşitli | Doğrulanmadı | | |
| PyTorch | 2.6.0+cu124 | BSD tarzı, 3 koşul | Evet (v2.6.0 etiketi) | İkili dağıtımda bildirim, koşullar ve ret metni; isimle onay ima edilmez | [LICENSE](https://raw.githubusercontent.com/pytorch/pytorch/v2.6.0/LICENSE) |
| torchaudio | 2.6.0+cu124 | BSD-2 | Evet (v2.6.0 etiketi) | BSD bildirimi | [LICENSE](https://raw.githubusercontent.com/pytorch/audio/v2.6.0/LICENSE) |

Microsoft VC++ çalışma kitaplığı pakete konmuyor; whisper DLL'lerinin gerektirip gerektirmediği incelenmedi (NOT RUN).

## torch wheel'i içindeki ikili kitaplıklar

PyTorch v2.6.0 Windows derleme betiği `torch\lib` içine cudart, cublas, cufft, cusolver, cusparse, curand, nvrtc, nvJitLink, cupti, nvToolsExt, cuDNN, Intel OpenMP (`libiomp5md.dll`), libuv ve varsa zlibwapi kopyalıyor ([copy.bat](https://github.com/pytorch/pytorch/blob/v2.6.0/.ci/pytorch/windows/internal/copy.bat)). Bu derleme betiğinden çıkan bulgudur; wheel'in kendisi incelenmedi.

| Bileşen | Sürüm metni | Metinde görülen |
|---|---|---|
| CUDA çalışma kitaplıkları | Evet ([EULA 12.4](https://docs.nvidia.com/cuda/archive/12.4.0/eula/index.html); wheel `cu124`) | Ek A, Windows için CUDA kitaplıklarını (cuDNN hariç) dağıtılabilir sayıyor. Koşullar (§1.1.2): uygulamanın kayda değer ek işlevi olur; dağıtılan dosyalara yalnız o uygulama erişir; dağıtım koşulları EULA ile uyumlu olur ve NVIDIA'nın haklarını korur; uyumsuz dağıtım NVIDIA'ya bildirilir |
| cuDNN çalışma DLL'i | Başka ([EULA "latest"](https://docs.nvidia.com/deeplearning/cudnn/latest/reference/eula.html); wheel'deki cuDNN sürümü doğrulanmadı) | Çalışma DLL'i uygulamanın parçası olarak nesne kodu biçiminde dağıtılabilir; benzer koşullar; yalnız NVIDIA GPU'lu sistemler için lisanslı |
| Intel OpenMP | Doğrulanmadı | Intel'in genel geliştirici araçları EULA'sı görüldü; bu DLL'i kapsadığı doğrulanamadı |
| libuv, zlib | Doğrulanmadı | |

## Kilitli Python paketleri

Sürümlerin tam listesi ve hash'leri [requirements.lock](../workers/chatterbox/requirements.lock) içindedir.

| Paket | Lisans | Sürüm metni | Dikkat |
|---|---|---|---|
| soxr 1.2.0 | LGPL-2.1-or-later; PFFFT BSD benzeri; nanobind BSD-3 | Evet ([README](https://raw.githubusercontent.com/dofuuz/python-soxr/v1.2.0/README.md)) | Derleme ayarında yamalı libsoxr **statik** bağlanıyor ([CMakeLists](https://github.com/dofuuz/python-soxr/blob/v1.2.0/CMakeLists.txt)) |
| soundfile 0.14.0 | BSD-3; Windows wheel'i libsndfile (LGPL) taşır | Yalnız beyan (libsndfile COPYING açılmadı) | DLL içinde FLAC, Ogg Vorbis, Opus (BSD-3), mpg123 (LGPL-2.1), LAME (LGPL v2) statik ([libsndfile-binaries](https://github.com/bastibe/libsndfile-binaries), ana dal) |
| numpy 1.26.4 | BSD-3; OpenBLAS ve LAPACK BSD-3; libgfortran GPL-3.0 (GCC istisnalı); libquadmath LGPL-2.1+ | Evet ([LICENSE_win32](https://github.com/numpy/numpy/blob/v1.26.4/tools/wheels/LICENSE_win32.txt)) | GCC kitaplıkları OpenBLAS DLL'ine statik |
| scipy 1.17.1 | BSD-3; OpenBLAS, LAPACK BSD-3; libgfortran GPL-3.0+ (GCC istisnalı) | Evet ([LICENSE_win32](https://github.com/scipy/scipy/blob/v1.17.1/tools/wheels/LICENSE_win32.txt)) | |
| certifi 2026.11.20 | MPL-2.0 | Evet ([LICENSE](https://raw.githubusercontent.com/certifi/python-certifi/2026.11.20/LICENSE)) | CA listesi Mozilla kaynaklı |
| tqdm 4.70.2 | MPL-2.0; bazı bölümler MIT | Evet ([LICENCE](https://github.com/tqdm/tqdm/blob/v4.70.2/LICENCE)) | |
| llvmlite 0.50.0 | BSD-2; LLVM Apache-2.0 (LLVM istisnalı) | Evet | LICENSE.thirdparty dosyası var |
| numba 0.68.1 | BSD-2 | Evet | |
| transformers 5.2.0, diffusers 0.29.0, tokenizers 0.22.2, huggingface-hub 1.33.0, safetensors 0.5.3 | Apache-2.0 | Evet (etiketlerdeki LICENSE) | NOTICE dosyaları kontrol edilmedi |
| onnx 1.24.0 | Apache-2.0 | Evet | |
| scikit-learn 1.9.1 | BSD-3 | Evet (COPYING) | Wheel içindeki ek DLL'ler doğrulanmadı |
| librosa 0.11.0 | ISC | Evet | |
| Pillow 13.0.0 | MIT-CMU | Evet | Gömülü C kitaplıkları doğrulanmadı |
| pyloudnorm 0.2.0 | MIT | Evet | |
| omegaconf 2.4.0 | BSD-3 | Başka (ana dal) | |
| conformer 0.3.2, spacy-pkuseg 1.0.2 | MIT | Yalnız beyan (PyPI) | |
| s3tokenizer 0.3.0 | Apache-2.0 | Yalnız beyan (PyPI) | |
| protobuf 7.37.1 | BSD-3 | Yalnız beyan (PyPI) | |
| Kilitteki diğer tüm paketler | **Doğrulanmadı** | Doğrulanmadı | Kit dağıtılmadan önce tek tek çıkarılmalı |

[MPL-2.0](https://www.mozilla.org/en-US/MPL/2.0/) §3.1–3.3: ikili dağıtımda kaynak kodu erişilebilir tutulur ve alıcıya nereden alınacağı söylenir; kendi kodumuz ayrı lisansta kalabilir.

LGPL-2.1 ve GCC istisnasının metinleri açılmadı. **Tahmin:** LGPL için kitaplığın kaynağını (soxr'da yamasıyla) vermek ve kullanıcının değiştirip yeniden derleyebilmesini engellememek gerekir; statik bağlamada yalnız DLL değiştirebilmek yetmez.

## Üç dağıtım durumu

Betiklerin yaptığı (NOT RUN): `build-package.ps1` pakete `licenses.md`, `licenses\go.txt` ve `licenses\uv.txt` koyar. `make-offline-kit.ps1` bunlara gömülü Python'un `LICENSE.txt` dosyasını ve `site-packages` içindeki `*.dist-info` lisans ve bildirim dosyalarını ekler, bulamadıklarını `licenses\EKSIK.md` içine yazar; aşağıdaki diğer dosyaları toplamaz. Bu nedenle aşağıdaki `licenses\` adlarının çoğu öneridir ve henüz yoktur.

### 1. Yalnız kendi bilgisayarında kullanım

- Pakete konması gereken lisans dosyası: **tahminen yok**, çünkü yeniden dağıtım yapılmıyor; yukarıdaki bildirim ve kaynak verme koşulları dağıtıma bağlı.
- Kullanım koşulları yine geçerli: NVIDIA EULA'ları, model kartındaki uyarı, yalnız izinli ses örneği.

### 2. İlk kurulumda resmî kaynaktan indiren paket

ZIP'in kendisi Echoink EXE'lerini (içinde Go) ve `uv.exe`'yi dağıtır. Python, torch, paketler, motor ve modeller kullanıcının bilgisayarına resmî kaynaktan iner.

- `licenses\go.txt` (Go BSD-3)
- `licenses\uv.txt` (uv MIT metni; uv'nin Rust bağımlılık bildirimleri doğrulanmadı)
- `licenses.md` (indirilen bileşenleri ve bağlantılarını bildirir)

Öneri: kurulum belgesine, indirilen bileşenlerin koşullarını kullanıcının kabul ettiği yazılsın.

### 3. Her şeyi taşıyan çevrimdışı kit

İkinci durumdakilere ek olarak:

- `licenses\whisper.cpp.txt`, `licenses\openai-whisper.txt`
- `licenses\chatterbox.txt`, `licenses\perth.txt`, model kartının kopyası
- `licenses\python-3.11.9.txt` (embed ZIP'indeki LICENSE.txt) ve Microsoft Distributable Code koşulları
- `licenses\pytorch.txt`, `licenses\torchaudio.txt`, torch wheel'inde varsa NOTICE
- `licenses\nvidia-cuda-12.4-eula.txt`, `licenses\nvidia-cudnn-eula.txt` ve alıcının kabul edeceği dağıtım koşulları
- `licenses\intel-openmp.txt`, `licenses\libuv.txt`, `licenses\zlib.txt` (**metinleri henüz belirlenmedi**)
- Her Python paketinin kendi LICENSE ve NOTICE dosyaları (wheel'lerin `dist-info` içeriği; eksiksiz olduğu doğrulanmadı)
- `licenses\lgpl-2.1.txt`, `licenses\gpl-3.0.txt`, `licenses\gcc-runtime-exception.txt`, `licenses\mpl-2.0.txt`, `licenses\apache-2.0.txt`
- `licenses\SOURCES.md`: certifi, tqdm, libsoxr (yamalı), libsndfile, mpg123, LAME ve libquadmath kaynaklarının nereden alınacağı. Öneri: LGPL bileşenlerin kaynağı kitle birlikte verilsin.

**Öneri:** `conds.pt` izni, Intel OpenMP / libuv / zlib metinleri ve "diğer paketler" satırı kapanmadan çevrimdışı kit başkasına verilmesin.

## Echoink'in kendi lisansı (karar proje sahibinin)

| Seçenek | Sonuç |
|---|---|
| Lisans koyma, tüm haklar saklı | Başkasına kullanma ve dağıtma izni verilmez; sonradan açık lisans verilebilir |
| MIT | Kısa; kapalı türevlere izin verir; açık patent hükmü yok |
| Apache-2.0 | MIT gibi izin verici; açık patent hükmü ve NOTICE düzeni var |
| GPL-3.0 | Dağıtılan türevler de açık kalır; NVIDIA kitaplıklarıyla birlikte dağıtım ayrıca hukuki inceleme ister (tahmin) |

**Öneri:** dağıtım kararı verilene kadar lisans koyma. Açık kaynak yayınlanacaksa Apache-2.0. `LICENSE` dosyası oluşturulmadı.
