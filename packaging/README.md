# Paketleme

**Geçici seçim.** ZIP'lenmiş paket klasörü ve Windows PowerShell 5.1 betikleri. Gerekçe: ek paketleme aracı ve yeni bağımlılık gerektirmez, yönetici hakkı istemez, kurulum kaydıyla geri alınabilir, motor ve modeller ayrı indirilebilir. Inno Setup, WiX veya MSIX gibi bir kurucu seçilmedi; imzalama ve "Uygulamalar" listesinde kayıt yoktur. Teknik olmayan kullanıcı için aynı betikleri çalıştıran [tek dosyalık kurulum programı](#tek-dosyalık-kurulum-programı) vardır.

**Durum (2026-12-27): [deneme planı](#deneme-planı) geliştirme makinesinde, eksikleriyle denendi.** Temiz veya internetsiz ikinci bilgisayar denemesi değildir.

| Adım | Sonuç |
|---|---|
| 0–2 sözdizimi, paket, whisper | geçti |
| 3 kesilen indirme | kısmen: Ctrl+C yerine yalnız `curl` durduruldu; `.partial` kalmadı, yeniden çalıştırma kurdu |
| 4 Chatterbox | geçti (ikinci çalıştırmada). Yarıda durdurulan ilk kurulumdan `python.yeni-*`, `site-packages.yeni-*` ve `python-embed-*.zip` kaldı; elle silinir |
| 5 güncelleme | geçti; uygulama açıkken reddetme NOT RUN |
| 6 çevrimdışı kit | kit (`-Models base`) 8 718 921 148 bayt, 24 625 dosya; kitten kurulum indirmesiz geçti, `doctor` iki motoru ve `base` modelini `ok` gösterdi. Kurulan kopyayla TTS ve STT NOT RUN (ekran kartı belleği doluydu); fazla dosya denetimi NOT RUN |
| 7 kaldırma | geçti (aşağıdaki `-WhatIf` düzeltmesiyle) |
| 8 Türkçe karakterli yol | NOT RUN |

`-WhatIf` hatası düzeltildi: PowerShell 5.1'de kaldırma önizlemesi `The property 'Hash' cannot be found` hatasıyla duruyordu (bir şey silmeden). **Düzeltmeden önce oluşturulan paket ve kitlerde, onlardan kurulan kopyalarda hata durur**; önizleme için yeni paketin `uninstall.ps1` betiğini `-InstallDir` ile kullanın.

Sözdizimi ve `common.ps1` işlevleri şu komutla denenir (gerçek kurulum yapmaz, `%TEMP%` altında çalışır):

```powershell
powershell -ExecutionPolicy Bypass -File packaging\tests\test-common.ps1
```

**Lisans satırları kapanana kadar ZIP paketi ve kit yalnız kendi bilgisayarınızda kullanım içindir**; başkasına vermeyin ([lisans envanteri](../docs/licenses.md)). Tek istisna `echoink-setup.exe`: Echoink'in sahibi onu deneme için verebilir, alan kişi başkasına veremez.

## Kurulum

ZIP'i boş bir klasöre açın, o klasörde:

```powershell
powershell -ExecutionPolicy Bypass -File .\install.ps1 -Whisper -Chatterbox
```

- Program `%LOCALAPPDATA%\Programs\Echoink` altına, motorlar ve modeller `%LOCALAPPDATA%\Echoink` (veya `ECHOINK_HOME`, tam yol olmalı) altına kurulur. Başlat menüsüne "Echoink" kısayolu eklenir. Her betik başta kullandığı klasörleri yazar.
- `-Whisper` ve `-Chatterbox` verilmezse yalnız program kurulur. Model seçimi: `-Models base,small` veya `-Models all` (varsayılan `base`).
- Chatterbox için yaklaşık 9 GB boş disk gerekir; GPU için güncel NVIDIA sürücüsü. Python, Conda veya uv kurmak gerekmez: uv pakette yoktur, kurulum sırasında resmî sürüm ZIP'inden geçici olarak iner. ZIP ve `uv.exe` özetleri `pins.json` ile tutmadan çalıştırılmaz.
- İndirme **kaldığı yerden sürmez**: kesilirse aynı komut yeniden çalıştırılır ve yarım dosya baştan iner. Dosyalar `<ad>.<kod>.partial` adıyla iner, SHA-256 tutmadan yerine geçmez.
- Kurulumun koymadığı veya sonradan elle değiştirilmiş farklı bir motor ya da model dosyası `<ad>.yedek-<zaman>` olarak saklanır; kaldırma bu yedekleri silmez.
- Elle kurulmuş (işaretsiz) `runtimes\chatterbox\python` veya `site-packages` varsa betik dokunmadan durur. `-ReplaceManual` verilirse klasör `.yedek-<zaman>` adıyla saklanır ve yenisi kurulur.
- Chatterbox yeni klasörü `<ad>.yeni-<kod>` adıyla hazırlar, eskisini `<ad>.eski-<kod>` yapar. Betik yalnız o çalıştırmada oluşturduğunu siler. Yarım kalan değiştirme sonraki çalıştırmada geri alınır; birden çok aday varsa betik hiçbirini silmeden durur ve adlarını yazar. Kalan klasörler (ör. elektrik kesintisinden) uyarıyla bildirilir, elle silinir.
- Motorlar sonradan da kurulabilir: program klasöründeki `install-whisper.ps1`, `install-chatterbox.ps1`.

## Güncelleme

Yeni paketi ayrı klasöre açıp `update.ps1` çalıştırın. Echoink kapalı olmalıdır. Kullanıcı verisine dokunulmaz.

- Program yan klasörde (`Echoink.yeni-<kod>`) hazırlanıp doğrulanır, sonra klasör adları değiştirilir; eski sürüm bu sırada `Echoink.eski-<kod>` adını alır. Değiştirme başarısız olursa eski sürüm yerinde kalır. Program klasörüne sizin koyduğunuz dosyalar korunur; elle değiştirdiğiniz program dosyası yeni sürümde aynı ad varsa `<ad>.kullanici-yedek-<zaman>` olarak saklanır. Boş klasörleriniz ve güncelleme sürerken eklenen veya değişen dosyalar da yeni klasöre taşınır.
- Program ve veri klasörü iç içe olamaz; junction ve kısa adlar gerçek yola çevrilerek denetlenir. Yolu okunamayan `echoink*` süreci varsa (ör. yönetici olarak açılmış) betik durur.
- Betik yalnız o çalıştırmada oluşturduğu geçici klasörleri siler; elle aldığınız `Echoink.eski` gibi kopyalara dokunmaz. Silinemeyen veya yarıda kalan bir `Echoink.eski-<kod>` sonraki çalıştırmada uyarıyla bildirilir, elle silinir.
- `-Chatterbox` ile: paket sürümleri değiştiyse yenisi eskisinin yanına kurulur, yüklenebildiği denenir, sonra yer değiştirilir. Bu sırada yaklaşık 5 GB ek disk gerekir. Sürümler aynıysa yeniden kurulmaz.
- Başarılı güncellemeden sonra geri dönüş otomatik değildir: önceki paketin `install.ps1` dosyasını çalıştırın.

## Kaldırma

Program klasörünün **dışındaki** bir klasörden:

```powershell
powershell -ExecutionPolicy Bypass -File "$env:LOCALAPPDATA\Programs\Echoink\uninstall.ps1" -RemoveEngines -WhatIf
powershell -ExecutionPolicy Bypass -File "$env:LOCALAPPDATA\Programs\Echoink\uninstall.ps1" -RemoveEngines
```

`-RemoveEngines` yalnız kurulum betiklerinin koyduğu ve **o günden beri değişmemiş** motor, çalıştırıcı ve model dosyalarını siler. Elle kurulanlar, değiştirilenler ve yedekler yerinde kalır; bırakılan dosyalar uyarıyla, veri klasöründe kalanlar sonda `yerinde duruyor:` satırlarıyla bildirilir. Program klasöründe de elle değiştirilen dosya silinmez. Program daha önce kaldırıldıysa aynı komutu paket klasöründeki `uninstall.ps1` ile verin. Ses profilleri, ayarlar, çıktılar ve Lab kayıtları silinmez.

"Değişmemiş" ölçütü:

- Motor ve model dosyaları: SHA-256, kurulum kaydındakiyle aynı olmalı. Kayıtta özet yoksa dosya kalır.
- Chatterbox `python` ve `site-packages`: binlerce dosyayı özetlemek yerine kurulumda yazılan `echoink-files.txt` listesindeki **boyut ve değişme zamanı** kullanılır. Sınır: ikisi de aynı kalacak şekilde değiştirilen dosya fark edilmez. Listede olmayan klasöre hiç dokunulmaz. Listedeki bir kaynağa ait `__pycache__` önbelleği de silinir.
- İndirme önbelleği `runtimes\chatterbox\uv-cache` içeriğine bakılmadan silinir; oraya dosya koymayın.
- Güncelleme eski çalıştırıcıyı aynı ölçütle temizler: sizin eklediğiniz veya değiştirdiğiniz dosya `<ad>.eski-<kod>` klasöründe kalır.
- Kaldırmada dosyası bırakılan `python` veya `site-packages` sonraki kurulumda elle kurulmuş sayılır (`-ReplaceManual` ister).
- Bırakılan dosya kalırsa `config\installed-components.json` silinmez; sonraki kaldırma aynı uyarıları yeniden verir.

## Bozuk kurulum kaydı

`kurulum kaydi bozuk` hatasında hiçbir dosya silinmemiştir.

1. Hatadaki `installed-components.json` dosyasının adına `.bozuk` ekleyin.
2. `install-whisper.ps1` veya `install-chatterbox.ps1` betiğini yeniden çalıştırın.

Diskte zaten duran motor ve model dosyaları kayda geri girmez, bu yüzden kaldırma onları silmez. Silinmelerini istiyorsanız 2. adımdan önce elle silin. Yalnız programı kaldırmak için `uninstall.ps1` betiğini `-RemoveEngines` olmadan çalıştırın.

## Paket oluşturma

Gerekenler: Go ve Echoink'in onaylanmış kullanım metni. Metnin tek kaynağı `packaging\licenses\echoink.txt` dosyasıdır (UTF-8). Dosya yoksa veya boşsa paket ve kurulum programı oluşmaz. Yalnız deneme için başka bir dosya `-EchoinkLicense <dosya>` ile verilir; o çıktı başkasına verilmez.

```powershell
.\packaging\build-package.ps1 -OutDir C:\paket -Version 0.1.0
```

Pakete `licenses\echoink.txt` ve `licenses\go.txt` (Go kurulumundaki `LICENSE`) girer. Go lisansı bulunamazsa `-GoLicense <dosya>` verin. uv dağıtılmadığı için metni pakete girmez.

## Tek dosyalık kurulum programı

```powershell
.\packaging\build-setup.ps1 -Version 0.1.0
```

Çıktı `bin\echoink-setup.exe`. Gerekenler ve `-GoLicense`, `-EchoinkLicense` seçenekleri paket oluşturmayla aynıdır. Penceredeki "Lisans metinleri" düğmesi Echoink metnini, lisans listesini ve Go lisansını açar. Paket ZIP'i dosyanın içindedir; motor ve modeller değildir, onlar kurulumda resmî kaynaktan iner ve SHA-256 ile denetlenir. Dosya deneme için verilebilir; koşulları `licenses\echoink.txt` içindedir. `-EchoinkLicense` ile üretilen çıktı verilmez.

1. Kullanıcı dosyaya çift tıklar. Dosya imzasızdır; Windows SmartScreen uyarı gösterebilir.
2. "Yazıya çevirme" (whisper ve `base`) seçili gelir, "Seslendirme" (Chatterbox) istenirse seçilir. "Kur"a basılır.
3. Sonda "Echoink'i aç" düğmesi çıkar.

- Paket `%TEMP%` altında yeni bir klasöre açılır, oradaki `install.ps1` çalıştırılır ve klasör silinir. İptalde alt süreçler de kapanır. İptal veya hatadan sonra program yeniden çalıştırılır; yarım dosya baştan iner.
- Ayrıntı günlüğü `%TEMP%\echoink-setup.log` dosyasındadır, bir yere gönderilmez ve her açılışta yeniden yazılır.
- Deneme seçenekleri: `-dir <tam yol>`, `-no-shortcut`, `-quiet` (penceresiz, yalnız yazıya çevirme; çıkış kodu 0 veya 1).
- Güncelleme ve kaldırma için yukarıdaki betikler kullanılır.

## Çevrimdışı kit

Kurulu ve çalışan bir makinede, açılmış paket klasöründen:

```powershell
.\make-offline-kit.ps1 -OutDir D:\echoink-kit -Models base
```

Kit bir klasördür: `app\`, `engines\`, `models\`, `runtimes\`, `licenses\`, `CONTENTS.md` (dosya ve boyut listesi), `SHA256SUMS.txt`. Çalıştırıcı, bu paketin `install-chatterbox.ps1` betiğiyle kurulmuş olmalıdır. İnternetsiz makinede:

```powershell
powershell -ExecutionPolicy Bypass -File D:\echoink-kit\app\install.ps1 -Kit D:\echoink-kit -Whisper -Chatterbox
```

- `-Models` kitte bulunanlarla aynı verilmelidir.
- Kit sürücü köküne konmaz. İçine dosya eklemeyin: `SHA256SUMS.txt` listesinde olmayan tek dosya (ör. `Thumbs.db`) bile kurulumu durdurur.
- Kitte uv yoktur ve gerekmez: Python ve paketler kurulu hâlleriyle kopyalanır. `tools\uv.exe` içeren eski kitler kendi betikleriyle kurulur.
- `-Models base` ile ölçülen kit 8,7 GB'dır (2026-12-27).
- `SHA256SUMS.txt` bozulmayı yakalar, kötü niyetli değiştirmeye karşı korumaz: motor ve modeller ayrıca sabit özetlerle doğrulanır, Python paketleri yalnız bu listeyle.
- **Kit yalnız kendi bilgisayarınızda kullanım içindir.** `licenses\` taşınan paketlerde bulunan lisans dosyalarını, `licenses\EKSIK.md` bulunamayanları listeler.

## Deneme planı

Başlat menüsünden **Windows PowerShell**'i açın (PowerShell 7 değil) ve komutları o tek pencerede sırayla yapıştırın. Bir adım beklenen sonucu vermezse durun ve ekrandaki iletiyi kaydedin. İnternet, Go ve yaklaşık 30 GB boş disk gerekir (tahmin, ölçülmedi). İlk komuttaki depo yolunu kendinize göre değiştirin.

> **Uyarılar**
> - Deneme uygulamasında Windows ile başlat ayarını açmayın.
> - Komutlara `2>&1` eklemeyin: PowerShell 5.1'de araçların uyarı satırları betiği hataya düşürür.
> - Başlamadan gerçek Echoink uygulamanızı tepsiden kapatın: uygulama tek örnek çalışır, açık kalırsa 5. adımda deneme uygulaması yerine o öne gelir.
> - `ECHOINK_HOME` yalnız ayarlandığı pencerede geçerlidir; kaybolursa betikler gerçek `%LOCALAPPDATA%\Echoink` klasörüne yazar. Bu yüzden adımlar `$env:ECHOINK_HOME` satırıyla başlar; bu satırı atlamayın.
> - Çıktının başındaki `veri klasoru:` satırı `C:\et` altında değilse durun (`Ctrl+C`).

**0. Yalnız sözdizimi.** Hiçbir betik çalıştırılmaz, hiçbir şey yazılmaz.

```powershell
cd C:\Github\echoink
Get-ChildItem .\packaging\*.ps1 | ForEach-Object { $t = $null; $e = $null; [void][System.Management.Automation.Language.Parser]::ParseFile($_.FullName, [ref]$t, [ref]$e); "{0}: {1} hata" -f $_.Name, $e.Count; $e }
```

Beklenen: dokuz dosyanın her biri için `0 hata`.

**Hazırlık.** `C:\et` varsa plan burada biter.

```powershell
go version
if (Test-Path C:\et) { Write-Host "DUR: C:\et zaten var" } else { New-Item -ItemType Directory C:\et | Out-Null; $env:ECHOINK_HOME = 'C:\et\veri'; Write-Host "hazir" }
```

Beklenen: bir Go sürüm satırı ve `hazir`. Biri eksikse veya `DUR` yazdıysa devam etmeyin.

**1. Paket.**

```powershell
powershell -ExecutionPolicy Bypass -File .\packaging\build-package.ps1 -OutDir C:\et\paket -Version 0.0.1
dir C:\et\paket\echoink-0.0.1-win-x64\licenses
```

Beklenen: `paket:` ve `zip: ... SHA-256` satırları; `echoink.txt` ve `go.txt` var.

**2. Kurulum ve whisper.**

```powershell
$env:ECHOINK_HOME = 'C:\et\veri'
powershell -ExecutionPolicy Bypass -File C:\et\paket\echoink-0.0.1-win-x64\install.ps1 -InstallDir C:\et\prog -NoShortcut -Whisper
C:\et\prog\echoink.exe doctor
```

Beklenen: başta `veri klasoru: C:\et\veri` ve `program klasoru: C:\et\prog`; `whisper hazir: base`, `Echoink 0.0.1 kuruldu`. `doctor` whisper.cpp ve `base` için `ok`, chatterbox için `not_ready` gösterir. Klasörler `C:\et` dışında görünüyorsa durun.

**3. Kesilen indirme.** İlk komutu çalıştırın; `indiriliyor:` satırından birkaç saniye sonra `Ctrl+C`'ye basın. İndirme çok hızlı biterse `-Models small` yerine `-Models medium` ile yineleyin.

```powershell
$env:ECHOINK_HOME = 'C:\et\veri'
powershell -ExecutionPolicy Bypass -File C:\et\prog\install-whisper.ps1 -Models small
Get-ChildItem C:\et\veri -Recurse -Filter *.partial | Select-Object FullName, Length
```

Beklenen: liste boş (betik yarım dosyayı siler). Bir `.partial` kalırsa adını not edin; yeniden çalıştırma ona dokunmaz, elle silinir. Sonra:

```powershell
$env:ECHOINK_HOME = 'C:\et\veri'
powershell -ExecutionPolicy Bypass -File C:\et\prog\install-whisper.ps1 -Models small
Get-ChildItem C:\et\veri -Recurse -Filter *.partial | Select-Object FullName, Length
C:\et\prog\echoink.exe doctor
```

Beklenen: model baştan iner, `whisper hazir: small`, `.partial` yok, `doctor` `small` için de `ok` gösterir.

**4. Chatterbox** (yaklaşık 9 GB indirir ve yazar).

```powershell
$env:ECHOINK_HOME = 'C:\et\veri'
powershell -ExecutionPolicy Bypass -File C:\et\prog\install-chatterbox.ps1
C:\et\prog\echoink.exe doctor
Get-Content C:\et\veri\runtimes\chatterbox\python\echoink-pin.txt, C:\et\veri\runtimes\chatterbox\site-packages\echoink-pin.txt
dir C:\et\veri\runtimes\chatterbox
```

Beklenen: `Python 3.11.9`, sonda `chatterbox dosyalari hazir`; `doctor` chatterbox için `ok` gösterir; iki işaret satırı; `dir` çıktısında `python`, `site-packages`, `uv-cache` var, adında `.partial`, `.yeni-` veya `.eski-` geçen bir şey yok. Ses üretimi bu planda denenmez.

**5. Güncelleme.** Önce 0.0.2 paketi:

```powershell
$env:ECHOINK_HOME = 'C:\et\veri'
powershell -ExecutionPolicy Bypass -File .\packaging\build-package.ps1 -OutDir C:\et\paket -Version 0.0.2
Set-Content C:\et\prog\benim-notum.txt "korunmali"
Add-Content C:\et\prog\README.md "benim degisikligim"
Start-Process C:\et\prog\echoink-desktop.exe
powershell -ExecutionPolicy Bypass -File C:\et\paket\echoink-0.0.2-win-x64\update.ps1 -InstallDir C:\et\prog -NoShortcut
```

Beklenen: `once Echoink'i kapatin` hatası, hiçbir şey değişmez. Uygulamayı tepsi simgesinden çıkış yaparak kapatın (pencereyi kapatmak yetmeyebilir), sonra:

```powershell
$env:ECHOINK_HOME = 'C:\et\veri'
powershell -ExecutionPolicy Bypass -File C:\et\paket\echoink-0.0.2-win-x64\update.ps1 -InstallDir C:\et\prog -NoShortcut -Chatterbox
(Get-Content C:\et\prog\install-manifest.json -Raw | ConvertFrom-Json).version
Get-Content C:\et\prog\benim-notum.txt
(Get-ChildItem C:\et\prog -Filter 'README.md.kullanici-yedek-*').Name
Get-ChildItem C:\et -Directory | Where-Object { $_.Name -like 'prog.*' }
```

Beklenen: `guncel:` satırları (paketler yeniden kurulmaz), `0.0.2`, `korunmali`, `README.md.kullanici-yedek-...` adlı bir dosya; son komut hiçbir şey yazmaz.

**6. Çevrimdışı kit.** Kit ayrı bir veri klasörüne kurulur.

```powershell
$env:ECHOINK_HOME = 'C:\et\veri'
powershell -ExecutionPolicy Bypass -File C:\et\prog\make-offline-kit.ps1 -OutDir C:\et\kit -Models base
dir C:\et\kit, C:\et\kit\licenses
$env:ECHOINK_HOME = 'C:\et\veri2'
powershell -ExecutionPolicy Bypass -File C:\et\kit\app\install.ps1 -Kit C:\et\kit -InstallDir C:\et\prog2 -NoShortcut -Whisper -Chatterbox
C:\et\prog2\echoink.exe doctor
```

Beklenen: `kit hazir`, `licenses\EKSIK.md` var; kurulumda `kit dogrulaniyor...`, `indiriliyor:` satırı **yok**; `doctor` iki motoru da `ok` gösterir. Bu, internetsiz temiz makine denemesi sayılmaz. Sonra fazla dosya denetimi:

```powershell
$env:ECHOINK_HOME = 'C:\et\veri2'
Set-Content C:\et\kit\fazla.txt "x"
powershell -ExecutionPolicy Bypass -File C:\et\kit\app\install.ps1 -Kit C:\et\kit -InstallDir C:\et\prog2 -NoShortcut
Remove-Item C:\et\kit\fazla.txt
$env:ECHOINK_HOME = 'C:\et\veri'
```

Beklenen: `kitte listede olmayan dosya var, kurulmadi: fazla.txt`.

**7. Kaldırma.** Önce "sizin" dosyalarınız konur ve bir model bilerek değiştirilir; kaldırma bunlara dokunmamalıdır.

```powershell
$env:ECHOINK_HOME = 'C:\et\veri'
New-Item -ItemType Directory -Force C:\et\veri\voices, C:\et\veri\runtimes\chatterbox\python.eski | Out-Null
Set-Content C:\et\veri\voices\koru.txt "silinmemeli"
Set-Content C:\et\veri\runtimes\chatterbox\python.eski\not.txt "benim yedegim"
Set-Content C:\et\veri\runtimes\chatterbox\site-packages\benim-dosyam.txt "benim"
Add-Content C:\et\veri\models\whisper\ggml-base.bin "x"
powershell -ExecutionPolicy Bypass -File C:\et\prog\uninstall.ps1 -InstallDir C:\et\prog -RemoveEngines -WhatIf
```

Beklenen: hiçbir şey silinmez; uyarılarda `benim-dosyam.txt` ve `ggml-base.bin` "bırakıldı" olarak geçer; `What if` (veya Windows dilindeki karşılığı) satırlarında `ggml-small.bin` ve `dosyayi sil` geçen çalıştırıcı satırları vardır ve **bütün yollar `C:\et` altındadır**. Başka bir yol görürseniz durun. Yalnız öyleyse:

```powershell
$env:ECHOINK_HOME = 'C:\et\veri'
powershell -ExecutionPolicy Bypass -File C:\et\prog\uninstall.ps1 -InstallDir C:\et\prog -RemoveEngines
Get-Content C:\et\veri\voices\koru.txt
Test-Path C:\et\veri\runtimes\chatterbox\python.eski\not.txt, C:\et\veri\runtimes\chatterbox\site-packages\benim-dosyam.txt, C:\et\veri\models\whisper\ggml-base.bin
Test-Path C:\et\veri\runtimes\chatterbox\python, C:\et\veri\models\whisper\ggml-small.bin, C:\et\prog\echoink.exe
Get-Content C:\et\prog\benim-notum.txt
```

Beklenen: aynı iki uyarı, `yerinde duruyor:` satırları, `kaldirma bitti`, `silinmemeli`, üç kez `True`, üç kez `False`, `korunmali`. Sonra program kaydı olmadan yeniden:

```powershell
$env:ECHOINK_HOME = 'C:\et\veri'
powershell -ExecutionPolicy Bypass -File C:\et\paket\echoink-0.0.2-win-x64\uninstall.ps1 -InstallDir C:\et\prog -RemoveEngines
```

Beklenen: hata yok; bırakılan dosyaların kaydı tutulduğu için `ggml-base.bin` ve `benim-dosyam.txt` uyarıları, `birakilan dosyalar icin kurulum kaydi tutuldu` ve `yerinde duruyor:` satırları yine görünür.

**8. Boşluklu ve Türkçe karakterli yol.** Metni bu dosyadan kopyalayın.

```powershell
$env:ECHOINK_HOME = 'C:\et\Ünlü Şık veri\'
powershell -ExecutionPolicy Bypass -File C:\et\paket\echoink-0.0.2-win-x64\install.ps1 -InstallDir "C:\et\Program ığİ öç" -NoShortcut -Whisper
& "C:\et\Program ığİ öç\echoink.exe" doctor
powershell -ExecutionPolicy Bypass -File "C:\et\Program ığİ öç\uninstall.ps1" -InstallDir "C:\et\Program ığİ öç" -RemoveEngines
```

Beklenen: başta yazılan veri klasörü sonda `\` olmadan `C:\et\Ünlü Şık veri`; kurulum, `doctor` ve kaldırma hatasız; diskteki klasör adlarında Türkçe karakterler doğru. Bu adım ses tanımayı denemez.

**Temizlik.**

```powershell
Remove-Item Env:ECHOINK_HOME
$env:ECHOINK_HOME
```

Beklenen: hiçbir çıktı yok. `C:\et` klasörünü sonuçları kaydettikten sonra silebilirsiniz.
