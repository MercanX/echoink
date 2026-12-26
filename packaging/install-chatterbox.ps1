# Chatterbox calistiricisi, paketleri ve modeli (workers\chatterbox\README.md adimlari).
# Sistem Python'u, PATH ve suruculer degistirilmez.
#   .\install-chatterbox.ps1 [-Kit <kit klasoru>] [-ReplaceManual]
# -ReplaceManual: isaretsiz (elle kurulmus) python/site-packages klasorunu
# .yedek-<zaman> adiyla saklayip yerine yenisini kurar.
param([string]$Kit, [switch]$ReplaceManual, [switch]$KitVerified)
. "$PSScriptRoot\common.ps1"

$data = Get-DataDir
Write-Paths $data $PSScriptRoot
$pins = Get-Content -LiteralPath "$PSScriptRoot\pins.json" -Raw -Encoding UTF8 | ConvertFrom-Json
$worker = "$PSScriptRoot\workers\chatterbox"
$model = Get-Content -LiteralPath "$worker\model.json" -Raw -Encoding UTF8 | ConvertFrom-Json
$runtime = 'runtimes\chatterbox'
$expected = Get-RuntimePins $PSScriptRoot
if ($Kit) {
    $Kit = (Get-FullPath $Kit).TrimEnd('\')
    if (-not $KitVerified) { Assert-Kit $Kit }
}
Assert-NotRunning @((Join-Path $data $runtime))

# Once durum: hangi klasor yeniden kurulacak? Hicbir sey degistirilmeden karar verilir.
$build = @()
$manual = @()
# Gecici adlar her calistirmada benzersizdir: betik yalniz kendi olusturdugunu siler.
$run = [guid]::NewGuid().ToString('N').Substring(0, 8)
$folder = Resolve-Inside $data $runtime
foreach ($name in 'python', 'site-packages') {
    $rel = "$runtime\$name"
    $final = Resolve-Inside $data $rel
    $found = @(if (Test-Path -LiteralPath $folder) {
        Get-ChildItem -LiteralPath $folder -Directory -Force |
            Where-Object { $_.Name -match "^$name\.(eski|yeni)-[0-9a-f]{8}$" }
    })
    $previous = @($found | Where-Object { $_.Name -like "$name.eski-*" -and (Read-Pin $_.FullName) })
    # Yer degistirme yarida kaldiysa eskisi geri alinir.
    if (-not (Test-Path -LiteralPath $final)) {
        if ($previous.Count -gt 1) {
            throw "birden fazla yarim guncelleme klasoru var, hicbiri silinmedi; dogru olani '$final' adiyla geri adlandirin: $(@($previous | ForEach-Object { $_.FullName }) -join ', ')"
        }
        if ($previous.Count -eq 1) {
            [IO.Directory]::Move((Resolve-Inside $data "$runtime\$($previous[0].Name)"), $final)
            Write-Host "yarim kalan guncelleme geri alindi: $final"
        }
    }
    foreach ($item in $found) {
        if (Test-Path -LiteralPath $item.FullName) { Write-Warning "onceki calistirmadan kalan klasor silinmedi: $($item.FullName)" }
    }
    if (-not (Test-Path -LiteralPath $final)) { $build += $name; continue }
    $pin = Read-Pin $final
    if ($pin -eq $expected[$name]) { Add-Record $data 'dirs' $rel; Write-Host "guncel: $final"; continue }
    if ($null -eq $pin) {
        if (-not $ReplaceManual) {
            throw "isaretsiz (elle kurulmus) klasor var, dokunulmadi: $final. Yedekleyip degistirmek icin -ReplaceManual verin."
        }
        $manual += $name
    }
    $build += $name
}

if ($build.Count -gt 0) {
    # Yenisi eskisinin yanina kurulur, dogrulanir, sonra yer degistirilir.
    $new = @{}
    $zip = $null
    try {
    foreach ($name in $build) {
        $new[$name] = Resolve-Inside $data "$runtime\$name.yeni-$run"
        New-Item -ItemType Directory -Force $new[$name] | Out-Null
    }
    if ($new.ContainsKey('python')) { $python = Join-Path $new['python'] 'python.exe' }
    else { $python = Join-Path $data "$runtime\python\python.exe" }

    if ($Kit) {
        foreach ($name in $build) {
            $source = Resolve-Inside $Kit "$runtime\$name"
            if ((Read-Pin $source) -ne $expected[$name]) { throw "kitteki $name bu paketin surumune ait degil" }
            # Joker kullanilmaz: kit yolunda [ ] olabilir.
            Get-ChildItem -LiteralPath $source -Force | ForEach-Object { Copy-Item -LiteralPath $_.FullName -Destination $new[$name] -Recurse -Force }
        }
    } else {
        if ($new.ContainsKey('python')) {
            $zip = Resolve-Inside $data "$runtime\python-embed-$run.zip"
            Get-PinnedFile $pins.python_zip.url $zip $pins.python_zip.sha256 | Out-Null
            Expand-Archive -LiteralPath $zip -DestinationPath $new['python'] -Force
        }
        if ($new.ContainsKey('site-packages')) {
            $uv = "$PSScriptRoot\tools\uv.exe"
            if (-not (Test-Path -LiteralPath $uv)) { throw "pakette tools\uv.exe yok; paketi build-package.ps1 ile yeniden olusturun" }
            $cache = "$runtime\uv-cache"
            if (-not (Test-Path -LiteralPath (Join-Path $data $cache))) { Add-Record $data 'dirs' $cache }
            $env:UV_CACHE_DIR = Join-Path $data $cache
            & $uv pip install --no-config --python $python --target $new['site-packages'] `
                --torch-backend cu124 --verify-hashes --override "$worker\overrides.txt" -r "$worker\requirements.lock"
            if ($LASTEXITCODE -ne 0) { throw "paket kurulumu tamamlanmadi (uv kodu $LASTEXITCODE). Ayni komutu yeniden calistirin." }
        }
    }

    # Dogrulama: Python acilmali, paketler yuklenebilmeli (model yuklenmez).
    & $python --version
    if ($LASTEXITCODE -ne 0) { throw "kurulan Python acilamadi; eski kurulum yerinde duruyor" }
    if ($new.ContainsKey('site-packages')) { $packages = $new['site-packages'] }
    else { $packages = Join-Path $data "$runtime\site-packages" }
    & $python -c 'import sys, site; site.addsitedir(sys.argv[1]); import torch, soundfile; from chatterbox.mtl_tts import ChatterboxMultilingualTTS' $packages
    if ($LASTEXITCODE -ne 0) { throw "kurulan paketler yuklenemedi; eski kurulum yerinde duruyor" }
    foreach ($name in $build) {
        Set-Content -LiteralPath (Join-Path $new[$name] 'echoink-pin.txt') -Value $expected[$name] -Encoding ASCII
        Write-FileList $new[$name]
    }

    Assert-NotRunning @((Join-Path $data $runtime))
    $moved = @()
    try {
        foreach ($name in $build) {
            $final = Resolve-Inside $data "$runtime\$name"
            $old = $null
            if (Test-Path -LiteralPath $final) {
                if ($manual -contains $name) { $old = "$final.yedek-$(Get-Date -Format 'yyyyMMdd-HHmmss')" }
                else { $old = Resolve-Inside $data "$runtime\$name.eski-$run" }
                [IO.Directory]::Move($final, $old)
            }
            $moved += @{ final = $final; old = $old; new = $new[$name]; manual = ($manual -contains $name) }
            [IO.Directory]::Move($new[$name], $final)
        }
    } catch {
        foreach ($m in $moved) {
            if ((Test-Path -LiteralPath $m.final) -and -not (Test-Path -LiteralPath $m.new)) { [IO.Directory]::Move($m.final, $m.new) }
            if ($m.old) { [IO.Directory]::Move($m.old, $m.final) }
        }
        throw
    }
    foreach ($name in $build) { Add-Record $data 'dirs' "$runtime\$name" }
    foreach ($m in $moved) {
        if (-not $m.old) { continue }
        if ($m.manual) { Write-Host "elle kurulum yedeklendi: $($m.old)"; continue }
        # Eski klasorde kullanicinin ekledigi veya degistirdigi dosya varsa o kalir.
        try {
            $state = Get-RuntimeState $m.old
            Write-Kept $m.old $state
            Remove-RuntimeFiles $m.old $state
        } catch { Write-Warning "eski klasor silinemedi: $($m.old). $_" }
    }
    } finally {
        # Yalniz bu calistirmanin olusturdugu gecici klasor ve dosya silinir.
        foreach ($path in @($new.Values) + $zip) {
            if ($path -and (Test-Path -LiteralPath $path)) {
                try { Remove-Item -LiteralPath $path -Recurse -Force } catch { Write-Warning "gecici dosya silinemedi: $path" }
            }
        }
    }
}

$base = "https://huggingface.co/$($model.repo)/resolve/$($model.revision)"
foreach ($f in $model.files) {
    $rel = "models\chatterbox\$($model.revision)\$($f.name)"
    if ($Kit) { $source = Resolve-Inside $Kit $rel } else { $source = "$base/$($f.name)" }
    Install-Pinned $data $rel $source $f.sha256
}
Write-Host "chatterbox dosyalari hazir. CUDA/CPU uretimi bu betikle denenmez."
