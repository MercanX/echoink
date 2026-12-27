# Windows masaüstü uygulaması

Durum: kod derleniyor, testler geçiyor. Kısayol, mikrofonla dikte, seslendirme, Not Defteri'ne yapıştırma, ekran kilidi ve uyku 2026-12-26'da gerçek kullanımda çalıştı; denenmeyenler [son oturumdadır](../session-last.md).

## Derleme ve başlatma
```powershell
go build -ldflags "-H windowsgui" -o bin/echoink-desktop.exe ./cmd/echoink-desktop
bin\echoink-desktop.exe
```
`--tray` pencereyi gizli başlatır. İkinci kez açılırsa çalışan pencere öne gelir. Yazıya çevirme modeli "Modeller" sayfasından veya CLI ile kurulur; motorların kurulumu uygulamada yoktur: [CLI](cli.md).

## Parçalar
- `internal/winint`: kısayol, tepsi, hedef pencere, pano ve metin gönderme, açılışta başlatma.
- `internal/desktop`: pencere, dikte akışı ve masaüstü ayarları. Motorlara yalnız `internal/app` üzerinden erişir.
- `locales/tr.json`, `locales/en.json`: arayüz metinleri; exe'ye gömülür.
- `internal/logogen`: simgeleri ve yazılı logoyu `docs/design/logo.png` dosyasından üretir.

## Logo ve simgeler
Logo değişirse `go run ./internal/logogen` çalıştırılır ve çıktılar depoya konur: `internal/desktop/assets/` ve `cmd/echoink-desktop/rsrc_windows_amd64.syso`. `go build` exe simgesini bu `.syso` dosyasından kendiliğinden ekler; derleme sırasında üretici çalışmaz.

- Küçük simgelerde ince ayrıntılar atılır ve sembolün içi beyazdır; neden: 16 pikselde ve koyu görev çubuğunda okunabilsin.
- Tepsi durumları renk ve şekille ayrılır: boşta sembol, kayıtta kırmızı daire, işlemde turuncu kare. Simge yüklenemezse Windows'un hazır simgeleri kullanılır.
- Yazılı logo Ayarlar sayfasındadır; pencere zemini koyuysa açık renkli olanı çizilir.
- `echoink.exe` (CLI) simgesizdir.
- Gerçek tepsi, görev çubuğu ve farklı ekran ölçeklerinde görünüm NOT RUN.

## Arayüz teknolojisi (geçici seçim)
Doğrudan Win32 API ve Go standart kütüphanesi. Yeni bağımlılık, WebView kurulumu, web sunucusu ve ağ portu yoktur. Bedeli: görünüm sade Windows denetimleriyle sınırlıdır; koyu tema yoktur. Kalıcı karar proje sahibinindir.

## Dikte
1. Kısayola basılınca, otomatik yapıştırma açıksa ön plandaki pencere not edilir.
2. Motor ve model denetlenir. Eksikse veya tuş bu sırada bırakıldıysa mikrofon açılmaz.
3. Kayıt ekranın altındaki göstergede, tepsi simgesinde ve pencerede görünür.
4. Metin önizlemeye konur. Otomatik yapıştırma açıksa ayrıca hedefe gönderilir.

Pencere düğmesi ve tepsi menüsüyle yapılan kayıt her zaman yalnız önizlemeye gider. Esc yalnız Echoink penceresi etkinken iptal eder; başka yerdeyken tepsi menüsü kullanılır. Yeni dikte önizlemedeki metnin yerine geçer.

"İngilizceye çevir" işareti her açılışta kapalıdır ve kaydedilmez. Açıkken kısayolla yapılan kaydı da etkiler; bu, kısayol ipucunda ve kayıt göstergesinde yazar. Kayıt sürerken değiştirilemez (geçici seçim).

Seçili mikrofon takılı değilse kayıt anlaşılır hatayla durur; başka mikrofona geçilmez. Dikte ve profil örneği aynı seçimi kullanır (`App.Record`).

Kayıt göstergesi ana pencereden bağımsızdır; pencere küçültülmüşken veya tepsideyken de görünmesi beklenir (ekranda NOT RUN).

