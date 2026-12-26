# ECH-005: Windows masaüstü, mikrofon, kısayol ve metin aktarımı

- Durum: sürüyor; kod yazıldı; ilk gerçek deneme 2026-12-26'da yapıldı ([sonuçlar](../../session-last.md#ilk-masaüstü-denemesi-2026-12-26)), aşağıda işaretsiz kalanlar açık
- Önce bitmesi gereken: ECH-004
- Kaynak: [Ürün kapsamı](../../product-scope.md), [Güvenlik](../../architecture/security.md), [Masaüstü](../../architecture/desktop.md)

## Kapsam
İşaretsiz maddelerin yanındaki not, kalan işi söyler.

- [ ] GUI kütüphanesi kararı – geçici seçim Win32 API; proje sahibinin kararı bekleniyor
- [ ] Sistem tepsisi; çıkışta motor süreçlerinin kapanması – yazıldı, ekranda denenmedi
- [ ] Bas-konuş ve başlat/durdur; değiştirilebilir genel kısayol; görünür kayıt durumu – yazıldı, pencere düğmesi ve Ctrl+Alt+Space gerçek mikrofonla çalıştı; kısayolu değiştirme ve küçültülmüşken gösterge denenmedi
- [ ] Önizleme veya otomatik yapıştırma; otomatik Enter kapalı – Not Defteri'nde çalıştı, başka uygulamada denenmedi
- [ ] Aktarımdan önce hedef pencere doğrulaması; odak değiştiyse yazmama – mantık test edildi, gerçek pencerede denenmedi
- [ ] Pano içeriğini geri yükleme; kullanıcının yeni kopyaladığını ezmeme – mantık test edildi, gerçek panoda denenmedi
- [ ] TR/EN arayüz, ayarlar, isteğe bağlı açılışta başlatma – dil ve ayar testleri geçti, açılış kaydı denenmedi
- [ ] Kelime listesi ekranı – yazıldı, gizli pencerede test edildi, ekranda denenmedi
- [ ] Uygulama içinde profil örneği kaydı; izin işaretsizken eklememe – yazıldı, taklit kayıtla test edildi, gerçek mikrofon denenmedi
- [ ] Bozuk ayar dosyasında yedekleyerek varsayılana dönme – yazıldı, test edildi; onay penceresi ekranda denenmedi
- [ ] Mikrofon seçimi; seçili mikrofon yoksa başkasına geçmeme – yazıldı, taklit aygıt listesiyle test edildi, gerçek mikrofon denenmedi
- [ ] İş parçacığı seçimi – yazıldı, test edildi, ekranda ve gerçek motorla denenmedi
- [ ] Model kurma sayfası: ilerleme, iptal, yeniden deneme – yazıldı, taklit indirmeyle test edildi, gerçek indirme denenmedi
- [ ] İngilizceye çeviri işareti – yazıldı, taklit motorla test edildi, gerçek motorla denenmedi
- [ ] Kodlu hata ve uyarılar ile izin beyanının TR/EN gösterimi – yazıldı, test edildi, ekranda denenmedi
- [ ] Lab özet sayfası – yazıldı, geçici kayıtlarla test edildi, ekranda denenmedi
- [ ] Kilit, uyku ve oturum değişiminde kaydı atma – yazıldı, gerçek kilit ve uykuda çalıştı; kullanıcı değiştirme ve uzak oturum denenmedi
- [ ] CLI'dan gelen işleri alma (IPC sunucusu) – bağlandı, gerçek boru ve taklit servisle test edildi, gerçek uygulama ve motorla denenmedi
- [ ] Kısmi yazımı ayrı bildirme; süreli çıkış; yeni örnek başarılı olana kadar eskisini koruma – yazıldı, taklitle test edildi, ekranda denenmedi
- [ ] Çalışmayan pencere ve terminallerin belgelenmesi – beklenen sınırlar yazıldı, denemeyle doğrulanmadı

## Elle deneme (işaretsizler NOT RUN)
- [x] Pencere düğmesiyle ve Ctrl+Alt+Space ile Türkçe dikte (bazı kelime hataları var)
- [x] Türkçe seslendirme
- [x] Not Defteri'ne otomatik yapıştırma
- [ ] Tarayıcı, terminal ve yönetici yetkili pencere
- [ ] Türkçe karakter, emoji ve çok satırlı metin
- [ ] Panoda resim veya dosya varken aktarım
- [ ] Kayıt sırasında pencere değiştirme
- [ ] Kısayol çakışması; mikrofon yok veya izin kapalı
- [ ] %150 ölçek ve farklı ölçekli iki ekran
- [ ] Dikte biter bitmez kısayola yeniden basma (hata düzeltildi, taklit kayıtla test edildi)
- [ ] Profil örneği kaydı, iptali ve izin işaretsizken ekleme denemesi
- [ ] Kelimeler ve Ayarlar sayfalarının en küçük pencerede iki dilde görünümü
- [ ] Tepsiden çıkınca motor süreçlerinin kapanması
- [ ] Mikrofon seçip kaydetme; seçili mikrofonu çıkarınca dikte ve örnek kaydının hata vermesi
- [ ] Eksik modeli kurma, iptal, yeniden deneme ve indirme sürerken çıkış
- [ ] İngilizceye çeviri açıkken düğmeyle ve kısayolla dikte
- [ ] Modeller ve Lab sayfalarının en küçük pencerede iki dilde görünümü
- [ ] İzin işaretliyken arayüz dilini değiştirme
- [x] Kayıt sürerken ekranı kilitleme ve uyku: kayıt duruyor, ileti görünüyor
- [ ] Örnek kaydı sürerken kilit ve uyku; kullanıcı değiştirme ve uzak oturumu koparma
- [ ] Uygulama açıkken ve kapalıyken CLI ile `stt` ve `tts`; CLI işi sürerken dikte
- [ ] Ana pencere küçültülmüşken ve tepsideyken kayıt göstergesinin görünmesi
- [ ] Uzun metin tuş girişiyle yazılırken pencere değiştirme: "kısmen yazıldı" iletisi
- [ ] Kayıt, üretim ve indirme sürerken çıkış: uygulama birkaç saniyede kapanmalı
- [ ] Aynı pencerede sekme veya alan değiştirme (her zaman fark edilmez; bilinen sınır)

## Çıkış koşulu
Desteklenen uygulamalarda kontrollü iş akışı çalışıyor.
