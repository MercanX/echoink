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
  - Yalnız geçerli kullanıcının SID'ine açıktır; uzak istemcileri reddeder. Ad başka süreçteyse sunucu açılmaz.
  - Düşük bütünlük iki yönde de reddedilir: uygulama kendisinden düşük bütünlükteki süreçten iş almaz, CLI kendisinden düşük bütünlükteki sunucuya metin veya ses göndermez.
  - CLI içerik göndermeden önce hem sunucu sürecinin hem boru nesnesinin kullanıcısını ve bütünlük düzeyini denetler; nesne, süreç kimliği yeniden kullanılmışsa diye ayrıca denetlenir. Biri okunamazsa veya boru etiketsizse `app_untrusted` verilir ve iş yerelde çalışır. Sunucu istemcinin kimliğine bürünemez.
  - Echoink borunun sahibini yükseltilmiş uygulamada da kullanıcı yapar; sahibi Administrators grubu olan boru reddedilir. Yönetici olarak açılmış CLI sıradan uygulamaya, sıradan CLI yönetici olarak açılmış uygulamaya iş vermez; ikisi de yerelde çalışır. Yükseltilmiş süreçlerle deneme NOT RUN.
  - Uygulama borudan yalnız sürücü harfiyle başlayan tam çıktı yolunu kabul eder. Ağ (`\\sunucu`) ve aygıt (`\\?\`, `\\.\`, `\??\`, `NUL`) yolları dosya sistemine dokunulmadan reddedilir. Kullanıcının harf atadığı ağ sürücüsü ayırt edilmez, kabul edilir.
  - Borudan alınan sesin toplamı 128 MiB PCM ile sınırlıdır (bellekte 32 bit örnek olarak 256 MiB; hesap, ölçüm değil). Yer yoksa istemci sesi göndermeden bekler. Motora giden WAV gibi sonraki kopyalar bu sınırın dışındadır.
  - Yalnız seslendirme, yazıya çevirme ve durum yapılır. Mikrofon, profil, model, ayar ve komut işlemi yoktur.
  - İleti boyutu, bağlantı sayısı ve bekleme süreleri sınırlıdır; bağlantı hataları metin, transkript ve ses içermez.
  - Aynı kullanıcının öbür süreçleri güven sınırının içindedir. Bilinen sınır: bu programlar kullanıcıya görünmeden mevcut ses profiliyle ses ürettirebilir ve iş kuyruğunu doldurabilir. Başka Windows hesabıyla erişim denemesi NOT RUN.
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
