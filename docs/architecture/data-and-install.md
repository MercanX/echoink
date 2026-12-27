# Veriler, kurulum ve dağıtım

Durum: uygulama `engines/`, `models/`, `runtimes/`, `config/`, `voices/`, `output/`, `lab/` ve `temp/` dizinlerini kullanıyor. Kurulum, güncelleme, kaldırma ve çevrimdışı kit betikleri (geçici seçim) geliştirme makinesinde denendi; adım sonuçları ve eksikler [packaging](../../packaging/README.md) belgesindedir. Temiz veya internetsiz makinede kurulum denenmedi. Lisans durumu: [envanter](../licenses.md).

Program dosyaları veriden ayrı tutulur (`%LOCALAPPDATA%\Programs\Echoink`): güncelleme ve kaldırma veri klasörüne dokunmaz. Silme, kurulum kaydındaki (`install-manifest.json`, `config/installed-components.json`) dosyalarla sınırlıdır.

Kurulum kuralları (betiklerde yazılı; her kural ayrı ayrı denenmedi):

- Program ve Chatterbox çalıştırıcısı yan klasörde hazırlanıp doğrulandıktan sonra ad değiştirerek yerine geçer; yarıda kalan güncellemede eski sürüm geri alınır. Neden: eski ve yeni paketlerin karışmaması. Çalıştırıcı için güncelleme sırasında ek disk gerekir.
- `runtimes/chatterbox/python` ve `site-packages` içindeki `echoink-pin.txt`, Python ZIP'i ve kilit dosyalarının özetini tutar. İşaretsiz (elle kurulmuş) klasör silinmez; yalnız `-ReplaceManual` ile yedeklenip değiştirilir.
- Kurulumun koymadığı farklı motor veya model dosyası üzerine yazılmadan yedeklenir.
- İndirilen dosya yerine konmadan önce kayda `pending` olarak yazılır. Neden: kesilen kurulumun dosyası tanınsın, kullanıcının koyduğu aynı dosya ise sahiplenilmesin. Yalnız dosyanın özetine bakmak bu ikisini ayıramaz.
- Kaldırmada bırakılan dosyaların kaydı tutulur, silinenlerinki çıkarılır. Bozuk kayıtta hiçbir dosya silinmez.
- Kitteki her dosya `SHA256SUMS.txt` içinde olmalıdır. Liste imzasızdır: bozulmayı yakalar, kasıtlı değiştirmeyi yakalamaz.

Ayarlar settings.lock ile sırayla yazılır. settings reset eski dosyayı config\settings-<kimlik>.bak olarak saklar. Açılışta çökmeden kalan geçici klasörler silinir; ayrıntı [güvenlik belgesindedir](security.md).

Saklama süresi: masaüstünde üretilen sesler (`output/desktop`) varsayılan olarak 3 gün sonra otomatik silinir; süre Sesler sayfasından değiştirilir veya kapatılır. Yarım kalmış üretim dosyaları da en az 1 gün sonra silinir. Kurallar ve saat değişikliğiyle ilgili bilinen sınır: [masaüstü](desktop.md#sesler). Farklı kaydedilen kopyalar, CLI çıktıları ve ses profilleri otomatik silinmez.

## Yerel dizinler — taslak

```text
%LOCALAPPDATA%/Echoink/
  config/
  engines/
    whisper/
    chatterbox/
  runtimes/
  models/
  voices/
  output/
  lab/
  logs/
  temp/
```

Kesin dizin kullanımı Windows standartlarına ve taşınabilir kurulum gereksinimine göre uyarlanabilir. Kullanıcı tarafından belirlenmiş çıktı konumu desteklenir.

## Tek uygulama ile tek fiziksel EXE arasındaki fark

Kullanıcı tek Echoink uygulamasını açar; ses motorlarını ayrıca elle başlatması gerekmez. Ancak Chatterbox'ın Python/PyTorch bağımlılıkları ve model dosyaları, Whisper modelleri ve gerekli kitaplıklar ayrı dosyalar gerektirebilir.

Bu nedenle ilk hedef **tek kurulum paketi ve tek kullanıcı giriş noktası**dır. Tüm motorların ve modellerin fiziksel olarak tek EXE içine sıkıştırılması zorunlu değildir. Gerçekçi paketleme yöntemi Lab sonuçlarına göre seçilir. Kullanıcıya Python/Conda konfigürasyonunu elle yapma zorunluluğu mümkün olduğunca bırakılmamalıdır.

- CPU paketi temel hedef; doğrulanırsa GPU paketi opsiyonel.
- Model ve runtime sürümü manifestinde dosya kimlikleri ve SHA-256 doğrulamaları.
- İndirme kesilirse temiz hata ve tekrar deneme imkânı; kısmi dosya model olarak açılmaz.
- Modeller bir kez indirildikten sonra yerel kullanıma hazır olmalıdır.
- Kurulum ve güncelleme kullanıcı verisini silmemelidir.
- İnternet erişimi olmayan ortam için gerekli dosyaları ayrı kurulum kiti ile sağlama seçeneği değerlendirilir.
- Lisans bildirimi ve model/bağımlılık envanteri oluşturulur.
