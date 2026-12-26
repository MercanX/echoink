# Paketleme

**Geçici seçim.** ZIP'lenmiş paket klasörü ve Windows PowerShell 5.1 betikleri. Gerekçe: ek paketleme aracı ve yeni bağımlılık gerektirmez, yönetici hakkı istemez, kurulum kaydıyla geri alınabilir, motor ve modeller ayrı indirilebilir. Inno Setup, WiX veya MSIX gibi bir kurucu seçilmedi; imzalama, "Uygulamalar" listesinde kayıt ve grafik sihirbaz yoktur.

**Durum: betiklerin hiçbiri çalıştırılmadı (NOT RUN), sözdizimi denetimi dahil.** İlk çalıştırma için aşağıdaki [deneme planını](#deneme-planı) izleyin.

**Lisans satırları kapanana kadar paket ve kit yalnız kendi bilgisayarınızda kullanım içindir**; başkasına vermeyin ([lisans envanteri](../docs/licenses.md)).

## Kurulum

ZIP'i boş bir klasöre açın, o klasörde:

```powershell
powershell -ExecutionPolicy Bypass -File .\install.ps1 -Whisper -Chatterbox
```

- Program `%LOCALAPPDATA%\Programs\Echoink` altına, motorlar ve modeller `%LOCALAPPDATA%\Echoink` (veya `ECHOINK_HOME`, tam yol olmalı) altına kurulur. Başlat menüsüne "Echoink" kısayolu eklenir. Her betik başta kullandığı klasörleri yazar.
- `-Whisper` ve `-Chatterbox` verilmezse yalnız program kurulur. Model seçimi: `-Models base,small` veya `-Models all` (varsayılan `base`).
- Chatterbox için yaklaşık 9 GB boş disk gerekir; GPU için güncel NVIDIA sürücüsü. Python, Conda veya uv kurmak gerekmez.
- İndirme **kaldığı yerden sürmez**: kesilirse aynı komut yeniden çalıştırılır ve yarım dosya baştan iner. Dosyalar `.partial` adıyla iner, SHA-256 tutmadan yerine geçmez.
- Kurulumun koymadığı veya sonradan elle değiştirilmiş farklı bir motor ya da model dosyası `<ad>.yedek-<zaman>` olarak saklanır; kaldırma bu yedekleri silmez.
- Elle kurulmuş (işaretsiz) `runtimes\chatterbox\python` veya `site-packages` varsa betik dokunmadan durur. `-ReplaceManual` verilirse klasör `.yedek-<zaman>` adıyla saklanır ve yenisi kurulur.
- Motorlar sonradan da kurulabilir: program klasöründeki `install-whisper.ps1`, `install-chatterbox.ps1`.

## Güncelleme

Yeni paketi ayrı klasöre açıp `update.ps1` çalıştırın. Echoink kapalı olmalıdır. Kullanıcı verisine dokunulmaz.

- Program yan klasörde (`Echoink.yeni-<kod>`) hazırlanıp doğrulanır, sonra klasör adları değiştirilir; eski sürüm bu sırada `Echoink.eski-<kod>` adını alır. Değiştirme başarısız olursa eski sürüm yerinde kalır. Program klasörüne sizin koyduğunuz dosyalar korunur.
- Betik yalnız o çalıştırmada oluşturduğu geçici klasörleri siler; elle aldığınız `Echoink.eski` gibi kopyalara dokunmaz. Silinemeyen veya yarıda kalan bir `Echoink.eski-<kod>` sonraki çalıştırmada uyarıyla bildirilir, elle silinir.
- `-Chatterbox` ile: paket sürümleri değiştiyse yenisi eskisinin yanına kurulur, yüklenebildiği denenir, sonra yer değiştirilir. Bu sırada yaklaşık 5 GB ek disk gerekir. Sürümler aynıysa yeniden kurulmaz.
- Başarılı güncellemeden sonra geri dönüş otomatik değildir: önceki paketin `install.ps1` dosyasını çalıştırın.

## Kaldırma

Program klasörünün **dışındaki** bir klasörden:

```powershell
powershell -ExecutionPolicy Bypass -File "$env:LOCALAPPDATA\Programs\Echoink\uninstall.ps1" -RemoveEngines -WhatIf
powershell -ExecutionPolicy Bypass -File "$env:LOCALAPPDATA\Programs\Echoink\uninstall.ps1" -RemoveEngines
```

`-RemoveEngines` yalnız kurulum betiklerinin koyduğu motor, çalıştırıcı ve modelleri siler; elle kurulmuş olanlar ve yedekler kalır. Program daha önce kaldırıldıysa aynı komutu paket klasöründeki `uninstall.ps1` ile verin. Ses profilleri, ayarlar, çıktılar ve Lab kayıtları silinmez.

## Paket oluşturma

Gerekenler: Go ve uv (sürüm `pins.json`; `uv.exe` pakete konur).

```powershell
.\packaging\build-package.ps1 -OutDir C:\paket -Version 0.1.0
```

Pakete `licenses\go.txt` (Go kurulumundaki `LICENSE`) ve `licenses\uv.txt` (uv deposundaki `LICENSE-MIT`, indirilir) girer. İnternet yoksa `-UvLicense <dosya>`, Go lisansı bulunamazsa `-GoLicense <dosya>` verin. Metin alınamazsa paket oluşmaz.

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
- Beklenen boyut en az Chatterbox modeli 3,2 GB ve ortam 5 GB'dır (worker README'deki değerler; kit ölçülmedi).
- `SHA256SUMS.txt` bozulmayı yakalar, kötü niyetli değiştirmeye karşı korumaz: motor ve modeller ayrıca sabit özetlerle doğrulanır, Python paketleri yalnız bu listeyle.
- **Kit yalnız kendi bilgisayarınızda kullanım içindir.** `licenses\` taşınan paketlerde bulunan lisans dosyalarını, `licenses\EKSIK.md` bulunamayanları listeler.

## Deneme planı

Tek bir Windows PowerShell 5.1 penceresinde, sırayla. Bir adım beklenen sonucu vermezse durun ve ekrandaki iletiyi kaydedin. İnternet, Go, uv (`pins.json` sürümü) ve yaklaşık 30 GB boş disk gerekir (tahmin, ölçülmedi). İlk komuttaki depo yolunu kendinize göre değiştirin.

> **Uyarılar**
> - Deneme uygulamasında Windows ile başlat ayarını açmayın.
> - Komutlara `2>&1` eklemeyin: PowerShell 5.1'de araçların uyarı satırları betiği hataya düşürür.
> - Başlamadan gerçek Echoink uygulamanızı tepsiden kapatın: uygulama tek örnek çalışır, açık kalırsa 5. adımda deneme uygulaması yerine o öne gelir.
> - `ECHOINK_HOME` yalnız ayarlandığı pencerede geçerlidir; kaybolursa betikler gerçek `%LOCALAPPDATA%\Echoink` klasörüne yazar. Bu yüzden adımlar `$env:ECHOINK_HOME` satırıyla başlar; bu satırı atlamayın.
> - Çıktının başındaki `veri klasoru:` satırı `C:\et` altında değilse durun (`Ctrl+C`).

**Hazırlık.** `C:\et` varsa plan burada biter.

```powershell
cd C:\Github\echoink
if (Test-Path C:\et) { Write-Host "DUR: C:\et zaten var" } else { New-Item -ItemType Directory C:\et | Out-Null; $env:ECHOINK_HOME = 'C:\et\veri'; Write-Host "hazir" }
```

Beklenen: `hazir`. `DUR` yazdıysa devam etmeyin.

**0. Yalnız sözdizimi.** Betikler çalıştırılmaz.

```powershell
Get-ChildItem .\packaging\*.ps1 | ForEach-Object { $t = $null; $e = $null; [void][System.Management.Automation.Language.Parser]::ParseFile($_.FullName, [ref]$t, [ref]$e); "{0}: {1} hata" -f $_.Name, $e.Count; $e }
```

Beklenen: her dosya için `0 hata`.

**1. Paket.**

```powershell
powershell -ExecutionPolicy Bypass -File .\packaging\build-package.ps1 -OutDir C:\et\paket -Version 0.0.1
dir C:\et\paket\echoink-0.0.1-win-x64\licenses
```

Beklenen: `paket:` ve `zip: ... SHA-256` satırları; `go.txt` ve `uv.txt` var.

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

Beklenen: liste boş (betik yarım dosyayı siler). Bir `.partial` kalırsa not edin; yeniden çalıştırma üzerine yazar. Sonra:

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

Beklenen: `Python 3.11.9`, sonda `chatterbox dosyalari hazir`; `doctor` chatterbox için `ok` gösterir; iki işaret satırı; `.partial` veya `.eski` klasörü yok. Ses üretimi bu planda denenmez.

**5. Güncelleme.** Önce 0.0.2 paketi:

```powershell
$env:ECHOINK_HOME = 'C:\et\veri'
powershell -ExecutionPolicy Bypass -File .\packaging\build-package.ps1 -OutDir C:\et\paket -Version 0.0.2
Set-Content C:\et\prog\benim-notum.txt "korunmali"
Start-Process C:\et\prog\echoink-desktop.exe
powershell -ExecutionPolicy Bypass -File C:\et\paket\echoink-0.0.2-win-x64\update.ps1 -InstallDir C:\et\prog -NoShortcut
```

Beklenen: `once Echoink'i kapatin` hatası, hiçbir şey değişmez. Uygulamayı tepsi simgesinden çıkış yaparak kapatın (pencereyi kapatmak yetmeyebilir), sonra:

