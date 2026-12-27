# Ürün kapsamı ve kabul ölçütleri

Durum: hedeflenen kapsam; uygulanan ve denenenler [son oturumda](session-last.md) ve [görevlerdedir](tasks/README.md).

## Konuşmadan metne (STT)

1. Kullanıcı mikrofonu ve konuşma dilini seçer (TR/FR/EN/DE veya otomatik algılama).
2. Genel kısayol ile kaydı başlatır veya durdurur; kayıt durumunu görünür şekilde izler.
3. Ses uygun biçimde hazırlanır; Whisper motoru yerel olarak metne dönüştürür.
4. Sonuç bir önizlemede gösterilir veya kullanıcı tarafından seçilmiş otomatik yapıştırma davranışı uygulanır.
5. Metin imlecin bulunduğu desteklenen uygulamaya aktarılır.
6. Kullanıcı isterse düzeltme, kopyalama veya metin dosyası kaydetme yapabilir.

Kayıt yöntemi için iki seçenek tasarlanır: bas-konuş ve başlat/durdur. Varsayılan kısayollar kullanıcı tarafından değiştirilebilir olmalıdır. Çeviri modu ile normal transkripsiyon ayrı olmalıdır; Türkçe konuşma varsayılan olarak Türkçe yazıya çevrilir. Model kendiliğinden metni İngilizceye çevirmemelidir.

İlk sürümde kayıt bittiğinde transkripsiyon yeterlidir. Canlı kısmi transkripsiyon, gecikme ve doğruluk Lab'de karşılaştırıldıktan sonra eklenebilir. Metin düzeltme veya otomatik noktalama, orijinal anlamı değiştirmemelidir; ek LLM zorunlu değildir.

## Metinden sese (TTS)

- Uygulama veya CLI üzerinden UTF-8 metin al.
- Dil, ses profili ve desteklenen ses üretim parametreleri seçilebilir olsun.
- Chatterbox çok dilli motoruyla yeni ses üret.
- Sonucu WAV olarak kaydet, isteğe bağlı dinlet.
- Uzun metni motor sınırlarına göre güvenli parçalara ayır; kelimeleri veya cümleleri kaybetme, parça sırasını koru.
- Başarı, hata ve iptal durumlarını görünür kıl.
- MP3 gibi ek formatlar, ayrı bağımlılık ve lisans değerlendirmesi sonrasında eklenebilir.

## Ses profilleri

- Kullanıcı kendi temiz ses örneğini kaydeder veya içeri aktarır.
- Profil adı, dil, örnek dosyası, oluşturulma tarihi ve motor bilgisi saklanır.
- Aynı profil daha sonra yeniden kayıt gerektirmeden yeni metinleri seslendirmek için kullanılabilir.
- Birden çok profil oluşturma, dinleme, yeniden adlandırma ve silme desteklenir.
- Referans ses dosyası hassas kişisel veridir. Profil ve ses içeriği otomatik olarak internete gönderilmez.
- Başka bir kişinin sesi yalnızca bilgilendirilmiş ve açık izniyle kullanılmalıdır. Uygulama izinsiz kişiye bürünme ve yanıltıcı kimlik taklidi için tasarlanmamalıdır.

Referans örneği süresi ve formatına ilişkin kesin sınır, seçilen Chatterbox revizyonunun davranışı ve Lab sonuçlarına göre belirlenir.

## Masaüstü deneyimi

- Sistem tepsisinde çalışabilen arka plan uygulaması.
- STT, TTS, ses profilleri, ayarlar ve Lab alanları.
- Üretilen sesleri listeleme, dinleme, farklı kaydetme ve silme; süresi seçilebilen otomatik silme.
- Mikrofon, kayıt ve model durumunu görünür göster.
- Dil, kısayol, motor, model, işlemci iş parçacığı ve uygun donanım seçimi.
- Kayıt sırasında kaydı durdurma; işlem sırasında iptal.
- Model eksikse anlaşılır kurulum/indirme ekranı.
- İşletim sistemi açılışında başlatma kullanıcı tercihine bağlı.
- Tepsiden çıkış seçildiğinde kendi başlattığı motor süreçleri kapanmalı.
- TR/EN arayüz önerilir; dil dosyaları genişletilebilir olmalıdır.

