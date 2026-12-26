# Güvenlik ve gizlilik

Durum: bağlayıcı kurallar; kısmen uygulandı. Hangi bölümün yazıldığı [sistem haritasındadır](../system-map.md).

- Mikrofon yalnızca açık kullanıcı işlemiyle kayda alınır; kayıt durumu görünürdür.
- Arka planda gizli dinleme veya otomatik ağ aktarımı yoktur.
- Geçici seslerin saklanması varsayılan olarak en aza indirilir; işlem sonunda temizlenir.
- STT'nin geçici ses ve metin klasörü (`temp\stt-kilit-*`) iş sürerken kilitlidir. Çökmeden kalan klasör sonraki açılışta veya yazıya çevirmede hemen silinir; başka bir Echoink sürecinin kilitli klasörüne yaşı ne olursa olsun dokunulmaz. Sahibi kilitten anlaşılamayan klasör (eski sürümün `stt-*` klasörleri) 24 saat sonra silinir.
- Ses profili eklemesinin geçici klasörü (`voices\.tmp-kilit-*`) aynı kilit kuralına uyar: çökmede yarım kalan ses örneği sonraki açılışta veya eklemede hemen silinir. Eski sürümün `.tmp-*` klasörleri 1 saat sonra silinir. Temizlik tamamlanmış profillere dokunmaz.
- Yarım kalan dosya yazımı (`temp\.echoink-*.tmp`) açılışta, son değişikliği 1 saatten eskiyse silinir; sahibi belirlenemediği için yaş kuralı kullanılır. Yalnız veri kökünün `temp` klasörüne bakılır: ayar, Lab ve kullanıcının seçtiği klasörlerde kalan yarım dosyalar silinmez.
- CLI kaydı ekran kilidinde, uykuda ve oturum değişiminde iptal edilir; ses saklanmaz ([davranış](cli.md#davranış)).
- Uygulama bağlantısı (`internal/ipc`) named pipe'tır, ağ portu açmaz:
  - Yalnız geçerli kullanıcının SID'ine açıktır, daha düşük bütünlükteki süreçleri ve uzak istemcileri reddeder. Ad başka süreçteyse sunucu açılmaz.
  - İstemci, sunucunun aynı kullanıcıya ait olduğunu doğrulamadan metin veya ses göndermez; sunucu istemcinin kimliğine bürünemez.
  - Yalnız seslendirme, yazıya çevirme ve durum yapılır. Mikrofon, profil, model, ayar ve komut işlemi yoktur.
  - İleti boyutu, bağlantı sayısı ve bekleme süreleri sınırlıdır; bağlantı hataları metin, transkript ve ses içermez.
  - Aynı kullanıcının öbür süreçleri güven sınırının içindedir: onlar da uygulamaya iş verebilir. Başka Windows hesabıyla erişim denemesi NOT RUN.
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