```powershell
$env:ECHOINK_HOME = 'C:\et\veri'
powershell -ExecutionPolicy Bypass -File C:\et\paket\echoink-0.0.2-win-x64\update.ps1 -InstallDir C:\et\prog -NoShortcut -Chatterbox
(Get-Content C:\et\prog\install-manifest.json -Raw | ConvertFrom-Json).version
Get-Content C:\et\prog\benim-notum.txt
Get-ChildItem C:\et -Directory | Where-Object { $_.Name -like 'prog.*' }
```

Beklenen: `guncel:` satırları (paketler yeniden kurulmaz), `0.0.2`, `korunmali`; son komut hiçbir şey yazmaz.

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

**7. Kaldırma.**

```powershell
$env:ECHOINK_HOME = 'C:\et\veri'
New-Item -ItemType Directory -Force C:\et\veri\voices | Out-Null
Set-Content C:\et\veri\voices\koru.txt "silinmemeli"
powershell -ExecutionPolicy Bypass -File C:\et\prog\uninstall.ps1 -InstallDir C:\et\prog -RemoveEngines -WhatIf
```

Beklenen: hiçbir şey silinmez; `What if` (veya Windows dilindeki karşılığı) satırlarındaki **bütün yollar `C:\et` altındadır**. Başka bir yol görürseniz durun. Yalnız öyleyse:

```powershell
$env:ECHOINK_HOME = 'C:\et\veri'
powershell -ExecutionPolicy Bypass -File C:\et\prog\uninstall.ps1 -InstallDir C:\et\prog -RemoveEngines
Get-Content C:\et\veri\voices\koru.txt
Test-Path C:\et\veri\runtimes\chatterbox, C:\et\veri\models\whisper, C:\et\prog\echoink.exe
Get-Content C:\et\prog\benim-notum.txt
```

Beklenen: `kaldirma bitti`, `silinmemeli`, `False`, `False`, `False`, `korunmali` (sizin dosyanız ve klasörü kalır). Sonra program kaydı olmadan yeniden:

```powershell
$env:ECHOINK_HOME = 'C:\et\veri'
powershell -ExecutionPolicy Bypass -File C:\et\paket\echoink-0.0.2-win-x64\uninstall.ps1 -InstallDir C:\et\prog -RemoveEngines
```

Beklenen: hata yok, `motor/model kurulum kaydi yok`.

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

Beklenen: boş satır. `C:\et` klasörünü sonuçları kaydettikten sonra silebilirsiniz.