### Kilit, uyku ve oturum değişimi
- Ekran kilidi, uyku, uzak oturumun kopması, kullanıcı değiştirme ve oturum kapatma süren dikteyi ve örnek kaydını iptal eder. Neden: kullanıcı başında değilken mikrofon açık kalmasın.
- Kaydedilen ses yazıya çevrilmez ve aktarılmaz. Yazıya çevirme sürüyorsa o da iptal edilir. Metin hedefe yazılırken kesilirse tam metin önizlemede kalır.
- Durma nedeni pencerede yazar ve kullanıcı dönünce görünür.
- Windows'un oturum bildirimi alınamazsa bir kez uyarı gösterilir ve her kayıtta yeniden denenir; bu durumda kilit kaydı durdurmaz.
- Gerçek kilit ve uykuda kaydın durduğu ve iletinin göründüğü denendi (2026-12-26). Uzak oturum ve kullanıcı değişimi NOT RUN; testler pencereye taklit ileti verir.

## CLI bağlantısı
Uygulama hazır olunca CLI'nın iş iletebileceği sunucuyu (`internal/ipc`) başlatır. Komutun davranışı [CLI](cli.md#açık-uygulamaya-iletme), sınırlar [güvenlik](security.md) belgesindedir.

- Gelen işin metni ve ilerlemesi yalnız komuta döner; pencerede gösterilmez, panoya veya başka uygulamaya aktarılmaz, günlüğe yazılmaz.
- Pencerenin ve CLI'nın yazıya çevirme işleri aynı sırada bekler (`dictation.line`). `App` kendi kuyruğunda beklendiğini bildirmediği için sıra masaüstünde de tutulur; böylece bekleyen dikte "Önceki yazıya çevirme işi bekleniyor…" der. Beklerken iptal edilen dikte, süren CLI işini kesmez.
- Seslendirme `App`'in kuyruğunda bekler; bekleme pencerede görünür.
- Sunucu açılamazsa uyarı gösterilir, uygulama iletmesiz çalışır.
- İkinci kez açılan uygulama sunucuya gelmeden kapanır.
- Gerçek uygulama ve motorla NOT RUN; testler gerçek boru ve taklit servis kullanır.

## Model kurma
- "Modeller" sayfası modelleri ve kurulu olup olmadıklarını gösterir. İndirme yalnız "İndir ve kur" veya "Yeniden dene" düğmesiyle başlar; internet kullanılacağı düğmenin yanında yazar.
- Model eksik ya da bozuk olduğu için dikte başlamazsa bu sayfa açılır, indirme başlamaz.
- Esc ve tepsideki iptal indirmeyi durdurmaz; sayfadaki iptal düğmesi ve uygulamadan çıkış durdurur. Yarım indirme baştan başlar.
- Model listesi eksik ve bozuk modeli ayırır. İndirme boyutu yalnız biliniyorsa yazılır.
- Chatterbox bu sayfadan kurulmaz; durumu Ayarlar'daki "Motor ve modelleri denetle" raporundadır. Yazılan boyut yalnız modeldir, Python ortamını içermez.

## Lab
"Lab" sayfası kayıtlı ölçümlerin salt okunur özetidir, transkript içermez. Ölçülmeyen değer NOT RUN, alınamayan N/A olarak kalır. Ölçüm CLI ile yapılır. Bozuk Lab kaydı sağlam kayıtları engellemez; atlandığı listenin üstünde yazar.

## Hata metinleri
Kodu bilinen hata ve uyarı arayüz dilinde gösterilir (`code.*`, `notice.*`); kodu bilinmeyende servisin iletisi gösterilir. Servise yeni kod eklenince iki dil dosyasına da metin eklenir.

