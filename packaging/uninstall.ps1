# Programi kaldirir. -RemoveEngines, kurulum betiklerinin koydugu motor,
# calistirici ve modelleri de siler; program daha once kaldirildiysa paket
# klasorundeki kopyadan da calisir. Sesler, ayarlar, ciktilar ve Lab kayitlari
# hicbir secenekle silinmez. -WhatIf yalniz ne silinecegini gosterir.
[CmdletBinding(SupportsShouldProcess = $true)]
param(
    [string]$InstallDir = (Join-Path $env:LOCALAPPDATA 'Programs\Echoink'),
    [switch]$RemoveEngines
)
. "$PSScriptRoot\common.ps1"

$data = Get-DataDir
$target = (Get-FullPath $InstallDir).TrimEnd('\')
Write-Paths $data $target
$record = Join-Path $target 'install-manifest.json'
$installed = Test-Path -LiteralPath $record
if (-not $installed -and -not $RemoveEngines) {
    throw "kurulum kaydi yok, hicbir sey silinmedi: $target (yalniz motor ve modeller icin -RemoveEngines)"
}
$files = @()
if ($installed) { $files = @((Get-Content -LiteralPath $record -Raw -Encoding UTF8 | ConvertFrom-Json).files) }
# Program dosyalari yalniz paket ozetiyle ayniysa silinir.
$programHashes = @{}
if ($installed -and (Test-Path -LiteralPath "$target\package.json")) {
    foreach ($f in (Get-Content -LiteralPath "$target\package.json" -Raw -Encoding UTF8 | ConvertFrom-Json).files) { $programHashes[$f.path] = $f.sha256 }
}
Assert-NotRunning @($target, (Join-Path $data 'runtimes'), (Join-Path $data 'engines'))
foreach ($here in (Get-Location).ProviderPath, [Environment]::CurrentDirectory) {
    if ("$($here.TrimEnd('\'))\".StartsWith("$target\", [StringComparison]::OrdinalIgnoreCase)) {
        Write-Warning "bu pencere program klasorunun icinde ($here); bos klasor silinemeyebilir. Once baska klasore gecin."
        break
    }
}

function Remove-EmptyParents([string]$Path, [string]$Root) {
    $p = Split-Path -Parent $Path
    while ($p.Length -gt $Root.Length -and (Test-Path -LiteralPath $p) -and @(Get-ChildItem -LiteralPath $p -Force).Count -eq 0) {
        Remove-Item -LiteralPath $p -Force
        $p = Split-Path -Parent $p
    }
}

# Kayit dosyasi degistirilmis olsa bile yalniz bu klasorlerin ICINDE silinir.
# Denetim cozulmus tam yola uygulanir ("kok\." gibi yazimlar koku gosterir).
function Resolve-Owned([string]$Relative) {
    $full = (Resolve-Inside $data $Relative).TrimEnd('\')
    foreach ($root in 'engines\whisper', 'models\whisper', 'models\chatterbox', 'runtimes\chatterbox') {
        if ($full.StartsWith((Resolve-Inside $data $root) + '\', [StringComparison]::OrdinalIgnoreCase)) { return $full }
    }
    throw "kayitta beklenmeyen yol, hicbir sey silinmedi: $Relative"
}

# uv onbellegi junction icerebilir: baglantinin kendisi silinir, icine girilmez.
function Remove-Cache([string]$Dir) {
    foreach ($item in Get-ChildItem -LiteralPath $Dir -Force) {
        if ($item.Attributes -band [IO.FileAttributes]::ReparsePoint) {
            if ($item.PSIsContainer) { [IO.Directory]::Delete($item.FullName) } else { [IO.File]::Delete($item.FullName) }
        } elseif ($item.PSIsContainer) {
            Remove-Cache $item.FullName
        } else {
            Remove-Item -LiteralPath $item.FullName -Force
        }
    }
    [IO.Directory]::Delete($Dir)
}

if ($RemoveEngines) {
    $r = Read-Record $data
    Merge-Pending $data $r
    # Butun kayit yollari silmeden once denetlenir.
    $ownedFiles = @($r.files | Where-Object { $_ } | ForEach-Object { @{ rel = $_; path = (Resolve-Owned $_) } })
    $ownedDirs = @($r.dirs | Where-Object { $_ } | ForEach-Object { Resolve-Owned $_ })
    if (@($r.files).Count + @($r.dirs).Count -eq 0) { Write-Host "motor/model kurulum kaydi yok: $data" }
    foreach ($file in $ownedFiles) {
        $path = $file.path
        if (-not (Test-Path -LiteralPath $path -PathType Leaf)) { continue }
        $hash = $r.hashes[$file.rel]
        if (-not $hash) { Write-Warning "kayitta ozeti yok, dosya birakildi: $path"; continue }
        if (-not (Test-Hash $path $hash)) { Write-Warning "kurulumdan sonra degistirilmis, dosya birakildi: $path"; continue }
        if ($PSCmdlet.ShouldProcess($path, 'sil')) {
            Remove-Item -LiteralPath $path -Force
            Remove-EmptyParents $path $data
        }
    }
    foreach ($path in $ownedDirs) {
        if (-not (Test-Path -LiteralPath $path)) { continue }
        if ((Split-Path -Leaf $path) -eq 'uv-cache') {
            if ($PSCmdlet.ShouldProcess($path, 'onbellek klasorunu sil')) { Remove-Cache $path }
        } else {
            $state = Get-RuntimeState $path
            Write-Kept $path $state
            if ($state -and $PSCmdlet.ShouldProcess($path, "kurulumun koydugu $($state.owned.Count) dosyayi sil")) {
                Remove-RuntimeFiles $path $state
            }
        }
        if (-not (Test-Path -LiteralPath $path)) { Remove-EmptyParents $path $data }
    }
    $saved = Join-Path $data 'config\installed-components.json'
    if ((Test-Path -LiteralPath $saved) -and $PSCmdlet.ShouldProcess($saved, 'silinenleri kayittan cikar')) { Update-Record $data $r }
    # Yedekler, yarim kalan kurulum klasorleri ve elle konanlar silinmez; adlari yazilir.
    if (-not $WhatIfPreference) {
        foreach ($root in 'engines\whisper', 'models\whisper', 'models\chatterbox', 'runtimes\chatterbox') {
            $folder = Join-Path $data $root
            if (-not (Test-Path -LiteralPath $folder)) { continue }
            foreach ($item in Get-ChildItem -LiteralPath $folder -Force) { Write-Host "yerinde duruyor: $($item.FullName)" }
        }
    }
}

if ($installed) {
    # Yalniz bu kurulumu gosteren kisayol ve otomatik baslatma degeri kaldirilir.
    $desktop = Join-Path $target 'echoink-desktop.exe'
    $lnk = Join-Path ([Environment]::GetFolderPath('Programs')) 'Echoink.lnk'
    if ((Test-Path -LiteralPath $lnk) -and (New-Object -ComObject WScript.Shell).CreateShortcut($lnk).TargetPath -eq $desktop -and
        $PSCmdlet.ShouldProcess($lnk, 'sil')) { Remove-Item -LiteralPath $lnk -Force }
    $run = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run'
    $props = Get-ItemProperty -Path $run -ErrorAction SilentlyContinue
    $value = $null
    if ($props) { $value = $props.PSObject.Properties['Echoink'] }
    if ($value -and ([string]$value.Value).IndexOf($desktop, [StringComparison]::OrdinalIgnoreCase) -ge 0 -and
        $PSCmdlet.ShouldProcess("$run\Echoink", 'sil')) { Remove-ItemProperty -Path $run -Name 'Echoink' }

    foreach ($rel in @($files) + 'install-manifest.json') {
        $path = Resolve-Inside $target $rel
        if (-not (Test-Path -LiteralPath $path -PathType Leaf)) { continue }
        if ($rel -ne 'package.json' -and $rel -ne 'install-manifest.json' -and
            -not ($programHashes[$rel] -and (Test-Hash $path $programHashes[$rel]))) {
            Write-Warning "degistirilmis veya ozeti bilinmeyen program dosyasi birakildi: $path"
            continue
        }
        if ($PSCmdlet.ShouldProcess($path, 'sil')) {
            Remove-Item -LiteralPath $path -Force
            Remove-EmptyParents $path $target
        }
    }
    if ((Test-Path -LiteralPath $target) -and @(Get-ChildItem -LiteralPath $target -Force).Count -eq 0 -and
        $PSCmdlet.ShouldProcess($target, 'bos klasoru sil')) {
        try { Remove-Item -LiteralPath $target -Force } catch { Write-Warning "bos program klasoru kullanimda, silinemedi: $target" }
    }
}
Write-Host "kaldirma bitti. Kullanici verisi duruyor: $data"
