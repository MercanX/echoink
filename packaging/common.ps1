# Ortak islevler. Windows PowerShell 5.1. Iletiler bilerek ASCII'dir (BOM'suz dosya).
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version 2

# [IO.Path]::GetFullPath surecin klasorunu kullanir; goreli yol PowerShell konumuna gore cozulmeli.
function Get-FullPath([string]$Path) {
    return [IO.Path]::GetFullPath($ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Path))
}

# Surucu veya paylasim koku mu?
function Test-DriveRoot([string]$FullPath) {
    $p = $FullPath.TrimEnd('\')
    return $p -eq ([IO.Path]::GetPathRoot("$p\")).TrimEnd('\')
}

# Sonunda \ yoktur. ECHOINK_HOME tam yol olmali: uygulama goreli yolu kendi
# calistigi klasore gore cozer, betiklerle ayni klasoru gostermeyebilir.
function Get-DataDir {
    if (-not $env:ECHOINK_HOME) { return (Join-Path $env:LOCALAPPDATA 'Echoink') }
    if ($env:ECHOINK_HOME -notmatch '^([A-Za-z]:[\\/]|\\\\)') { throw "ECHOINK_HOME tam yol olmali: $env:ECHOINK_HOME" }
    $dir = [IO.Path]::GetFullPath($env:ECHOINK_HOME).TrimEnd('\')
    if (Test-DriveRoot $dir) { throw "ECHOINK_HOME surucu koku olamaz; bir klasor verin: $env:ECHOINK_HOME" }
    return $dir
}

function Write-Paths([string]$DataDir, [string]$ProgramDir) {
    Write-Host "veri klasoru:    $DataDir"
    Write-Host "program klasoru: $ProgramDir"
}

# Goreli yolu kokun icinde bir tam yola cevirir; disari cikan veya
# baglanti (junction/symlink) uzerinden gecen yolu reddeder.
function Resolve-Inside([string]$Root, [string]$Relative) {
    if (-not $Relative -or [IO.Path]::IsPathRooted($Relative) -or ($Relative -split '[\\/]') -contains '..') {
        throw "gecersiz yol: '$Relative'"
    }
    $base = (Get-FullPath $Root).TrimEnd('\')
    $full = [IO.Path]::GetFullPath("$base\$Relative")
    if (-not $full.StartsWith("$base\", [StringComparison]::OrdinalIgnoreCase)) { throw "kok disina cikan yol: '$Relative'" }
    $p = $full
    while ($p.Length -gt $base.Length) {
        if ((Test-Path -LiteralPath $p) -and ((Get-Item -LiteralPath $p -Force).Attributes -band [IO.FileAttributes]::ReparsePoint)) {
            throw "baglanti (junction/symlink) uzerinde islem yapilmaz: $p"
        }
        $p = Split-Path -Parent $p
    }
    return $full
}

# Klasorun tum icerigi; baglanti gorurse icine girmeden durur.
function Get-Tree([string]$Root) {
    $queue = New-Object Collections.Generic.Queue[string]
    $queue.Enqueue($Root)
    while ($queue.Count -gt 0) {
        foreach ($item in Get-ChildItem -LiteralPath $queue.Dequeue() -Force) {
            if ($item.Attributes -band [IO.FileAttributes]::ReparsePoint) { throw "baglanti (junction/symlink) var, islem yapilmadi: $($item.FullName)" }
            $item
            if ($item.PSIsContainer) { $queue.Enqueue($item.FullName) }
        }
    }
}

# install.ps1'in gecici eski program klasorleri: <program>.eski-<8 onaltilik>.
# Elle alinmis "<program>.eski" gibi kopyalar bunlardan sayilmaz.
function Find-Previous([string]$Target) {
    $parent = Split-Path -Parent $Target
    if (-not $parent -or -not (Test-Path -LiteralPath $parent)) { return }
    $pattern = '^' + [regex]::Escape((Split-Path -Leaf $Target)) + '\.eski-[0-9a-f]{8}$'
    Get-ChildItem -LiteralPath $parent -Directory -Force |
        Where-Object { $_.Name -match $pattern -and (Test-Path -LiteralPath "$($_.FullName)\install-manifest.json") } |
        ForEach-Object { $_.FullName }
}

# Kitteki her dosya SHA256SUMS.txt icinde olmali ve ozeti tutmali.
function Assert-Kit([string]$Kit) {
    $base = (Get-FullPath $Kit).TrimEnd('\')
    if (Test-DriveRoot $base) { throw "kit surucu kokunde olamaz; bir klasore koyun: $Kit" }
    $sums = "$base\SHA256SUMS.txt"
    if (-not (Test-Path -LiteralPath $sums)) { throw "kit tamam degil (SHA256SUMS.txt yok); kiti yeniden olusturun: $base" }
    Write-Host "kit dogrulaniyor..."
    $listed = New-Object 'Collections.Generic.HashSet[string]' ([StringComparer]::OrdinalIgnoreCase)
    foreach ($line in Get-Content -LiteralPath $sums -Encoding UTF8) {
        if (-not $line.Trim()) { continue }
        $hash, $rel = $line -split '  ', 2
        if (-not (Test-Hash (Resolve-Inside $base $rel) $hash)) { throw "kit dosyasi eksik veya bozuk: $rel" }
        [void]$listed.Add($rel)
    }
    foreach ($item in Get-Tree $base) {
        if ($item.PSIsContainer) { continue }
        $rel = $item.FullName.Substring($base.Length + 1)
        if ($rel -ne 'SHA256SUMS.txt' -and -not $listed.Contains($rel)) { throw "kitte listede olmayan dosya var, kurulmadi: $rel" }
    }
}

function Test-Hash([string]$Path, [string]$Sha256) {
    return (Test-Path -LiteralPath $Path -PathType Leaf) -and ((Get-FileHash -LiteralPath $Path -Algorithm SHA256).Hash -eq $Sha256)
}

# Dosyayi once .partial olarak alir, SHA-256 tutarsa yerine tasir. Source bir
# https adresi veya yerel dosyadir. Dosyayi bu cagri yazdiysa $true doner.
# -KeepExisting: hedefteki farkli dosya silinmez, .yedek-<zaman> adiyla saklanir.
function Get-PinnedFile([string]$Source, [string]$Destination, [string]$Sha256, [switch]$KeepExisting) {
    if (Test-Hash $Destination $Sha256) { Write-Host "zaten kurulu: $Destination"; return $false }
    New-Item -ItemType Directory -Force (Split-Path -Parent $Destination) | Out-Null
    $partial = "$Destination.partial"
    try {
        if ($Source -like 'https://*') {
            Write-Host "indiriliyor: $Source"
            & curl.exe -fL --proto '=https' --retry 3 --connect-timeout 30 --speed-limit 1024 --speed-time 60 -o $partial $Source
            if ($LASTEXITCODE -ne 0) { throw "indirme tamamlanmadi (curl kodu $LASTEXITCODE). Ayni komutu yeniden calistirin: $Source" }
        } else {
            Copy-Item -LiteralPath $Source -Destination $partial -Force
        }
        if (-not (Test-Hash $partial $Sha256)) { throw "SHA-256 uyusmuyor, dosya kullanilmadi: $Source" }
        if ($KeepExisting -and (Test-Path -LiteralPath $Destination)) {
            $backup = "$Destination.yedek-$(Get-Date -Format 'yyyyMMdd-HHmmssfff')"
            Move-Item -LiteralPath $Destination -Destination $backup
            Write-Host "farkli dosya (elle konmus veya degistirilmis) yedeklendi: $backup"
        }
        Move-Item -LiteralPath $partial -Destination $Destination -Force
    } finally {
        if (Test-Path -LiteralPath $partial) { Remove-Item -LiteralPath $partial -Force }
    }
    return $true
}

# Veri klasorune sabit ozetli dosya koyar; yolunu ve ozetini kurulum kaydina yazar.
# Diskteki farkli dosya yalniz ozeti kayittakiyle ayniysa (kurulumun koydugu,
# degismemis dosya) yedeksiz ezilir; aksi halde yedeklenir. Yedek kayda girmez,
# bu yuzden kaldirma onu silmez.
function Install-Pinned([string]$DataDir, [string]$Relative, [string]$Source, [string]$Sha256) {
    $destination = Resolve-Inside $DataDir $Relative
    $recorded = (Read-Record $DataDir).hashes[$Relative]
    $unchanged = $recorded -and (Test-Hash $destination $recorded)
    if (Get-PinnedFile $Source $destination $Sha256 -KeepExisting:(-not $unchanged)) { Add-Record $DataDir 'files' $Relative $Sha256 }
}

# Calistirici klasorlerinin isaret dosyasinda (echoink-pin.txt) beklenen icerik.
function Get-RuntimePins([string]$PackageRoot) {
    $pins = Get-Content -LiteralPath "$PackageRoot\pins.json" -Raw -Encoding UTF8 | ConvertFrom-Json
    $worker = "$PackageRoot\workers\chatterbox"
    $python = "python_zip=$($pins.python_zip.sha256.ToLower())"
    $lock = (Get-FileHash -LiteralPath "$worker\requirements.lock").Hash.ToLower()
    $overrides = (Get-FileHash -LiteralPath "$worker\overrides.txt").Hash.ToLower()
    return @{ 'python' = $python; 'site-packages' = "$python;lock=$lock;overrides=$overrides" }
}

# Isaret yoksa $null.
function Read-Pin([string]$Dir) {
    $path = Join-Path $Dir 'echoink-pin.txt'
    if (-not (Test-Path -LiteralPath $path)) { return $null }
    return "$(Get-Content -LiteralPath $path -Raw)".Trim()
}

# Kurulumun koydugu dosya ve klasorlerin kaydi. Kaldirma yalniz bunlari siler.
function Read-Record([string]$DataDir) {
    $path = Join-Path $DataDir 'config\installed-components.json'
    $r = @{ files = @(); dirs = @(); hashes = @{} }
    if (Test-Path -LiteralPath $path) {
        $j = Get-Content -LiteralPath $path -Raw -Encoding UTF8 | ConvertFrom-Json
        $r.files = @($j.files); $r.dirs = @($j.dirs)
        if ($j.PSObject.Properties['hashes']) {
            foreach ($p in $j.hashes.PSObject.Properties) { $r.hashes[$p.Name] = $p.Value }
        }
    }
    return $r
}

function Add-Record([string]$DataDir, [string]$Kind, [string]$Relative, [string]$Sha256) {
    $r = Read-Record $DataDir
    if ($r[$Kind] -notcontains $Relative) { $r[$Kind] = @($r[$Kind]) + $Relative }
    if ($Sha256) { $r.hashes[$Relative] = $Sha256 }
    New-Item -ItemType Directory -Force (Join-Path $DataDir 'config') | Out-Null
    $path = Join-Path $DataDir 'config\installed-components.json'
    ConvertTo-Json $r -Depth 3 | Set-Content -LiteralPath "$path.tmp" -Encoding UTF8
    Move-Item -LiteralPath "$path.tmp" -Destination $path -Force
}

# Verilen kokler altindan calisan surec varken dosyalar degistirilmez.
function Assert-NotRunning([string[]]$Roots) {
    foreach ($proc in Get-Process) {
        $exe = $null
        try { $exe = $proc.Path } catch { }
        if (-not $exe) { continue }
        foreach ($root in $Roots) {
            if ($exe.StartsWith($root.TrimEnd('\') + '\', [StringComparison]::OrdinalIgnoreCase)) {
                throw "once Echoink'i kapatin; calisan surec: $exe (PID $($proc.Id))"
            }
        }
    }
}