## Metin aktarımı
- Ön plandaki pencere değiştiyse, hedef daha yüksek yetkiliyse veya değiştirici tuşlar bırakılmadıysa yazılmaz; metin önizlemede kalır.
- **Sınır:** aynı pencere içinde sekme veya alan değişimi her zaman fark edilmez; metin yanlış sekmeye veya alana yazılabilir. Uyarı otomatik yapıştırma ayarının yanında da vardır.
- Metin tuş girişi olarak yazılırken yarıda kesilirse "kısmen yazıldı" denir ve tam metin önizlemede kalır. Hedefteki yarım metin silinmez.
- Satır sonları boşluğa çevrilir; Enter gönderilmez ve bunun ayarı yoktur.
- Pano geri yüklenebiliyorsa Ctrl+V kullanılır ve önceki içerik geri konur. Kullanıcı bu arada kopyalama yaptıysa pano ezilmez.
- Pano güvenle geri yüklenemeyecekse panoya dokunulmaz, metin tuş girişi olarak yazılır.
- Pano geçmişi ve bulut panosu için dışlama biçimleri konur; resmî belgeyle karşılaştırması ve gerçek etkisi NOT RUN.

### Çalışmaması beklenen yerler (tahmin, denenmedi)
- Yönetici yetkili pencereler; Echoink normal yetkiliyken.
- Ctrl+V ile yapıştırmayan terminaller (ör. mintty).
- Panoyu 700 ms'den geç okuyan uygulamalar: eski pano içeriğini yapıştırabilir.

Buralarda Yazdır sayfasındaki "Metni kopyala" düğmesi kullanılır.

## Sesler
"Sesler" sayfası `output\desktop\` altındaki sesleri en yenisi üstte listeler; dinleme, durdurma, farklı kaydetme ve onaylı silme buradadır.

- Yalnız bu klasörde doğrudan duran, `echoink-<zaman>.wav` kalıbına uyan normal dosyalar görülür ve silinir. Alt klasör, bağlantı ve başka adlı dosya atlanır; klasörün kendisi bağlantıysa hiçbir şey silinmez.
- Aniden kapanmadan kalan `echoink-<zaman>.wav.partial` dosyaları listede görünmez. En az 1 günlük ve üretimde olmayanlar, otomatik silme açıksa aynı denetimlerle silinir.
- Çalan, üretilen veya kopyalanan ses silinmez; farklı kaydederken koruma dosya penceresi açılmadan başlar. Kopya bu klasöre kaydedilemez; orada otomatik silinebilirdi.
- "Otomatik silme" Kapalı, 3 saat, 12 saat, 1, 3 veya 7 gündür; ilk değer 3 gün. Süre dosya adındaki üretim zamanından sayılır. Silme açılışta ve uygulama açıkken 10 dakikada bir çalışır. Seçim "Süreyi kaydet" ile geçerli olur; hemen ses silinecekse önce adetle sorulur ve onayla yalnız sayılan sesler silinir.
- Bu sürümden önce üretilmiş sesler için ilk açılışta bir kez sorulur. "Hayır" denirse veya soru kapatılırsa bu sesler otomatik silme dışında kalır. Uygulama tepside gizli başladıysa soru pencere açılana kadar bekler; yanıt kaydedilmeden hiçbir ses otomatik silinmez.
- Uygulama açıkken sistem saati gerçek geçen süreden 5 dakikadan fazla saparsa otomatik silme durur; süresi dolmuş görünen ses varsa pencere görünürken sorulur. "Evet" yalnız sorulan sesleri siler; "Hayır" o anki bütün sesleri otomatik silme dışında bırakır. İki yanıttan sonra da silme yeni saate göre sürer.
- Bilinen sınır: uygulama kapalıyken yapılan saat değişikliği, uzun süre kapalı kalmaktan ayırt edilemez. Uygulama yanlış ileri bir saatle açılırsa sesler erken silinebilir.
- Ayar `config\sounds.json`, son sağlam kopyası `sounds.json.bak` dosyasındadır. Asıl dosya okunamaz, bozuk veya kayıpsa otomatik silme çalışmaz ve sayfada yazar; süre yeniden kaydedilince "Hayır" ile ayrılan sesler kopyadan geri gelir. Kopya da okunamazsa eski sesler tekrar sorulur ve soru, önceden ayrılanların da silinebileceğini söyler. Ayrı dosya olmasının nedeni: diğer ayarlar bozulunca veya sıfırlanınca silme davranışı değişmesin.
- Silinemeyen dosya diğerlerini durdurmaz, kullanıcıya bildirilir.
- Gerçek veri klasörü ve ekranla NOT RUN; testler geçici klasör kullanır.

## Ses profilleri
- Örnek, WAV dosyası seçilerek veya "Örnek kaydet" düğmesiyle uygulamada kaydedilerek verilir. Mikrofon yalnız bu düğmeyle açılır; aynı düğme ("Kaydı bitir") kaydı bitirir, Esc iptal eder. Örnek kaydı ile dikte aynı anda çalışmaz.
- Kayıt 16 kHz monodur (servisin bugünkü kaydı); klonlama kalitesine etkisi bilinmiyor.
- İzin beyanı işaretlenmeden profil eklenmez. Örnek veya arayüz dili değişince ve profil eklenince işaret kalkar. Beyan arayüz dilinde gösterilir ve profile aynı dilde yazılır.
- Kaydedilen örnek veri klasöründe `temp\desktop-sample.wav` olarak durur; profil eklenince, başka örnek seçilince ve çıkışta silinir. Yeni kayıt önce `temp\desktop-sample-new.wav` dosyasına yazılır ve ancak başarılı olunca eskisinin yerine geçer; iptal, hata veya kısa kayıt eski örneği silmez. Uygulama yarıda kesildiyse ikisi de sonraki açılışta, tek örnek denetiminden sonra silinir.

## Kelime listesi
"Kelimeler" sayfası CLI ile ortak `config\words.txt` dosyasını düzenler. ASCII dışı harf (ç, ğ, ı, ö, ş, ü gibi) içeren kelimeler kaydedilir ama motora verilmez; 600 karakter sınırına sığmayanlar da verilmez. Kaydettikten sonra ikisinin sayısı gösterilir. Kaydetmek dosyadaki `#` açıklama satırlarını siler. Dosya okunamazsa (ör. UTF-8 değilse) üstüne yazılmasın diye kaydetme kapalı kalır.