GUI teknolojisi, erişilebilirlik, paketleme ve yerel Windows entegrasyonu bakımından değerlendirilecektir. İlk teslimde gereksiz ağır web altyapısından kaçın.

## VS Code, Codex ve diğer uygulamalara metin aktarımı

İlk yaklaşım uygulamadan bağımsız Windows entegrasyonudur. Ayrı ayrı eklenti geliştirme zorunlu değildir.

- İmlecin bulunduğu metin alanını hedefle.
- Windows panosu ve uygun giriş simülasyonu ile Unicode metin aktarımını değerlendir.
- Transferden hemen önce hedef pencereyi doğrula; odak değişmişse yanlış uygulamaya otomatik yazma, önizleme/kopyalama seçeneği sun.
- Panoyu değiştirdiğinde eski içeriğin güvenli biçimde geri yüklenmesini hedefle; kullanıcı arada panoyu değiştirdiyse yeni içeriği ezme.
- Yetki düzeyi farklı pencerelere giriş, korumalı alanlar ve bazı terminaller sınırlama getirebilir. Bunlar açıkça raporlanmalıdır.
- Gönderme/Enter tuşuna otomatik basma varsayılan olarak kapalı olmalıdır; Echoink kullanıcının sözüyle terminal komutunu kendiliğinden çalıştırmaz.

## Diğer projeler ile entegrasyon

- CLI çağrısı temel entegrasyon yöntemidir.
- Uygulama açık olduğunda CLI istekleri yerel arka plan sürecine iletilebilir.
- Uygulama kapalıysa CLI, gerekli motoru kontrollü biçimde başlatıp görev bitiminde kapatabilmeli veya kullanıcı tarafından etkinleştirilmiş kalıcı servisle konuşabilmelidir.
- Gelişmiş entegrasyon için isteğe bağlı 127.0.0.1 HTTP veya named pipe arayüzü tasarlanabilir.
- Uzak sunucu erişimi ilk sürümün kapsamı dışındadır; hiçbir port varsayılan olarak ağa açılmaz.
- Diğer projeler Echoink'in iç motorunu bilmeden belirtilen arayüzü kullanabilmelidir.

## Kabul ölçütleri

İlk sürüm için hedefler:

- [ ] Windows'ta Echoink tek giriş noktasından açılıyor.
- [ ] İki onaylı motor bağımsız adapter üzerinden çalışıyor.
- [ ] Mikrofon kaydı kullanıcı kontrolünde ve görünür.
- [ ] Gerçek Türkçe konuşma, internet kapalıyken metne çevriliyor.
- [ ] Kullanıcının odakladığı desteklenen uygulamaya Unicode metin aktarımı çalışıyor; otomatik Enter yok.
- [ ] Türkçe UTF-8 metinden gerçek WAV üretiliyor.
- [ ] İzinli ses profili kaydedilip yeniden kullanılabiliyor.
- [ ] CLI işlemleri başarı/hata durumlarını makine tarafından okunabilir şekilde bildiriyor.
- [ ] Motor eksikliği, bozuk model, mikrofon hatası ve iptal doğru yönetiliyor.
- [ ] Bir motorun arızası diğer motoru veya çekirdeği kontrolsüz biçimde düşürmüyor.
- [ ] İlk kurulumdan sonra model dosyaları mevcutken bulut erişimi zorunlu değil.
- [ ] Lab raporları gerçek süre ve kaynak kullanımı içeriyor.
- [ ] Model ve runtime sürümleri, izinler ve lisanslar belgelenmiş.
- [ ] Kullanıcı kabulü gerçek Windows ortamında alınmış.

Bu listedeki maddeler yapılmış veya doğrulanmış değildir.
