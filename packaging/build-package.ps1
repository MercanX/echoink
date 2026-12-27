# Depodan kurulum paketi (klasor + ZIP) uretir. Model, ses ve transkript girmez.
#   .\packaging\build-package.ps1 -OutDir <depo disinda klasor> [-Version 0.1.0]
#       [-GoLicense <dosya>] [-EchoinkLicense <deneme metni>]
# Echoink'in kendi metninin tek kaynagi packaging\licenses\echoink.txt dosyasidir;
# metin uretilmez, yoksa paket olusmaz. -EchoinkLicense yalniz deneme icindir.
param(
    [Parameter(Mandatory = $true)][string]$OutDir,
    [string]$Version = '0.0.0-dev',
    [string]$GoLicense,
    [string]$EchoinkLicense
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

if ($EchoinkLicense) {
    $EchoinkLicense = Get-FullPath $EchoinkLicense
    Write-Warning "-EchoinkLicense verildi: bu yalniz deneme paketidir, baskasina vermeyin."
} else { $EchoinkLicense = "$PSScriptRoot\licenses\echoink.txt" }
if (-not (Test-Path -LiteralPath $EchoinkLicense -PathType Leaf) -or
    [string]::IsNullOrWhiteSpace([IO.File]::ReadAllText($EchoinkLicense))) {
    throw "Echoink kullanim metni yok veya bos, paket olusturulmadi: $EchoinkLicense. Onaylanan metni packaging\licenses\echoink.txt dosyasina koyun; yalniz deneme icin -EchoinkLicense <dosya> verin."
}

if (-not $GoLicense) {
    $goroot = & go env GOROOT
    if ($LASTEXITCODE -ne 0) { throw "go env GOROOT basarisiz" }
    $GoLicense = Join-Path "$goroot" 'LICENSE'
} else { $GoLicense = Get-FullPath $GoLicense }
if (-not (Test-Path -LiteralPath $GoLicense -PathType Leaf)) { throw "Go lisans dosyasi yok: $GoLicense (-GoLicense ile verin)" }
# Yanlis veya bos dosyayi yakalamak icin; metnin tamligini kanitlamaz.
if (-not (Select-String -LiteralPath $GoLicense -SimpleMatch 'Redistribution and use' -Quiet)) { throw "beklenen Go lisans metni degil: $GoLicense" }

$done = $false
try {
    New-Item -ItemType Directory -Force "$pkg\workers\chatterbox", "$pkg\licenses" | Out-Null
    Copy-Item -LiteralPath $EchoinkLicense -Destination "$pkg\licenses\echoink.txt"
    Copy-Item -LiteralPath $GoLicense -Destination "$pkg\licenses\go.txt"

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
