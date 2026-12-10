# Builds the app, stages the example plugins beside it, and produces the two
# shippable artifacts: the NSIS installer and the portable zip.
#
# The GUI is Wisp.exe (MyGo). The agent CLI goes into cli\wisp.exe, NOT next to
# the GUI: Windows filenames are case-insensitive, so "Wisp.exe" and "wisp.exe"
# are the same file and the CLI build would silently replace the app.
$ErrorActionPreference = "Stop"
Set-Location (Split-Path -Parent $PSScriptRoot)
$env:CGO_ENABLED = "0"

$version = (Get-Content mygo.json -Raw | ConvertFrom-Json).version
$out = "build/windows-amd64"

go tool mygo build
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

New-Item -ItemType Directory -Force "$out/plugins" | Out-Null
New-Item -ItemType Directory -Force "$out/cli" | Out-Null
Copy-Item "examples/plugins/py-drive" "$out/plugins/py-drive" -Recurse -Force
Copy-Item "examples/demos/*.wisp" "$out/" -Force

# The agent CLI ships beside the GUI so a headless agent can drive the same
# projects the window opens. The version is stamped from mygo.json, which is
# then the only place a release number lives.
$stamp = "-X github.com/neko233-com/wisp/internal/cli.Version=$version"
go build -trimpath -ldflags "-s -w $stamp" -o "$out/cli/wisp.exe" ./cmd/wisp
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

$app = Get-Item "$out/Wisp.exe" -Force
$cli = Get-Item "$out/cli/wisp.exe" -Force
if ($app.Length -eq $cli.Length) {
    throw "Wisp.exe and cli\wisp.exe are the same size ($($app.Length) bytes) — the GUI was overwritten"
}
$appMb = '{0:0.00}' -f ($app.Length / 1MB)
$cliMb = '{0:0.00}' -f ($cli.Length / 1MB)

# A portable build that cannot run headless is worthless: prove the CLI answers,
# and that it answers with the version this package claims.
$cliVersion = & "$out/cli/wisp.exe" version
if ($LASTEXITCODE -ne 0) { throw "cli\wisp.exe version failed" }
if ($cliVersion -notmatch [regex]::Escape($version)) {
    throw "cli reports '$cliVersion' but mygo.json says $version (ldflags stamp lost)"
}
Write-Host "cli: $cliVersion"

# Portable zip: GUI, CLI, plugins and the demos, nothing else.
#
# Written entry by entry with a fixed timestamp and a sorted order, because
# Compress-Archive stamps each file's mtime: the same build would produce a
# different zip every minute, so no published checksum could ever be re-derived.
$zip = "build/wisp-$version-win64-portable.zip"
if (Test-Path $zip) { Remove-Item $zip -Force }

$entries = New-Object System.Collections.Generic.List[object]
$entries.Add(@{ src = "$out/Wisp.exe";     name = "Wisp.exe" })
$entries.Add(@{ src = "$out/cli/wisp.exe"; name = "cli/wisp.exe" })
Get-ChildItem "$out/plugins" -Recurse -File | ForEach-Object {
    $rel = [IO.Path]::GetRelativePath("$out/plugins", $_.FullName).Replace('\', '/')
    $entries.Add(@{ src = $_.FullName; name = "plugins/$rel" })
}
Get-ChildItem $out -Filter *.wisp -File | ForEach-Object {
    $entries.Add(@{ src = $_.FullName; name = $_.Name })
}

Add-Type -AssemblyName System.IO.Compression
Add-Type -AssemblyName System.IO.Compression.FileSystem
$fixedTime = [DateTimeOffset]::new(1980, 1, 1, 0, 0, 0, [TimeSpan]::Zero)
$zipStream = [IO.File]::Open((Join-Path (Get-Location) $zip), [IO.FileMode]::Create)
$archive = [IO.Compression.ZipArchive]::new($zipStream, [IO.Compression.ZipArchiveMode]::Create)
foreach ($e in ($entries | Sort-Object { $_.name })) {
    $entry = $archive.CreateEntry($e.name, [IO.Compression.CompressionLevel]::Optimal)
    $entry.LastWriteTime = $fixedTime
    $src = [IO.File]::OpenRead($e.src)
    $dst = $entry.Open()
    $src.CopyTo($dst)
    $dst.Dispose()
    $src.Dispose()
}
$archive.Dispose()
$zipStream.Dispose()
$zipMb = '{0:0.00}' -f ((Get-Item $zip).Length / 1MB)

$setup = Get-Item "$out/wisp-setup-$version-amd64.exe"
$setupMb = '{0:0.00}' -f ($setup.Length / 1MB)

# Checksums travel with the release so a download can be verified without
# trusting the page it came from. Names are the published asset names: the CLI
# ships as wisp.exe, not cli\wisp.exe.
$sums = @()
foreach ($pair in @(
        @{ file = $zip;                  name = Split-Path $zip -Leaf },
        @{ file = $setup.FullName;       name = $setup.Name },
        @{ file = "$out/cli/wisp.exe";   name = "wisp.exe" })) {
    $hash = (Get-FileHash $pair.file -Algorithm SHA256).Hash.ToLower()
    $sums += ("{0}  {1}" -f $hash, $pair.name)
}
$sums | Set-Content "build/SHA256SUMS" -Encoding utf8NoBOM
Write-Host "checksums build/SHA256SUMS:" -ForegroundColor DarkGray
$sums | ForEach-Object { Write-Host "  $_" }

Write-Host "staged Wisp.exe ($appMb MB) + cli/wisp.exe ($cliMb MB) + plugins + demos in $out"
Write-Host "portable zip $zip ($zipMb MB)"
Write-Host "installer   $($setup.FullName) ($setupMb MB)"
