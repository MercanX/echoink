# Veriler, kurulum ve dağıtım

Durum: planlanan tasarım; henüz uygulanmadı.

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
