# whisper.cpp motoru ve modelleri. Paket klasorunden calistirilir.
#   .\install-whisper.ps1 [-Models base,small | all] [-Kit <kit klasoru>]
param([string[]]$Models = @('base'), [string]$Kit, [switch]$KitVerified)
. "$PSScriptRoot\common.ps1"

$data = Get-DataDir
Write-Paths $data $PSScriptRoot
$manifest = Get-Content -LiteralPath "$PSScriptRoot\whisper-manifest.json" -Raw -Encoding UTF8 | ConvertFrom-Json
$pins = Get-Content -LiteralPath "$PSScriptRoot\pins.json" -Raw -Encoding UTF8 | ConvertFrom-Json

# "-File" ile calistirilinca "base,small" tek metin gelir.
$Models = @($Models | ForEach-Object { $_ -split ',' } | Where-Object { $_ })
$known = @($manifest.models.files | ForEach-Object { $_.name })
if ($Models -contains 'all') { $Models = $known }
foreach ($m in $Models) { if ($known -notcontains $m) { throw "bilinmeyen model: $m (secenekler: $($known -join ', '))" } }

if ($Kit) {
    $Kit = (Get-FullPath $Kit).TrimEnd('\')
    if (-not $KitVerified) { Assert-Kit $Kit }
}
Assert-NotRunning @((Join-Path $data 'engines\whisper'))

$engineFiles = @($manifest.engine.files)
$missing = @($engineFiles | Where-Object { -not (Test-Hash (Resolve-Inside $data "engines\whisper\$($_.path)") $_.sha256) })
if ($missing.Count -gt 0) {
    $work = Join-Path $data ("temp\install-whisper-" + [guid]::NewGuid().ToString('N'))
    try {
        New-Item -ItemType Directory -Force "$work\x" | Out-Null
        if (-not $Kit) {
            Get-PinnedFile $pins.whisper_zip.url "$work\whisper.zip" $pins.whisper_zip.sha256 | Out-Null
            Expand-Archive -LiteralPath "$work\whisper.zip" -DestinationPath "$work\x"
        }
        foreach ($f in $missing) {
            if ($Kit) {
                $source = Resolve-Inside $Kit "engines\whisper\$($f.path)"
            } else {
                $found = @(Get-ChildItem -LiteralPath "$work\x" -Recurse -File | Where-Object { $_.Name -eq $f.path })
                if ($found.Count -ne 1) { throw "pakette beklenen dosya yok veya birden fazla: $($f.path)" }
                $source = $found[0].FullName
            }
            Install-Pinned $data "engines\whisper\$($f.path)" $source $f.sha256
        }
    } finally {
        if (Test-Path -LiteralPath $work) { Remove-Item -LiteralPath $work -Recurse -Force }
    }
}

foreach ($m in $manifest.models.files) {
    if ($Models -notcontains $m.name) { continue }
    $rel = "models\whisper\$($m.path)"
    if ($Kit) {
        $source = Resolve-Inside $Kit $rel
        if (-not (Test-Path -LiteralPath $source)) { throw "kitte model yok: $($m.name)" }
    } else {
        $source = $manifest.models.source + $m.path
    }
    Install-Pinned $data $rel $source $m.sha256
}

# Motorun bu makinede acildigini dene. 0xC0000135: gerekli bir DLL bulunamadi.
$exe = Join-Path $data "engines\whisper\$($engineFiles[0].path)"
$p = Start-Process -FilePath $exe -ArgumentList '--help' -WindowStyle Hidden -Wait -PassThru
if ($p.ExitCode -eq -1073741515) {
    throw "whisper-cli acilamadi: eksik DLL. Microsoft Visual C++ Redistributable (x64) kurulu olmayabilir."
}
if ($p.ExitCode -ne 0) { throw "whisper-cli --help basarisiz (kod $($p.ExitCode))" }
Write-Host "whisper hazir: $($Models -join ', ')"
