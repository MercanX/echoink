# Windows masaüstü uygulaması

Durum: kod derleniyor, mantık testleri ve gizli pencere testi geçiyor. Gerçek kısayol, tepsi, mikrofon, pano ve başka uygulamaya aktarım **NOT RUN**.

## Derleme ve başlatma
```powershell
go build -ldflags "-H windowsgui" -o bin/echoink-desktop.exe ./cmd/echoink-desktop
bin\echoink-desktop.exe
```
`--tray` pencereyi gizli başlatır. İkinci kez açılırsa çalışan pencere öne gelir. Motor ve model kurulumu CLI'dadır: [CLI](cli.md).

## Parçalar
- `internal/winint`: kısayol, tepsi, hedef pencere, pano ve metin gönderme, açılışta başlatma.
- `internal/desktop`: pencere, dikte akışı ve masaüstü ayarları. Motorlara yalnız `internal/app` üzerinden erişir.
- `locales/tr.json`, `locales/en.json`: arayüz metinleri; exe'ye gömülür.

## Arayüz teknolojisi (geçici seçim)
Doğrudan Win32 API ve Go standart kütüphanesi. Yeni bağımlılık, WebView kurulumu, web sunucusu ve ağ portu yoktur. Bedeli: görünüm sade Windows denetimleriyle sınırlıdır; koyu tema yoktur. Kalıcı karar proje sahibinindir.

## Dikte
1. Kısayola basılınca, otomatik yapıştırma açıksa ön plandaki pencere not edilir.
2. Motor ve model denetlenir. Eksikse veya tuş bu sırada bırakıldıysa mikrofon açılmaz.
3. Kayıt ekranın altındaki göstergede, tepsi simgesinde ve pencerede görünür.
4. Metin önizlemeye konur. Otomatik yapıştırma açıksa ayrıca hedefe gönderilir.

Pencere düğmesi ve tepsi menüsüyle yapılan kayıt her zaman yalnız önizlemeye gider. Esc yalnız Echoink penceresi etkinken iptal eder; başka yerdeyken tepsi menüsü kullanılır. Yeni dikte önizlemedeki metnin yerine geçer.

## Metin aktarımı
- Ön plandaki pencere değiştiyse, hedef daha yüksek yetkiliyse veya değiştirici tuşlar bırakılmadıysa yazılmaz; metin önizlemede kalır.
- Satır sonları boşluğa çevrilir; Enter gönderilmez ve bunun ayarı yoktur.
- Pano geri yüklenebiliyorsa Ctrl+V kullanılır ve önceki içerik geri konur. Kullanıcı bu arada kopyalama yaptıysa pano ezilmez.
- Pano güvenle geri yüklenemeyecekse panoya dokunulmaz, metin tuş girişi olarak yazılır.
- Pano geçmişi ve bulut panosu için dışlama biçimleri konur; resmî belgeyle karşılaştırması ve gerçek etkisi NOT RUN.

### Çalışmaması beklenen yerler (tahmin, denenmedi)
- Yönetici yetkili pencereler; Echoink normal yetkiliyken.
- Ctrl+V ile yapıştırmayan terminaller (ör. mintty).
- Panoyu 700 ms'den geç okuyan uygulamalar: eski pano içeriğini yapıştırabilir.

Buralarda Yazdır sayfasındaki "Metni kopyala" düğmesi kullanılır.

## Ayarlar ve dosyalar
Dil, STT modeli, ses aygıtı ve varsayılan ses CLI ile ortaktır. Yalnız masaüstüne ait olanlar Echoink veri klasöründe `config\desktop.json` içindedir. Üretilen sesler `output\desktop\` altında kalır; kendiliğinden silinmez.

Açılışta başlatma yalnız kullanıcı seçerse `HKCU\...\Run` altına "Echoink" değeri yazar. Değer o anki exe yolunu tutar; exe taşınırsa ayar kapatılıp yeniden açılmalıdır.

## Kapanış
Pencereyi kapatmak uygulamayı tepside bırakır. Tepsiden çıkış süren işleri iptal eder, `App.Close` ile uygulamanın başlattığı motorları kapatır ve bunlar bitince sonlanır. Windows oturumu kapanırken en çok 4 saniye beklenir.

## Eksikler
Mikrofon seçimi (varsayılan aygıt kullanılır), uygulama içinde profil örneği kaydı, kelime listesi ekranı ve model kurma düğmesi yoktur. Onay beyanı, CPU uyarısı ve motor hata ayrıntıları İngilizce arayüzde de Türkçedir.
