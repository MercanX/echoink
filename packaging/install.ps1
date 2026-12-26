# Echoink'i gecerli kullaniciya kurar veya gunceller (yonetici hakki gerekmez).
#   .\install.ps1 [-InstallDir <klasor>] [-Whisper] [-Models base,small] [-Chatterbox] [-Kit <kit>]
# Kullanici verisine (config, voices, output, lab) dokunmaz.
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

$data = Get-DataDir
$target = (Get-FullPath $InstallDir).TrimEnd('\')
Write-Paths $data $target
if (Test-DriveRoot $target) { throw "surucu kokune kurulmaz: $target" }
if ("$target\".StartsWith("$data\", [StringComparison]::OrdinalIgnoreCase) -or
    "$data\".StartsWith("$target\", [StringComparison]::OrdinalIgnoreCase)) {
    throw "program klasoru veri klasoruyle ic ice olamaz: $target"
}
# Yeni surum yan klasorde hazirlanir, eski surum yer degistirirken saklanir.
# Adlar her calistirmada benzersizdir: betik yalniz kendi olusturdugunu siler.
$run = [guid]::NewGuid().ToString('N').Substring(0, 8)
$staging = "$target.yeni-$run"
$previous = "$target.eski-$run"
$leftovers = @(Find-Previous $target)
foreach ($dir in @($target) + $leftovers) {
    if ("$PSScriptRoot\".StartsWith("$dir\", [StringComparison]::OrdinalIgnoreCase)) {
        throw "install.ps1 kurulu klasorden degil, acilmis paket klasorunden calistirilir: $PSScriptRoot"
    }
}
if ($leftovers.Count -gt 0) {
    if (Test-Path -LiteralPath $target) {
        Write-Warning "onceki guncellemeden kalan klasor silinmedi: $($leftovers -join ', ')"
    } elseif ($leftovers.Count -eq 1) {
        [IO.Directory]::Move($leftovers[0], $target)
        Write-Host "yarim kalan guncelleme geri alindi: $target"
    } else {
        throw "birden fazla yarim guncelleme klasoru var; dogru olani '$target' adiyla geri adlandirin: $($leftovers -join ', ')"
    }
}
$record = Join-Path $target 'install-manifest.json'
if (Test-Path -LiteralPath $target) {
    if ((Get-Item -LiteralPath $target -Force).Attributes -band [IO.FileAttributes]::ReparsePoint) { throw "program klasoru baglanti olamaz: $target" }
    if (-not (Test-Path -LiteralPath $record) -and @(Get-ChildItem -LiteralPath $target -Force).Count -gt 0) {
        throw "klasor bos degil ve Echoink kurulumu degil: $target"
    }
}
if ($Kit) {
    $Kit = (Get-FullPath $Kit).TrimEnd('\')
    Assert-Kit $Kit
}

# Once tum paket dogrulanir, sonra kopyalanir.
$package = Get-Content -LiteralPath "$PSScriptRoot\package.json" -Raw -Encoding UTF8 | ConvertFrom-Json
foreach ($f in $package.files) {
    if (-not (Test-Hash (Resolve-Inside $PSScriptRoot $f.path) $f.sha256)) { throw "paket dosyasi eksik veya bozuk: $($f.path)" }
}

$running = @($target, (Join-Path $data 'runtimes'), (Join-Path $data 'engines'))
Assert-NotRunning $running
$old = @()
if (Test-Path -LiteralPath $record) { $old = @((Get-Content -LiteralPath $record -Raw -Encoding UTF8 | ConvertFrom-Json).files) }
$new = @($package.files | ForEach-Object { $_.path }) + 'package.json'
# Kurulu surumun ozetleri: elle degistirilmis program dosyasi korunur.
$oldHashes = @{}
if (Test-Path -LiteralPath "$target\package.json") {
    foreach ($f in (Get-Content -LiteralPath "$target\package.json" -Raw -Encoding UTF8 | ConvertFrom-Json).files) { $oldHashes[$f.path] = $f.sha256 }
}

try {
    New-Item -ItemType Directory -Force $staging | Out-Null
    $manifest = "$staging\install-manifest.json"
    @{ version = $package.version; files = $new } | ConvertTo-Json | Set-Content -LiteralPath "$manifest.tmp" -Encoding UTF8
    Move-Item -LiteralPath "$manifest.tmp" -Destination $manifest -Force
    foreach ($rel in $new) {
        $dest = Resolve-Inside $staging $rel
        New-Item -ItemType Directory -Force (Split-Path -Parent $dest) | Out-Null
        Copy-Item -LiteralPath (Join-Path $PSScriptRoot $rel) -Destination $dest -Force
    }
    foreach ($f in $package.files) {
        if (-not (Test-Hash (Resolve-Inside $staging $f.path) $f.sha256)) { throw "kopya dogrulanamadi, kurulum degismedi: $($f.path)" }
    }
    # Kurulumun koymadigi veya sonradan degistirilmis dosyalar yeni klasore
    # kopyalanir; ad cakisirsa yedek adiyla.
    if (Test-Path -LiteralPath $target) {
        foreach ($item in Get-Tree $target) {
            if ($item.PSIsContainer) { continue }
            $rel = $item.FullName.Substring($target.Length + 1)
            if ($rel -eq 'install-manifest.json') { continue }
            if ($old -contains $rel -and ($rel -eq 'package.json' -or
                ($oldHashes[$rel] -and (Test-Hash $item.FullName $oldHashes[$rel])))) { continue }
            if ($new -contains $rel) { $rel = "$rel.kullanici-yedek-$(Get-Date -Format 'yyyyMMdd-HHmmss')" }
            $dest = Resolve-Inside $staging $rel
            New-Item -ItemType Directory -Force (Split-Path -Parent $dest) | Out-Null
            Copy-Item -LiteralPath $item.FullName -Destination $dest
            Write-Host "kurulumun koymadigi veya degistirilmis dosya korundu: $rel"
        }
    }

    Assert-NotRunning $running
    $hadOld = Test-Path -LiteralPath $target
    if ($hadOld) {
        try { [IO.Directory]::Move($target, $previous) }
        catch { throw "program klasoru kullanimda (acik pencere veya klasor olabilir), kurulum degismedi: $target. $_" }
    }
    try {
        [IO.Directory]::Move($staging, $target)
    } catch {
        if ($hadOld) { [IO.Directory]::Move($previous, $target) }
        throw
    }
} finally {
    # Basarisiz veya kesilen calistirmada bu calistirmanin hazirlik klasoru kalmaz.
    if (Test-Path -LiteralPath $staging) {
        try { Remove-Item -LiteralPath $staging -Recurse -Force } catch { Write-Warning "gecici klasor silinemedi: $staging" }
    }
}
if ($hadOld) {
    try { Remove-Item -LiteralPath $previous -Recurse -Force } catch { Write-Warning "eski surum klasoru silinemedi: $previous" }
}

if (-not $NoShortcut) {
    $link = (New-Object -ComObject WScript.Shell).CreateShortcut((Join-Path ([Environment]::GetFolderPath('Programs')) 'Echoink.lnk'))
    $link.TargetPath = Join-Path $target 'echoink-desktop.exe'
    $link.WorkingDirectory = $target
    $link.Save()
}

$kitOptions = @{}
if ($Kit) { $kitOptions = @{ Kit = $Kit; KitVerified = $true } }
if ($Whisper) { & "$target\install-whisper.ps1" -Models $Models @kitOptions }
if ($Chatterbox) { & "$target\install-chatterbox.ps1" -ReplaceManual:$ReplaceManual @kitOptions }
Write-Host "Echoink $($package.version) kuruldu: $target"
