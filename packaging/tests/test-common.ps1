# common.ps1 islev denemeleri. Gercek kurulum yapmaz: her sey %TEMP% altinda
# bu calistirmanin olusturdugu klasorde yapilir ve sonunda silinir.
#   powershell -ExecutionPolicy Bypass -File packaging\tests\test-common.ps1
. "$PSScriptRoot\..\common.ps1"
$work = Join-Path ([IO.Path]::GetTempPath()) ('echoink-test-' + [guid]::NewGuid().ToString('N').Substring(0, 8))
$link = "$work\baglanti"
New-Item -ItemType Directory $work | Out-Null
$script:fail = 0
function Check([string]$Name, $Condition) {
    if ($Condition) { Write-Host "GECTI  $Name" } else { Write-Host "KALDI  $Name"; $script:fail++ }
}
function Get-Failure([scriptblock]$Body) { try { & $Body | Out-Null; return $null } catch { return "$_" } }
function Get-Sha([string]$Path) { return (Get-FileHash -LiteralPath $Path).Hash.ToLower() }

try {
    Write-Host '--- sozdizimi'
    foreach ($f in Get-ChildItem "$PSScriptRoot\..\*.ps1") {
        $t = $null; $e = $null
        [void][System.Management.Automation.Language.Parser]::ParseFile($f.FullName, [ref]$t, [ref]$e)
        Check "$($f.Name): $($e.Count) hata" ($e.Count -eq 0)
    }

    Write-Host '--- Install-Pinned'
    $source = "$work\kaynak.bin"; Set-Content $source 'model-v1'; $sha = Get-Sha $source
    $data = "$work\veri"; $rel = 'models\whisper\m.bin'
    Install-Pinned $data $rel $source $sha | Out-Null
    $r = Read-Record $data
    Check 'yeni dosya kayda girer, pending kalmaz' ($r.files -contains $rel -and $r.hashes[$rel] -eq $sha -and $r.pending.Count -eq 0)

    $data = "$work\veri-kullanici"
    New-Item -ItemType Directory -Force "$data\models\whisper" | Out-Null
    Copy-Item $source "$data\$rel"
    Install-Pinned $data $rel $source $sha | Out-Null
    Check 'kullanicinin koydugu dosya kayda girmez' (@((Read-Record $data).files).Count -eq 0)

    $data = "$work\veri-kesik"
    $realAdd = ${function:Add-Record}
    ${function:Add-Record} = { throw 'kesildi' }
    $null = Get-Failure { Install-Pinned $data $rel $source $sha }
    ${function:Add-Record} = $realAdd
    $r = Read-Record $data
    Check 'kesintide pending kalir, files bos' ($r.pending[$rel] -eq $sha -and @($r.files).Count -eq 0 -and (Test-Path "$data\$rel"))
    Merge-Pending $data $r
    Check 'kaldirma pending dosyayi tanir' ($r.files -contains $rel -and $r.hashes[$rel] -eq $sha)
    Install-Pinned $data $rel $source $sha | Out-Null
    $r = Read-Record $data
    Check 'sonraki kurulum kayda ekler' ($r.files -contains $rel -and $r.pending.Count -eq 0)

    $v2 = "$work\kaynak2.bin"; Set-Content $v2 'model-v2'; $sha2 = Get-Sha $v2
    ${function:Add-Record} = { throw 'kesildi' }
    $null = Get-Failure { Install-Pinned $data $rel $v2 $sha2 }
    ${function:Add-Record} = $realAdd
    Install-Pinned $data $rel $v2 $sha2 | Out-Null
    $r = Read-Record $data
    Check 'kesilen yukseltme yeni ozetle kayda girer, yedek olusmaz' ($r.hashes[$rel] -eq $sha2 -and @(Get-ChildItem "$data\models\whisper").Count -eq 1)

    $data = "$work\veri-bayat"
    Set-Pending $data $rel $sha
    $null = Get-Failure { Install-Pinned $data $rel "$work\yok.bin" $sha }
    Check 'dosyasi olmayan bayat pending temizlenir' ((Read-Record $data).pending.Count -eq 0)

    Write-Host '--- Update-Record'
    $data = "$work\veri-kaldirma"
    Install-Pinned $data 'models\whisper\a.bin' $source $sha | Out-Null
    Install-Pinned $data 'models\whisper\b.bin' $source $sha | Out-Null
    Add-Content "$data\models\whisper\b.bin" 'x'
    Remove-Item "$data\models\whisper\a.bin"
    Update-Record $data (Read-Record $data)
    $r = Read-Record $data
    Check 'kalan dosya kayitta, silinen degil' (@($r.files).Count -eq 1 -and $r.files[0] -eq 'models\whisper\b.bin' -and $r.hashes.Count -eq 1)
    Remove-Item "$data\models\whisper\b.bin"
    Update-Record $data $r
    Check 'hicbiri kalmayinca kayit silinir' (-not (Test-Path "$data\config\installed-components.json"))

    Write-Host '--- bozuk kayit'
    $data = "$work\veri-bozuk"; New-Item -ItemType Directory -Force "$data\config" | Out-Null
    $path = "$data\config\installed-components.json"
    $cases = @{ 'bos' = ''; 'yarim' = '{"files":["a"'; 'baska JSON' = '{"a":1}'; 'metin' = '"x"'; 'sifir bayt' = ([string][char]0) * 8 }
    foreach ($name in $cases.Keys) {
        [IO.File]::WriteAllText($path, $cases[$name])
        $message = Get-Failure { Read-Record $data }
        Check "$name -> anlasilir hata, dosya duruyor" ($message -like 'kurulum kaydi bozuk*Onarim*' -and (Test-Path $path))
    }
    [IO.File]::WriteAllText($path, '{"files":["x"],"dirs":[]}')
    Check 'hashes/pending olmayan eski kayit okunur' (@((Read-Record $data).files).Count -eq 1)
    [IO.File]::WriteAllText($path, '{"files":[],"dirs":[],"hashes":{},"pending":{}}')
    Check 'bos kayit okunur' (@((Read-Record $data).files).Count -eq 0)

    Write-Host '--- ic ice klasor'
    $dataDir = "$work\uzun veri klasoru"; New-Item -ItemType Directory -Force "$dataDir\alt" | Out-Null
    New-Item -ItemType Junction -Path $link -Target $dataDir | Out-Null
    Check 'junction altindaki yol yakalanir' (Test-Nested "$link\program" $dataDir)
    Check 'junction kendisi yakalanir' (Test-Nested $link $dataDir)
    $short = (New-Object -ComObject Scripting.FileSystemObject).GetFolder($dataDir).ShortPath
    if ($short -match '~') { Check "kisa ad yakalanir ($(Split-Path -Leaf $short))" (Test-Nested "$short\program" $dataDir) }
    else { Write-Host 'NOT RUN kisa ad: bu birimde kisa ad yok' }
    Check 'ayri klasorler gecer' (-not (Test-Nested "$work\program" $dataDir))
    Check 'ortak on ekli kardes klasor gecer' (-not (Test-Nested "$dataDir-2" $dataDir))
    Check 'olmayan yollar' (Test-Nested "$work\yok\a\b" "$work\YOK\a")
    Check 'junction ile verilen klasorun icinden calisma yakalanir' (Test-Inside "$dataDir\alt" $link)
    Check 'junction uzerinden calisma da yakalanir' (Test-Inside "$link\alt" $dataDir)
    Check 'ust klasor icerde sayilmaz' (-not (Test-Inside $work $dataDir))
    Check 'surucu koku altindaki olmayan yol' ((Get-RealPath 'C:\boyle-bir-klasor-yok-g28') -eq 'C:\boyle-bir-klasor-yok-g28')

    Write-Host '--- Assert-NotRunning (taklit surec listesi)'
    function Get-Process { $script:procs }
    $script:procs = @([pscustomobject]@{ Path = $null; ProcessName = 'echoink-desktop'; Id = 7 })
    Check 'yolu okunamayan echoink durdurur' ((Get-Failure { Assert-NotRunning @("$work\p") }) -like '*yolu okunamayan*PID 7*')
    $script:procs = @([pscustomobject]@{ Path = $null; ProcessName = 'csrss'; Id = 8 })
    Check 'yolu okunamayan baska surec gecer' (-not (Get-Failure { Assert-NotRunning @("$work\p") }))
    $script:procs = @([pscustomobject]@{ Path = "$work\p\echoink.exe"; ProcessName = 'echoink'; Id = 9 })
    Check 'kok altindaki surec durdurur' ((Get-Failure { Assert-NotRunning @("$work\p") }) -like '*calisan surec*')
    Remove-Item function:Get-Process

    Write-Host '--- guncellemede kullanici dosyalari'
    $target = "$work\prog"; $staging = "$work\prog.yeni"; $previous = "$work\prog.eski"
    New-Item -ItemType Directory -Force "$target\bos\ic", "$target\notlar", $staging | Out-Null
    Set-Content "$target\app.txt" 'eski-program'
    Set-Content "$target\install-manifest.json" '{}'
    Set-Content "$target\notlar\benim.txt" 'benim'
    $seen = Copy-UserItems $target $staging @('app.txt') @('app.txt') @{ 'app.txt' = (Get-Sha "$target\app.txt") }
    Check 'bos klasorler tasinir' (Test-Path "$staging\bos\ic" -PathType Container)
    Check 'kullanici dosyasi kopyalanir' (Test-Path "$staging\notlar\benim.txt")
    Set-Content "$staging\app.txt" 'yeni-program'
    Set-Content "$staging\install-manifest.json" '{}'
    # kopyalamadan sonra, silmeden once
    Set-Content "$target\sonradan.txt" 'sonradan'
    Add-Content "$target\notlar\benim.txt" 'degisti'
    New-Item -ItemType Directory "$target\sonradan-bos" | Out-Null
    [IO.Directory]::Move($target, $previous)
    [IO.Directory]::Move($staging, $target)
    Remove-Previous $previous $target $seen
    Check 'sonradan eklenen dosya korunur' ((Get-Content "$target\sonradan.txt") -eq 'sonradan')
    Check 'sonradan degisen dosyanin yeni hali yedek adiyla korunur' (@(Get-ChildItem "$target\notlar" -Filter 'benim.txt.kullanici-yedek-*').Count -eq 1)
    Check 'sonradan eklenen bos klasor korunur' (Test-Path "$target\sonradan-bos")
    Check 'eski klasor kalmaz' (-not (Test-Path $previous))
    Check 'yeni program dosyasi degismedi' ((Get-Content "$target\app.txt") -eq 'yeni-program')

    $previous = "$work\prog.eski2"; New-Item -ItemType Directory $previous | Out-Null
    Set-Content "$previous\install-manifest.json" '{}'; Set-Content "$previous\kilitli.txt" 'k'
    $handle = [IO.File]::Open("$previous\kilitli.txt", 'Open', 'Read', 'None')
    try { $message = Get-Failure { Remove-Previous $previous $target @{} } } finally { $handle.Dispose() }
    Check 'tasinamayan dosyada hata; klasor, dosya, manifest duruyor' ($message -and (Test-Path "$previous\kilitli.txt") -and (Test-Path "$previous\install-manifest.json"))

    Write-Host '--- -WhatIf altinda ozet'
    $WhatIfPreference = $true
    try { $ok = Test-Hash $source $sha } catch { $ok = $false } finally { $WhatIfPreference = $false }
    Check 'uninstall -WhatIf icin ozet denetimi calisir' $ok

    Write-Host '--- uv ozeti'
    $pins = Get-Content "$PSScriptRoot\..\pins.json" -Raw | ConvertFrom-Json
    $uv = Get-Command uv.exe -ErrorAction SilentlyContinue
    if ($uv) { Check 'yerel uv.exe sabit ozeti tutuyor' (Test-Hash $uv.Source $pins.uv_exe.sha256) }
    else { Write-Host 'NOT RUN yerel uv.exe yok' }
    Check 'baska dosya tutmuyor' (-not (Test-Hash $source $pins.uv_exe.sha256))
} finally {
    # Once baglantinin kendisi: ozyinelemeli silme icine girmesin.
    if (Test-Path -LiteralPath $link) { [IO.Directory]::Delete($link) }
    Remove-Item -LiteralPath $work -Recurse -Force
}
Write-Host "`nbasarisiz: $script:fail"
exit $script:fail
