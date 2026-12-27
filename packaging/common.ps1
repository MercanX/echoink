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

# Get-FileHash kullanilmaz: PowerShell 5.1'de -WhatIf altinda bos doner.
function Test-Hash([string]$Path, [string]$Sha256) {
    if (-not (Test-Path -LiteralPath $Path -PathType Leaf)) { return $false }
    $stream = [IO.File]::OpenRead((Get-FullPath $Path))
    $sha = [Security.Cryptography.SHA256]::Create()
    try { return [BitConverter]::ToString($sha.ComputeHash($stream)).Replace('-', '') -eq $Sha256 }
    finally { $sha.Dispose(); $stream.Dispose() }
}

# Dosyayi once .partial olarak alir, SHA-256 tutarsa yerine tasir. Source bir
# https adresi veya yerel dosyadir. Dosyayi bu cagri yazdiysa $true doner.
# -KeepExisting: hedefteki farkli dosya silinmez, .yedek-<zaman> adiyla saklanir.
function Get-PinnedFile([string]$Source, [string]$Destination, [string]$Sha256, [switch]$KeepExisting, [scriptblock]$BeforePlace) {
    if (Test-Hash $Destination $Sha256) { Write-Host "zaten kurulu: $Destination"; return $false }
    New-Item -ItemType Directory -Force (Split-Path -Parent $Destination) | Out-Null
    # Ad her cagrida benzersizdir: var olan bir dosyanin ustune yazilmaz, o silinmez.
    $partial = "$Destination.$([guid]::NewGuid().ToString('N').Substring(0, 8)).partial"
    try {
        if ($Source -like 'https://*') {
            Write-Host "indiriliyor: $Source"
            & curl.exe -fL --proto '=https' --retry 3 --connect-timeout 30 --speed-limit 1024 --speed-time 60 -o $partial $Source
            if ($LASTEXITCODE -ne 0) { throw "indirme tamamlanmadi (curl kodu $LASTEXITCODE). Ayni komutu yeniden calistirin: $Source" }
        } else {
            Copy-Item -LiteralPath $Source -Destination $partial -Force
        }
        if (-not (Test-Hash $partial $Sha256)) { throw "SHA-256 uyusmuyor, dosya kullanilmadi: $Source" }
        if ($BeforePlace) { & $BeforePlace }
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

# uv'yi resmi surum ZIP'inden WorkDir altina alir ve uv.exe yolunu doner. Pin,
# pins.json icindeki uv_exe'dir. ZIP ozeti acmadan, uv.exe ozeti calistirmadan
# once denetlenir. WorkDir'i cagiran siler.
function Get-Uv($Pin, [string]$WorkDir) {
    $zip = "$WorkDir\uv.zip"
    Get-PinnedFile $Pin.source $zip $Pin.source_sha256 | Out-Null
    Expand-Archive -LiteralPath $zip -DestinationPath "$WorkDir\x"
    $exe = "$WorkDir\x\uv.exe"
    if (-not (Test-Hash $exe $Pin.sha256)) { throw "SHA-256 uyusmuyor, uv.exe calistirilmadi: $($Pin.source)" }
    return $exe
}

# Veri klasorune sabit ozetli dosya koyar; yolunu ve ozetini kurulum kaydina yazar.
# Diskteki farkli dosya yalniz ozeti kayittakiyle ayniysa (kurulumun koydugu,
# degismemis dosya) yedeksiz ezilir; aksi halde yedeklenir. Yedek kayda girmez,
# bu yuzden kaldirma onu silmez.
# Dosya yerine konmadan hemen once kayda "pending" yazilir. Arada kesilen
# kurulumun dosyasi boylece sonradan sahiplenilir; pending izi olmayan, zaten
# dogru ozetli dosya (kullanicinin koydugu) kayda girmez ve silinmez.
function Install-Pinned([string]$DataDir, [string]$Relative, [string]$Source, [string]$Sha256) {
    $destination = Resolve-Inside $DataDir $Relative
    $record = Read-Record $DataDir
    $pending = $record.pending[$Relative]
    $interrupted = $pending -and (Test-Hash $destination $pending)
    if ($pending -and -not $interrupted) {
        $record.pending.Remove($Relative)
        Save-Record $DataDir $record
    }
    $recorded = $record.hashes[$Relative]
    $unchanged = $interrupted -or ($recorded -and (Test-Hash $destination $recorded))
    $placed = Get-PinnedFile $Source $destination $Sha256 -KeepExisting:(-not $unchanged) -BeforePlace { Set-Pending $DataDir $Relative $Sha256 }
    if ($placed -or ($interrupted -and $pending -eq $Sha256)) { Add-Record $DataDir 'files' $Relative $Sha256 }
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

# Calistirici klasorunun sahiplik listesi (echoink-files.txt): kurulumun koydugu
# her dosyanin boyutu, degisme zamani ve goreli yolu. Binlerce dosyayi ozetlemek
# yerine bu kullanilir; boyutu ve zamani ayni kalan degisiklik fark edilmez.
function Write-FileList([string]$Dir) {
    $base = $Dir.TrimEnd('\')
    $lines = @(Get-Tree $base | Where-Object { -not $_.PSIsContainer -and $_.Name -ne 'echoink-files.txt' } |
        ForEach-Object { "$($_.Length)|$($_.LastWriteTimeUtc.Ticks)|$($_.FullName.Substring($base.Length + 1))" })
    Set-Content -LiteralPath "$base\echoink-files.txt" -Value $lines -Encoding UTF8
}

# Klasordeki dosyalari kurulumun olanlar (owned) ve birakilacaklar (kept) diye
# ayirir. Liste yoksa (elle kurulmus klasor) $null doner: hicbir dosya silinmez.
function Get-RuntimeState([string]$Dir) {
    $base = $Dir.TrimEnd('\')
    $list = "$base\echoink-files.txt"
    if (-not (Test-Path -LiteralPath $list -PathType Leaf)) { return $null }
    $recorded = @{}
    foreach ($line in Get-Content -LiteralPath $list -Encoding UTF8) {
        $size, $ticks, $rel = $line -split '\|', 3
        if ($rel) { $recorded[$rel] = "$size|$ticks" }
    }
    $owned = New-Object Collections.Generic.List[string]
    $kept = New-Object Collections.Generic.List[string]
    foreach ($file in Get-Tree $base) {
        if ($file.PSIsContainer -or $file.FullName -eq $list) { continue }
        $rel = $file.FullName.Substring($base.Length + 1)
        $mine = $recorded[$rel] -eq "$($file.Length)|$($file.LastWriteTimeUtc.Ticks)"
        # Python ve numba onbellegi: kaynagi listede olan turetilmis dosya.
        if (-not $mine -and $file.Directory.Name -eq '__pycache__' -and @('.pyc', '.nbi', '.nbc') -contains $file.Extension) {
            $source = "$($file.Directory.Parent.FullName)\$($file.Name.Split('.')[0]).py"
            $mine = $source.Length -gt $base.Length -and $recorded.ContainsKey($source.Substring($base.Length + 1))
        }
        if ($mine) { $owned.Add($file.FullName) } else { $kept.Add($file.FullName) }
    }
    return @{ owned = $owned; kept = $kept }
}

function Write-Kept([string]$Dir, $State) {
    if ($null -eq $State) { Write-Warning "sahiplik listesi yok (elle kurulmus olabilir), klasor birakildi: $Dir"; return }
    foreach ($path in $State.kept) { Write-Warning "kurulumun koymadigi veya degistirilmis dosya birakildi: $path" }
}

# Yalniz State.owned dosyalarini, sonra bos kalan klasorleri siler. Isaret
# dosyasi once silinir: yarim temizlenen klasor geri alinacak aday sayilmaz.
# Liste, birakilan dosya yoksa en son silinir.
function Remove-RuntimeFiles([string]$Dir, $State) {
    if ($null -eq $State) { return }
    $pin = "$($Dir.TrimEnd('\'))\echoink-pin.txt"
    if ($State.owned -contains $pin) { Remove-Item -LiteralPath $pin -Force }
    foreach ($path in $State.owned) {
        if (Test-Path -LiteralPath $path) { Remove-Item -LiteralPath $path -Force }
    }
    if ($State.kept.Count -eq 0) { Remove-Item -LiteralPath "$($Dir.TrimEnd('\'))\echoink-files.txt" -Force }
    $folders = @(Get-Tree $Dir | Where-Object { $_.PSIsContainer } | ForEach-Object { $_.FullName } |
        Sort-Object Length -Descending) + $Dir
    foreach ($folder in $folders) {
        if (@(Get-ChildItem -LiteralPath $folder -Force).Count -eq 0) { Remove-Item -LiteralPath $folder -Force }
    }
}

# Kurulumun koydugu dosya ve klasorlerin kaydi. Kaldirma yalniz bunlari siler.
function Read-Record([string]$DataDir) {
    $path = Join-Path $DataDir 'config\installed-components.json'
    $r = @{ files = @(); dirs = @(); hashes = @{}; pending = @{} }
    if (Test-Path -LiteralPath $path) {
        $j = $null
        try { $j = Get-Content -LiteralPath $path -Raw -Encoding UTF8 | ConvertFrom-Json } catch { }
        if ($null -eq $j -or -not $j.PSObject.Properties['files'] -or -not $j.PSObject.Properties['dirs']) {
            throw ("kurulum kaydi bozuk, hicbir dosya silinmedi: $path`n" +
                "Onarim: bu dosyayi '$path.bozuk' adiyla yeniden adlandirip install-whisper.ps1 / install-chatterbox.ps1 betigini yeniden calistirin. " +
                "Diskte zaten duran motor ve model dosyalari kayda donmez (kaldirma onlari silmez); donmesini isterseniz once onlari silin, betik yeniden indirir. " +
                "Yalniz programi kaldirmak icin uninstall.ps1'i -RemoveEngines olmadan calistirin.")
        }
        $r.files = @($j.files | Where-Object { $_ }); $r.dirs = @($j.dirs | Where-Object { $_ })
        foreach ($map in 'hashes', 'pending') {
            if ($j.PSObject.Properties[$map] -and $j.$map) {
                foreach ($p in $j.$map.PSObject.Properties) { $r[$map][$p.Name] = $p.Value }
            }
        }
    }
    return $r
}

function Save-Record([string]$DataDir, $Record) {
    New-Item -ItemType Directory -Force (Join-Path $DataDir 'config') | Out-Null
    $path = Join-Path $DataDir 'config\installed-components.json'
    ConvertTo-Json $Record -Depth 3 | Set-Content -LiteralPath "$path.tmp" -Encoding UTF8
    Move-Item -LiteralPath "$path.tmp" -Destination $path -Force
}

function Add-Record([string]$DataDir, [string]$Kind, [string]$Relative, [string]$Sha256) {
    $r = Read-Record $DataDir
    if ($r[$Kind] -notcontains $Relative) { $r[$Kind] = @($r[$Kind]) + $Relative }
    if ($Sha256) { $r.hashes[$Relative] = $Sha256 }
    if ($Kind -eq 'files') { $r.pending.Remove($Relative) }
    Save-Record $DataDir $r
}

function Set-Pending([string]$DataDir, [string]$Relative, [string]$Sha256) {
    $r = Read-Record $DataDir
    $r.pending[$Relative] = $Sha256
    Save-Record $DataDir $r
}

# Kesilen kurulumdan kalan "pending" dosya, ozeti tutuyorsa kurulumundur.
function Merge-Pending([string]$DataDir, $Record) {
    foreach ($rel in @($Record.pending.Keys)) {
        if (-not (Test-Hash (Resolve-Inside $DataDir $rel) $Record.pending[$rel])) { continue }
        if ($Record.files -notcontains $rel) { $Record.files = @($Record.files) + $rel }
        $Record.hashes[$rel] = $Record.pending[$rel]
    }
}

# Kaldirmadan sonra kayit: diskte kalan dosya ve klasorlerin girdileri tutulur,
# hicbiri kalmadiysa kayit silinir. Silinen girdi tutulmaz: ayni yere sonradan
# kullanicinin koydugu dosya kurulumunki sayilmasin.
function Update-Record([string]$DataDir, $Record) {
    $files = @($Record.files | Where-Object { Test-Path -LiteralPath (Join-Path $DataDir $_) -PathType Leaf })
    $dirs = @($Record.dirs | Where-Object { Test-Path -LiteralPath (Join-Path $DataDir $_) })
    if ($files.Count + $dirs.Count -eq 0) {
        Remove-Item -LiteralPath (Join-Path $DataDir 'config\installed-components.json') -Force
        return
    }
    $hashes = @{}
    foreach ($rel in $files) { if ($Record.hashes[$rel]) { $hashes[$rel] = $Record.hashes[$rel] } }
    Save-Record $DataDir @{ files = $files; dirs = $dirs; hashes = $hashes; pending = @{} }
    Write-Host "birakilan dosyalar icin kurulum kaydi tutuldu: $(Join-Path $DataDir 'config\installed-components.json')"
}

# Baglantilar (junction/symlink) ve kisa adlar cozulmus gercek yol. Olmayan son
# parcalar, var olan en yakin ust klasorun gercek yoluna eklenir.
function Get-RealPath([string]$Path) {
    if (-not ('EchoinkNative' -as [type])) {
        Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
using System.Text;
using Microsoft.Win32.SafeHandles;
public static class EchoinkNative {
    [DllImport("kernel32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
    public static extern SafeFileHandle CreateFileW(string name, uint access, uint share, IntPtr security, uint disposition, uint flags, IntPtr template);
    [DllImport("kernel32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
    public static extern uint GetFinalPathNameByHandleW(SafeFileHandle handle, StringBuilder path, uint length, uint flags);
}
'@
    }
    $current = (Get-FullPath $Path).TrimEnd('\')
    $rest = ''
    while (-not ([IO.Directory]::Exists("$current\") -or [IO.File]::Exists($current))) {
        $parent = [IO.Path]::GetDirectoryName($current)
        if (-not $parent) { return "$current$rest" }
        $rest = '\' + [IO.Path]::GetFileName($current) + $rest
        $current = $parent.TrimEnd('\')
    }
    $open = $current
    if ($open.EndsWith(':')) { $open = "$open\" }
    # access 0, paylasim hepsi, OPEN_EXISTING, klasor acabilmek icin BACKUP_SEMANTICS
    $handle = [EchoinkNative]::CreateFileW($open, 0, 7, [IntPtr]::Zero, 3, 0x02000000, [IntPtr]::Zero)
    try {
        if ($handle.IsInvalid) { throw "yolun gercek hedefi okunamadi: $current" }
        $buffer = New-Object Text.StringBuilder 32768
        $length = [EchoinkNative]::GetFinalPathNameByHandleW($handle, $buffer, $buffer.Capacity, 0)
        if ($length -eq 0 -or $length -ge $buffer.Capacity) { throw "yolun gercek hedefi okunamadi: $current" }
    } finally { $handle.Dispose() }
    $real = $buffer.ToString() -replace '^\\\\\?\\UNC\\', '\\' -replace '^\\\\\?\\', ''
    return $real.TrimEnd('\') + $rest
}

# Yol klasorun kendisi mi veya icinde mi (gercek hedeflere gore)?
function Test-Inside([string]$Path, [string]$Root) {
    $a = (Get-RealPath $Path).TrimEnd('\') + '\'
    $b = (Get-RealPath $Root).TrimEnd('\') + '\'
    return $a.StartsWith($b, [StringComparison]::OrdinalIgnoreCase)
}

# Iki klasor ayni mi veya biri digerinin icinde mi (gercek hedeflere gore)?
function Test-Nested([string]$First, [string]$Second) {
    $a = (Get-RealPath $First).TrimEnd('\') + '\'
    $b = (Get-RealPath $Second).TrimEnd('\') + '\'
    return $a.StartsWith($b, [StringComparison]::OrdinalIgnoreCase) -or $b.StartsWith($a, [StringComparison]::OrdinalIgnoreCase)
}

# Guncellemede eski program klasorundeki kurulumun koymadigi veya degistirilmis
# dosyalari ve bos klasorleri yeni klasore kopyalar. Gorulen her dosyanin boyut
# ve zamanini dondurur; Remove-Previous sonradan degiseni bununla ayirir.
function Copy-UserItems([string]$Target, [string]$Staging, [string[]]$Old, [string[]]$New, [hashtable]$OldHashes) {
    $seen = @{}
    foreach ($item in Get-Tree $Target) {
        $rel = $item.FullName.Substring($Target.Length + 1)
        if ($item.PSIsContainer) {
            $dest = Resolve-Inside $Staging $rel
            if (@(Get-ChildItem -LiteralPath $item.FullName -Force).Count -eq 0 -and -not (Test-Path -LiteralPath $dest)) {
                New-Item -ItemType Directory -Force $dest | Out-Null
            }
            continue
        }
        $seen[$rel] = "$($item.Length)|$($item.LastWriteTimeUtc.Ticks)"
        if ($rel -eq 'install-manifest.json') { continue }
        if ($Old -contains $rel -and ($rel -eq 'package.json' -or
            ($OldHashes[$rel] -and (Test-Hash $item.FullName $OldHashes[$rel])))) { continue }
        if ($New -contains $rel) { $rel = "$rel.kullanici-yedek-$(Get-Date -Format 'yyyyMMdd-HHmmss')" }
        $dest = Resolve-Inside $Staging $rel
        New-Item -ItemType Directory -Force (Split-Path -Parent $dest) | Out-Null
        Copy-Item -LiteralPath $item.FullName -Destination $dest
        Write-Host "kurulumun koymadigi veya degistirilmis dosya korundu: $rel"
    }
    return $seen
}

# Eski program klasorunu toptan silmez: yalniz gorulen ve degismemis dosyalar
# silinir, kopyalamadan sonra eklenen veya degisen dosya yeni klasore tasinir.
# Bu sirada beliren bir dosya kalirsa klasor de kalir.
function Remove-Previous([string]$Previous, [string]$Target, [hashtable]$Seen) {
    $manifest = "$Previous\install-manifest.json"
    foreach ($item in @(Get-Tree $Previous)) {
        $rel = $item.FullName.Substring($Previous.Length + 1)
        if ($item.PSIsContainer) {
            $dest = Resolve-Inside $Target $rel
            if (@(Get-ChildItem -LiteralPath $item.FullName -Force).Count -eq 0 -and -not (Test-Path -LiteralPath $dest)) {
                New-Item -ItemType Directory -Force $dest | Out-Null
            }
            continue
        }
        if ($item.FullName -eq $manifest) { continue }
        $item.Refresh()
        if (-not $item.Exists) { continue }
        if ($Seen[$rel] -eq "$($item.Length)|$($item.LastWriteTimeUtc.Ticks)") {
            Remove-Item -LiteralPath $item.FullName -Force
            continue
        }
        $dest = Resolve-Inside $Target $rel
        if (Test-Path -LiteralPath $dest) { $dest = "$dest.kullanici-yedek-$(Get-Date -Format 'yyyyMMdd-HHmmssfff')" }
        New-Item -ItemType Directory -Force (Split-Path -Parent $dest) | Out-Null
        Move-Item -LiteralPath $item.FullName -Destination $dest
        Write-Host "guncelleme sirasinda eklenen veya degisen dosya korundu: $dest"
    }
    # Manifest en son silinir: klasor kalirsa sonraki calistirma onu bildirebilsin.
    $left = @(Get-Tree $Previous | Where-Object { -not $_.PSIsContainer -and $_.FullName -ne $manifest })
    if ($left.Count -gt 0) { throw "klasorde yeni dosya var: $($left[0].FullName)" }
    if (Test-Path -LiteralPath $manifest) { Remove-Item -LiteralPath $manifest -Force }
    $folders = @(Get-Tree $Previous | ForEach-Object { $_.FullName } | Sort-Object Length -Descending) + $Previous
    foreach ($folder in $folders) { [IO.Directory]::Delete($folder) }
}

# Verilen kokler altindan calisan surec varken dosyalar degistirilmez.
function Assert-NotRunning([string[]]$Roots) {
    foreach ($proc in Get-Process) {
        $exe = $null
        try { $exe = $proc.Path } catch { }
        if (-not $exe) {
            # Yolu okunamayan (baska kullanici veya yonetici) surec "kapali" sayilmaz.
            if ($proc.ProcessName -like 'echoink*') {
                throw "once Echoink'i kapatin; yolu okunamayan surec: $($proc.ProcessName) (PID $($proc.Id))"
            }
            continue
        }
        foreach ($root in $Roots) {
            if ($exe.StartsWith($root.TrimEnd('\') + '\', [StringComparison]::OrdinalIgnoreCase)) {
                throw "once Echoink'i kapatin; calisan surec: $exe (PID $($proc.Id))"
            }
        }
    }
}
