# Güvenlik ve gizlilik

Durum: bağlayıcı kurallar; kısmen uygulandı. Hangi bölümün yazıldığı [sistem haritasındadır](../system-map.md).

- Mikrofon yalnızca açık kullanıcı işlemiyle kayda alınır; kayıt durumu görünürdür.
- Arka planda gizli dinleme veya otomatik ağ aktarımı yoktur.
- Geçici seslerin saklanması varsayılan olarak en aza indirilir; işlem sonunda temizlenir.
- Ses profilleri, transkriptler ve günlükler yerel veri olarak tutulur; içerik loglaması varsayılan kapalıdır.
- Geçici dosya, profil ve çıktı işlemlerinde yol doğrulaması uygulanır.
- İşlem zaman aşımı, kayıt uzunluğu ve kaynak sınırları bulunur; değerler Lab sonrası belirlenir.
- HTTP entegrasyonu eklenirse yalnızca loopback, yerel erişim denetimi, istek sınırı ve kontrollü IPC.
- API anahtarı veya bulut hesabı ilk sürümün zorunlu gereksinimi değildir.
- Kullanıcı izni olmadan metin başka uygulamaya ya da sunucuya gönderilmez.
- Kullanıcı verisini silme, dışa aktarma ve profil kaldırma davranışları açıklanır.
- Profil silinince aynı uygulamada onu kullanan üretim iptal edilir; önceden tamamlanmış ses dosyaları kalır.
