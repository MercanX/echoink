# Kurulu bir makineden cevrimdisi kit klasoru hazirlar (ZIP uretmez). Paket
# klasorunden calistirilir. Kaynak kurulum yalniz okunur.
#   .\make-offline-kit.ps1 -OutDir <bos klasor> [-Models base,small | all]
# Kitte ses, ayar, transkript veya cikti yoktur.
# Lisans satirlari kapanana kadar kit yalniz kendi bilgisayarinizda kullanim icindir.
param([Parameter(Mandatory = $true)][string]$OutDir, [string[]]$Models = @('base'))
. "$PSScriptRoot\common.ps1"

$ownUse = "Bu kit yalniz kendi bilgisayarinizda kullanim icindir. Lisans satirlari (licenses.md, licenses\EKSIK.md) kapanmadan baskasina vermeyin."
$data = Get-DataDir
$out = (Get-FullPath $OutDir).TrimEnd('\')
Write-Paths $data $PSScriptRoot
Write-Host "kit klasoru:     $out"
if (Test-DriveRoot $out) { throw "kit surucu kokune yazilmaz; bir klasor verin: $out" }
if ((Test-Path -LiteralPath $out) -and @(Get-ChildItem -LiteralPath $out -Force).Count -gt 0) {
    throw "kit klasoru bos olmali (yarim kalan onceki kit ise silip yeniden calistirin): $out"
}
if ("$out\".StartsWith("$data\", [StringComparison]::OrdinalIgnoreCase)) { throw "kit veri klasorunun icine yazilmaz" }

$whisper = Get-Content -LiteralPath "$PSScriptRoot\whisper-manifest.json" -Raw -Encoding UTF8 | ConvertFrom-Json
$chatter = Get-Content -LiteralPath "$PSScriptRoot\workers\chatterbox\model.json" -Raw -Encoding UTF8 | ConvertFrom-Json
$package = Get-Content -LiteralPath "$PSScriptRoot\package.json" -Raw -Encoding UTF8 | ConvertFrom-Json
$Models = @($Models | ForEach-Object { $_ -split ',' } | Where-Object { $_ })
$known = @($whisper.models.files | ForEach-Object { $_.name })
if ($Models -contains 'all') { $Models = $known }
foreach ($m in $Models) { if ($known -notcontains $m) { throw "bilinmeyen model: $m" } }
$expected = Get-RuntimePins $PSScriptRoot
foreach ($name in 'python', 'site-packages') {
    $source = "$data\runtimes\chatterbox\$name"
    if (-not (Test-Path -LiteralPath $source)) { throw "kaynakta yok: $source" }
    if ((Read-Pin $source) -ne $expected[$name]) {
        throw "calistirici bu paketin surumunde degil veya elle kurulmus: $source. Once install-chatterbox.ps1 calistirin."
    }
}

function Copy-Verified([string]$Source, [string]$Destination, [string]$Sha256) {
    if (-not (Test-Path -LiteralPath $Source)) { throw "kaynakta yok: $Source" }
    Get-PinnedFile $Source $Destination $Sha256 | Out-Null
}

function Copy-File([string]$Source, [string]$Destination) {
    New-Item -ItemType Directory -Force (Split-Path -Parent $Destination) | Out-Null
    Copy-Item -LiteralPath $Source -Destination $Destination
}

$done = $false
try {
    New-Item -ItemType Directory -Force $out | Out-Null
    foreach ($f in $package.files) { Copy-Verified (Join-Path $PSScriptRoot $f.path) (Join-Path "$out\app" $f.path) $f.sha256 }
    Copy-Item -LiteralPath "$PSScriptRoot\package.json" -Destination "$out\app\package.json"
    foreach ($f in $whisper.engine.files) { Copy-Verified "$data\engines\whisper\$($f.path)" "$out\engines\whisper\$($f.path)" $f.sha256 }
    foreach ($m in $whisper.models.files) {
        if ($Models -contains $m.name) { Copy-Verified "$data\models\whisper\$($m.path)" "$out\models\whisper\$($m.path)" $m.sha256 }
    }
    foreach ($f in $chatter.files) {
        $rel = "models\chatterbox\$($chatter.revision)\$($f.name)"
        Copy-Verified "$data\$rel" "$out\$rel" $f.sha256
    }
    # Calistirici ve paketler: yayimlanmis dosya ozeti yoktur; bu makinedeki kopya alinir.
    foreach ($name in 'python', 'site-packages') {
        $source = "$data\runtimes\chatterbox\$name"
        foreach ($file in Get-Tree $source) {
            if ($file.PSIsContainer -or $file.Extension -eq '.pyc') { continue }
            Copy-File $file.FullName (Join-Path "$out\runtimes\chatterbox\$name" $file.FullName.Substring($source.Length + 1))
        }
    }

    # Tasinan bilesenlerin lisans ve bildirim dosyalari. Metin uretilmez; yalniz
    # var olan dosya kopyalanir, bulunamayan listelenir.
    $licenses = "$out\licenses"
    $missing = New-Object Collections.Generic.List[string]
    foreach ($name in 'go.txt', 'uv.txt') {
        if (-not (Test-Path -LiteralPath "$PSScriptRoot\licenses\$name")) { throw "pakette licenses\$name yok; paketi build-package.ps1 ile yeniden olusturun" }
        Copy-File "$PSScriptRoot\licenses\$name" "$licenses\$name"
    }
    $pythonLicense = "$data\runtimes\chatterbox\python\LICENSE.txt"
    if (Test-Path -LiteralPath $pythonLicense) { Copy-File $pythonLicense "$licenses\python-3.11.9.txt" }
    else { $missing.Add('Python 3.11.9 LICENSE.txt') }
    $site = "$data\runtimes\chatterbox\site-packages"
    foreach ($info in Get-ChildItem -LiteralPath $site -Directory -Filter '*.dist-info') {
        $found = @(Get-Tree $info.FullName | Where-Object {
            -not $_.PSIsContainer -and ($_.Name -match '^(LICEN[CS]E|COPYING|NOTICE|AUTHORS)' -or $_.FullName -match '\\licenses\\')
        })
        if (@($found | Where-Object { $_.Name -notmatch '^AUTHORS' }).Count -eq 0) { $missing.Add("Python paketi: $($info.Name)") }
        foreach ($file in $found) {
            Copy-File $file.FullName "$licenses\python\$($info.Name)\$($file.FullName.Substring($info.FullName.Length + 1))"
        }
    }
    # Bu bilesenler icin kurulumda lisans dosyasi bulunmaz; elle eklenmelidir.
    foreach ($item in 'whisper.cpp ve ggml (MIT)', 'Whisper model agirliklari', 'Chatterbox modeli ve conds.pt sesi (izin dogrulanmadi)',
        'NVIDIA CUDA ve cuDNN EULA ile dagitim kosullari', 'Intel OpenMP, libuv, zlib', 'Microsoft Distributable Code kosullari',
        'LGPL-2.1, GPL-3.0, GCC istisnasi, MPL-2.0, Apache-2.0 metinleri', 'LGPL/MPL kaynak kodu bilgisi (libsoxr, libsndfile, mpg123, LAME, libquadmath, certifi, tqdm)',
        'uv ve gomulu Python icindeki ucuncu taraf kitapliklar') {
        $missing.Add($item)
    }
    @('# Kitte bulunamayan lisans ve bildirim dosyalari', '', $ownUse, '') + @($missing | ForEach-Object { "- $_" }) |
        Set-Content -LiteralPath "$licenses\EKSIK.md" -Encoding UTF8

    # CONTENTS.md ozet listesinden once yazilir: kitteki her dosya listede olmali.
    $list = New-Object Collections.Generic.List[string]
    $total = 0
    # -Force: gizli dosya da listelenmeli, yoksa kit dogrulamasi onu fazla dosya sayar.
    foreach ($file in Get-ChildItem -LiteralPath $out -Recurse -File -Force | Sort-Object FullName) {
        $list.Add("| $($file.FullName.Substring($out.Length + 1)) | $($file.Length) |")
        $total += $file.Length
    }
    @("# Echoink $($package.version) cevrimdisi kit", '', $ownUse, '', "Dosya sayisi: $($list.Count), toplam bayt: $total", '',
        "Kurulum: app\install.ps1 -Kit <bu klasor> -Whisper -Models $($Models -join ',') -Chatterbox", '',
        '| Dosya | Bayt |', '|---|---|') + $list | Set-Content -LiteralPath "$out\CONTENTS.md" -Encoding UTF8
    $sums = @(Get-ChildItem -LiteralPath $out -Recurse -File -Force | Sort-Object FullName | ForEach-Object {
        "$((Get-FileHash -LiteralPath $_.FullName).Hash.ToLower())  $($_.FullName.Substring($out.Length + 1))"
    })
    $sums | Set-Content -LiteralPath "$out\SHA256SUMS.txt.tmp" -Encoding UTF8
    Move-Item -LiteralPath "$out\SHA256SUMS.txt.tmp" -Destination "$out\SHA256SUMS.txt"
    $done = $true
} finally {
    if (-not $done) { Write-Host "KIT YARIM KALDI, kullanmayin. Silip yeniden calistirin: $out" }
}
Write-Host "kit hazir: $out ($total bayt)"
Write-Host "eksik lisans listesi: $out\licenses\EKSIK.md"
Write-Host $ownUse
