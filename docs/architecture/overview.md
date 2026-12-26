# Mimari

Durum: hedef tasarım; kısmen uygulandı. Hangi bölümün yazıldığı [sistem haritasındadır](../system-map.md).

Önerilen modüler yapı:

```text
Windows kullanıcı arayüzü / sistem tepsisi / CLI
                      |
                Echoink Go Core
                      |
     +----------------+-------------------+
     |                |                   |
  STT Adapter      TTS Adapter      Windows Integration
     |                |                   |
 whisper.cpp       Python worker     Mikrofon / pano /
 yerel süreç       Chatterbox        kısayol / pencere
     |                |
 yerel model        yerel model + ses profili
```

Go; kullanıcı arayüzüyle haberleşme, komut işleme, iş kuyruğu, ayarlar, süreç yönetimi, ses profili yönetimi, kayıt, hata işleme, motor arayüzleri ve raporlama katmanını yönetir.

Whisper.cpp C/C++ çalıştırıcısı ve Chatterbox Python/PyTorch modülü kendi teknoloji yığınıyla kalacaktır. Her ikisini Go dilinde sıfırdan yeniden yazmak gerekmiyor. Bu proje için bu, bilinçli bir mimari sınırdır.

## Motor sözleşmeleri

STT adapter için: motor sağlık bilgisi, model yükleme/hazır durumu, ses veya dosya kabulü, dil seçimi, transkripsiyon, iptal, kapanış.

TTS adapter için: motor sağlık bilgisi, model yükleme/hazır durumu, metin ve dil kabulü, profil seçimi, ses üretimi, dosya yolu/metadata ve hata sonucu, iptal, kapanış.

Motorlar dış girdiyi kabuk komutu olarak çalıştırmamalıdır. Komutlar ayrı argümanlarla oluşturulmalı; dosya yolları ve girişler doğrulanmalıdır.

## İşlem ve kaynak yönetimi

- İlk POC: CLI alt süreci ile Whisper transkripsiyonu; Chatterbox için ayrı Python worker.
- Yavaş ilk yüklemeyi azaltmak için gerektiğinde modelleri bellekte tutan kalıcı süreç karşılaştırılır.
- Her motor ayrı süreç ve yaşam döngüsünde çalışır. Bir motorun arızası diğerini veya Go çekirdeğini düşürmemelidir.
- Modelin ikinci kez yüklenmemesi için CLI işi açık uygulamaya iletir (`internal/ipc`): bağlantılar ayrı ayrı işlenir, sıra ortak servisin (`internal/app`) STT ve TTS kuyruklarındadır. Sunucuyu masaüstü başlatır ([Masaüstü](desktop.md#cli-bağlantısı)); davranış [CLI](cli.md#açık-uygulamaya-iletme), sınırlar [güvenlik](security.md) belgesinde.
- Görev kimliği, durum, süre, hata ve iptal ayrı ayrı yönetilir.
- İlk sürümde aynı motor üzerinde birden fazla ağır işin eş zamanlı çalışması engellenir veya sıraya alınır.
- Boştaki motorların kapanması ve bellek boşaltma süresi ayarlanabilir olmalıdır.
- Donanım hızlandırması isteğe bağlıdır; CPU modunda çalışabilirlik Lab'de doğrulanmalıdır.
- Başlangıçta yerel motorlarla çalışmak esastır, bulut API'sine otomatik geri düşülmez.
