# Yeni paket klasorunden calistirilir; var olan kurulumu gunceller.
# install.ps1 ile ayni secenekler. Kullanici verisi korunur. Geri alma (rollback)
# icin onceki paketin install.ps1 dosyasini calistirin.
param(
    [string]$InstallDir = (Join-Path $env:LOCALAPPDATA 'Programs\Echoink'),
    [switch]$Whisper,
    [string[]]$Models = @('base'),
    [switch]$Chatterbox,
    [string]$Kit,
    [switch]$NoShortcut,
    [switch]$ReplaceManual
)
. "$PSScriptRoot\common.ps1"
# Gecici eski klasor: yarim kalan guncelleme; install.ps1 geri alir.
$target = (Get-FullPath $InstallDir).TrimEnd('\')
$installed = (Test-Path -LiteralPath (Join-Path $target 'install-manifest.json')) -or
    (@(Find-Previous $target).Count -gt 0)
if (-not $installed) { throw "kurulum bulunamadi: $InstallDir (ilk kurulum icin install.ps1)" }
& "$PSScriptRoot\install.ps1" @PSBoundParameters
