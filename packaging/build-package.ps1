# Depodan kurulum paketi (klasor + ZIP) uretir. Model, ses ve transkript girmez.
#   .\packaging\build-package.ps1 -OutDir <depo disinda klasor> [-Version 0.1.0] [-Uv <uv.exe>]
#       [-GoLicense <dosya>] [-UvLicense <dosya>]
# Lisans metinleri dosyadan veya resmi kaynaktan alinir; alinamazsa paket olusmaz.
param(
    [Parameter(Mandatory = $true)][string]$OutDir,
    [string]$Version = '0.0.0-dev',
    [string]$Uv,
    [string]$GoLicense,
    [string]$UvLicense
)
. "$PSScriptRoot\common.ps1"

$repo = Split-Path -Parent $PSScriptRoot
$out = (Get-FullPath $OutDir).TrimEnd('\')
Write-Host "depo:            $repo"
Write-Host "cikti klasoru:   $out"
if ("$out\".StartsWith("$repo\", [StringComparison]::OrdinalIgnoreCase)) { throw "cikti klasoru depo disinda olmali" }
if ($Version -notmatch '^[0-9A-Za-z.\-]+$') { throw "gecersiz surum: $Version" }
$pkg = Join-Path $out "echoink-$Version-win-x64"
$zip = "$pkg.zip"
if ((Test-Path -LiteralPath $pkg) -or (Test-Path -LiteralPath $zip)) {
    throw "cikti zaten var (yarim kalan onceki deneme ise ikisini de silin): $pkg"
}

$pins = Get-Content -LiteralPath "$PSScriptRoot\pins.json" -Raw -Encoding UTF8 | ConvertFrom-Json
if (-not $Uv) { $Uv = (Get-Command uv.exe).Source } else { $Uv = Get-FullPath $Uv }
# Ozet, dosya calistirilmadan once denetlenir.
if (-not (Test-Hash $Uv $pins.uv_exe.sha256)) {
    throw "uv.exe sabit SHA-256 ile uyusmuyor: $Uv. Resmi paketten cikarilan uv.exe'yi -Uv ile verin: $($pins.uv_exe.source)"
}
$uvVersion = & $Uv --version
if ("$uvVersion" -notmatch "^uv $([regex]::Escape($pins.uv_version))\b") { throw "uv $($pins.uv_version) gerekli, bulunan: $uvVersion" }

if (-not $GoLicense) {
    $goroot = & go env GOROOT
    if ($LASTEXITCODE -ne 0) { throw "go env GOROOT basarisiz" }
    $GoLicense = Join-Path "$goroot" 'LICENSE'
} else { $GoLicense = Get-FullPath $GoLicense }
if (-not (Test-Path -LiteralPath $GoLicense -PathType Leaf)) { throw "Go lisans dosyasi yok: $GoLicense (-GoLicense ile verin)" }
if ($UvLicense) {
    $UvLicense = Get-FullPath $UvLicense
    if (-not (Test-Path -LiteralPath $UvLicense -PathType Leaf)) { throw "uv lisans dosyasi yok: $UvLicense" }
}

$done = $false
try {
    New-Item -ItemType Directory -Force "$pkg\tools", "$pkg\workers\chatterbox", "$pkg\licenses" | Out-Null
    Copy-Item -LiteralPath $GoLicense -Destination "$pkg\licenses\go.txt"
    if ($UvLicense) {
        Copy-Item -LiteralPath $UvLicense -Destination "$pkg\licenses\uv.txt"
    } else {
        $url = "https://raw.githubusercontent.com/astral-sh/uv/$($pins.uv_version)/LICENSE-MIT"
        & curl.exe -fsSL --proto '=https' --retry 3 --connect-timeout 30 -o "$pkg\licenses\uv.txt" $url
        if ($LASTEXITCODE -ne 0) { throw "uv lisans metni alinamadi (curl kodu $LASTEXITCODE): $url (-UvLicense ile dosya verin)" }
    }
    # Yanlis veya bos dosyayi yakalamak icin; metnin tamligini kanitlamaz.
    foreach ($check in @(@('go.txt', 'Redistribution and use'), @('uv.txt', 'Permission is hereby granted'))) {
        if (-not (Select-String -LiteralPath "$pkg\licenses\$($check[0])" -SimpleMatch $check[1] -Quiet)) {
            throw "licenses\$($check[0]) beklenen lisans metni degil"
        }
    }

    Push-Location $repo
    try {
        & go build -trimpath -o "$pkg\echoink.exe" ./cmd/echoink
        if ($LASTEXITCODE -ne 0) { throw "go build (cli) basarisiz" }
        & go build -trimpath -ldflags '-H windowsgui' -o "$pkg\echoink-desktop.exe" ./cmd/echoink-desktop
        if ($LASTEXITCODE -ne 0) { throw "go build (desktop) basarisiz" }
    } finally { Pop-Location }

    # Acik dosya listesi: __pycache__, testler ve olcum ciktisi pakete girmez.
    foreach ($f in 'worker.py', 'engine.py', 'chunking.py', 'errors.py', 'model.json', 'requirements.lock', 'overrides.txt', 'README.md') {
        Copy-Item -LiteralPath "$repo\workers\chatterbox\$f" -Destination "$pkg\workers\chatterbox\$f"
    }
    foreach ($f in 'common.ps1', 'install.ps1', 'update.ps1', 'uninstall.ps1', 'install-whisper.ps1', 'install-chatterbox.ps1', 'make-offline-kit.ps1', 'pins.json', 'README.md') {
        Copy-Item -LiteralPath "$PSScriptRoot\$f" -Destination "$pkg\$f"
    }
    Copy-Item -LiteralPath "$repo\internal\stt\manifest.json" -Destination "$pkg\whisper-manifest.json"
    Copy-Item -LiteralPath "$repo\docs\licenses.md" -Destination "$pkg\licenses.md"
    Copy-Item -LiteralPath $Uv -Destination "$pkg\tools\uv.exe"
    if (-not (Test-Hash "$pkg\tools\uv.exe" $pins.uv_exe.sha256)) { throw "pakete kopyalanan uv.exe sabit SHA-256 ile uyusmuyor" }

    $files = @(Get-ChildItem -LiteralPath $pkg -Recurse -File | Sort-Object FullName | ForEach-Object {
        @{ path = $_.FullName.Substring($pkg.Length + 1); size = $_.Length; sha256 = (Get-FileHash -LiteralPath $_.FullName).Hash.ToLower() }
    })
    @{ version = $Version; files = $files } | ConvertTo-Json -Depth 3 | Set-Content -LiteralPath "$pkg\package.json" -Encoding UTF8
    Compress-Archive -Path "$pkg\*" -DestinationPath $zip
    $done = $true
} finally {
    if (-not $done) { Write-Host "PAKET YARIM KALDI. Silip yeniden calistirin: $pkg ve $zip" }
}
Write-Host "paket: $pkg"
Write-Host "zip:   $zip  SHA-256 $((Get-FileHash -LiteralPath $zip).Hash.ToLower())"
