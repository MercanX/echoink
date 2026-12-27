# Tek dosyalik kurulum programini uretir: paketi olusturur, icine gomer, derler.
#   .\packaging\build-setup.ps1 [-Version 0.1.0] [-GoLicense <dosya>] [-EchoinkLicense <deneme metni>]
# Cikti: bin\echoink-setup.exe. Yayimlamaz; dosya imzasizdir.
# packaging\licenses\echoink.txt yoksa durur; -EchoinkLicense yalniz deneme icindir.
param(
    [string]$Version = '0.0.0-dev',
    [string]$GoLicense,
    [string]$EchoinkLicense
)
. "$PSScriptRoot\common.ps1"

$repo = Split-Path -Parent $PSScriptRoot
$payload = Join-Path $repo 'cmd\echoink-setup\payload.zip'
$exe = Join-Path $repo 'bin\echoink-setup.exe'
$work = Join-Path ([IO.Path]::GetTempPath()) "echoink-setup-build-$([guid]::NewGuid().ToString('N'))"

$options = @{ OutDir = $work; Version = $Version }
if ($GoLicense) { $options.GoLicense = Get-FullPath $GoLicense }
if ($EchoinkLicense) { $options.EchoinkLicense = Get-FullPath $EchoinkLicense }
try {
    & "$PSScriptRoot\build-package.ps1" @options
    Copy-Item -LiteralPath (Join-Path $work "echoink-$Version-win-x64.zip") -Destination $payload -Force
    Push-Location $repo
    try {
        & go build -trimpath -tags setup_payload -ldflags '-H windowsgui -s -w' -o $exe ./cmd/echoink-setup
        if ($LASTEXITCODE -ne 0) { throw "kurulum programi derlenemedi" }
    } finally { Pop-Location }
} finally {
    # Yalniz bu betigin olusturdugu ara dosyalar silinir.
    foreach ($path in @($payload, $work)) {
        if (Test-Path -LiteralPath $path) { Remove-Item -LiteralPath $path -Recurse -Force }
    }
}
$file = Get-Item -LiteralPath $exe
$hash = (Get-FileHash -LiteralPath $exe -Algorithm SHA256).Hash
Write-Host "kurulum programi: $exe"
Write-Host "boyut: $($file.Length) bayt ($([math]::Round($file.Length / 1MB, 1)) MB)"
Write-Host "SHA-256: $hash"
if ($EchoinkLicense) { Write-Warning "icinde deneme metni var; bu dosyayi baskasina vermeyin." }