## Ayarlar ve dosyalar
Ayar kaydı yalnız ekrandaki alanları değiştirir; CLI'nın bu arada yaptığı diğer değişiklikler korunur. Ayar dosyası bozuksa "Varsayılana dön…" onay ister, eski dosyayı yedekler ve yedeğin yolunu gösterir.

Dil, STT modeli, mikrofon, iş parçacığı sayısı, ses aygıtı ve varsayılan ses CLI ile ortaktır. Kayıtlı mikrofon listede yoksa seçim silinmez, "listede bulunamadı" yazısıyla gösterilir. Yalnız masaüstüne ait olanlar Echoink veri klasöründe `config\desktop.json` içindedir. Üretilen seslerin saklanması [Sesler](#sesler) bölümündedir.

Açılışta başlatma yalnız kullanıcı seçerse `HKCU\...\Run` altına "Echoink" değeri yazar. Değer o anki exe yolunu tutar; exe taşınırsa ayar kapatılıp yeniden açılmalıdır.

## Kapanış
Pencereyi kapatmak uygulamayı tepside bırakır. Tepsiden çıkış süren kayıt, model indirme ve ses üretimi dahil bütün işleri iptal eder, önce CLI bağlantısını (gelen işler iptal edilir ve komuta bildirilir), sonra `App.Close` ile uygulamanın başlattığı motorları kapatır ve bunlar bitince sonlanır. Tepsiden çıkışta ve Windows oturumu kapanırken en çok 4 saniye beklenir (geçici seçim, ölçüme dayanmaz); takılan iş uygulamayı açık tutmaz. Süre dolarsa motor süreçlerini Windows Job Object kapatır, ama panonun geri yüklenmesi yarım kalabilir.

## Eksikler
- Seed ve diğer ses üretim parametreleri ekranda yoktur; seed CLI'dadır (`tts --seed`).
- Motor kurulumu ve Lab ölçümü ekrandan yapılamaz.
- Kodu olmayan hataların ve motor denetiminin ayrıntıları İngilizce arayüzde de Türkçedir.
