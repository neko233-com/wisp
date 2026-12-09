# Transcode archived OAR audio evidence from PCM wav to mono mp3, and keep the
# owning evidence.json in step (path, original name, sha256).
#
#   pwsh tools/evidence-audio.ps1 -Ffmpeg C:\tools\ffmpeg.exe
#   pwsh tools/evidence-audio.ps1 -Ffmpeg ... -Bitrate 96k -WhatIf
#
# Why: a 14 s mono 48 kHz wav is 1.34 MB and three archived changes put 4 MB of
# PCM in the repo. The evidence only has to be auditable, not mastering grade.
# Every wav under <root>/<change>/evidence/ becomes NNN.mp3; the wav is deleted
# after the json points at the mp3 that actually exists.
param(
    [Parameter(Mandatory = $true)][string]$Ffmpeg,
    [string]$Bitrate = "96k",
    [string]$Root = "agent-rule/archive",
    [switch]$WhatIf
)

$ErrorActionPreference = "Stop"
if (-not (Test-Path -LiteralPath $Ffmpeg)) { throw "ffmpeg not found: $Ffmpeg" }
if (-not (Test-Path -LiteralPath $Root)) { throw "archive not found: $Root" }

$totalBefore = 0.0
$totalAfter = 0.0
$count = 0

foreach ($change in Get-ChildItem -LiteralPath $Root -Directory) {
    $evidenceDir = Join-Path $change.FullName "evidence"
    $jsonPath = Join-Path $change.FullName "evidence.json"
    if (-not (Test-Path -LiteralPath $evidenceDir)) { continue }
    if (-not (Test-Path -LiteralPath $jsonPath)) { continue }

    $wavs = Get-ChildItem -LiteralPath $evidenceDir -Filter *.wav -File
    if (-not $wavs) { continue }

    $doc = Get-Content -LiteralPath $jsonPath -Raw | ConvertFrom-Json
    $changed = $false

    foreach ($wav in $wavs) {
        $mp3 = [IO.Path]::ChangeExtension($wav.FullName, ".mp3")
        $relativeWav = "evidence/$($wav.Name)"
        $relativeMp3 = "evidence/$([IO.Path]::GetFileName($mp3))"

        if ($WhatIf) {
            Write-Host ("would transcode {0} -> {1} ({2})" -f $wav.FullName, $relativeMp3, $Bitrate)
            continue
        }

        & $Ffmpeg -hide_banner -loglevel error -y -i $wav.FullName `
            -vn -ac 1 -ar 48000 -codec:a libmp3lame -b:a $Bitrate $mp3
        if ($LASTEXITCODE -ne 0 -or -not (Test-Path -LiteralPath $mp3)) {
            throw "ffmpeg failed for $($wav.FullName)"
        }

        $sha = (Get-FileHash -LiteralPath $mp3 -Algorithm SHA256).Hash.ToLowerInvariant()
        $item = $doc.items | Where-Object { $_.path -eq $relativeWav } | Select-Object -First 1
        if (-not $item) { throw "$jsonPath has no item for $relativeWav" }

        $item.path = $relativeMp3
        $item.original_name = [IO.Path]::ChangeExtension($item.original_name, ".mp3")
        $item.sha256 = $sha
        $changed = $true

        $before = $wav.Length / 1MB
        $after = (Get-Item -LiteralPath $mp3).Length / 1MB
        $totalBefore += $before
        $totalAfter += $after
        $count++
        Write-Host ("{0}: {1:0.00} MB -> {2:0.00} MB mp3" -f $wav.Name, $before, $after)

        Remove-Item -LiteralPath $wav -Force
    }

    if ($changed) {
        # Same shape oar writes: two-space indent, UTF-8 without BOM.
        $doc | ConvertTo-Json -Depth 8 | Set-Content -LiteralPath $jsonPath -Encoding utf8NoBOM
        Write-Host "updated $jsonPath"
    }
}

if ($WhatIf) { exit 0 }
$saved = $totalBefore - $totalAfter
Write-Host ("{0} files: {1:0.00} MB -> {2:0.00} MB (saved {3:0.00} MB)" -f $count, $totalBefore, $totalAfter, $saved)
