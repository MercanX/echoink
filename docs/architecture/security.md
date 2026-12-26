# Güvenlik ve gizlilik

Durum: bağlayıcı kurallar; kısmen uygulandı. Hangi bölümün yazıldığı [sistem haritasındadır](../system-map.md).

- Mikrofon yalnızca açık kullanıcı işlemiyle kayda alınır; kayıt durumu görünürdür.
- Arka planda gizli dinleme veya otomatik ağ aktarımı yoktur.
- Geçici seslerin saklanması varsayılan olarak en aza indirilir; işlem sonunda temizlenir.
- STT'nin geçici ses ve metin klasörü (`temp\stt-kilit-*`) iş sürerken kilitlidir. Çökmeden kalan klasör sonraki açılışta veya yazıya çevirmede hemen silinir; başka bir Echoink sürecinin kilitli klasörüne yaşı ne olursa olsun dokunulmaz. Sahibi kilitten anlaşılamayan klasör (eski sürümün `stt-*` klasörleri) 24 saat sonra silinir.
- Ses profili eklemesinin geçici klasörü (`voices\.tmp-kilit-*`) aynı kilit kuralına uyar: çökmede yarım kalan ses örneği sonraki açılışta veya eklemede hemen silinir. Eski sürümün `.tmp-*` klasörleri 1 saat sonra silinir. Temizlik tamamlanmış profillere dokunmaz.
- Ses profilleri, transkriptler ve günlükler yerel veri olarak tutulur; içerik loglaması varsayılan kapalıdır.
- Geçici dosya, profil ve çıktı işlemlerinde yol doğrulaması uygulanır.
- İşlem zaman aşımı, kayıt uzunluğu ve kaynak sınırları bulunur; değerler Lab sonrası belirlenir.
- HTTP entegrasyonu eklenirse yalnızca loopback, yerel erişim denetimi, istek sınırı ve kontrollü IPC.
- API anahtarı veya bulut hesabı ilk sürümün zorunlu gereksinimi değildir.
- Kullanıcı izni olmadan metin başka uygulamaya ya da sunucuya gönderilmez.
- Kullanıcı verisini silme, dışa aktarma ve profil kaldırma davranışları açıklanır.
- Model yalnız kullanıcının açık işlemiyle indirilir: manifestteki sabit https adresi, https dışına yönlendirme yok, çerez, kimlik ve kullanıcı verisi gönderilmez. Sunucu, her indirmede olduğu gibi IP adresini ve istenen dosyayı görür. SHA-256 tutmayan dosya yerine konmaz.
- Seçili mikrofon yoksa başka mikrofona sessizce geçilmez.
- `stt --clipboard` metni yalnız istenince panoya koyar; panoyu başka uygulamalar okuyabilir ve Windows pano geçmişi açıksa metin orada kalabilir.
- Lab özeti (`LabResults`, `LabResultsNotices`) transkript, ipucu, dosya adı ve hata iletisi içermez; bozuk kayıt uyarısı yalnız sayı verir.
- Chatterbox worker'ının hata iletileri kullanıcının metnini içermez: sabit metin, sınır, parça numarası, aygıt, model dosyası veya hata türü adıdır. Go tarafı iletiyi olduğu gibi gösterdiğinden worker'a eklenecek iletiler de bu kurala uymalıdır.
- Profil silinince aynı uygulamada onu kullanan üretim iptal edilir; önceden tamamlanmış ses dosyaları kalır.
