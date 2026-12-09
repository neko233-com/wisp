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
$appMb = [math]::Round($app.Length / 1MB, 2)
$cliMb = [math]::Round($cli.Length / 1MB, 2)

# A portable build that cannot run headless is worthless: prove the CLI answers,
# and that it answers with the version this package claims.
$cliVersion = & "$out/cli/wisp.exe" version
if ($LASTEXITCODE -ne 0) { throw "cli\wisp.exe version failed" }
if ($cliVersion -notmatch [regex]::Escape($version)) {
    throw "cli reports '$cliVersion' but mygo.json says $version (ldflags stamp lost)"
}
Write-Host "cli: $cliVersion"

# Portable zip: GUI, CLI, plugins and the demos, nothing else.
$zip = "build/wisp-$version-win64-portable.zip"
if (Test-Path $zip) { Remove-Item $zip -Force }
Compress-Archive -Path "$out/Wisp.exe", "$out/cli", "$out/plugins", "$out/*.wisp" -DestinationPath $zip -CompressionLevel Optimal
$zipMb = [math]::Round((Get-Item $zip).Length / 1MB, 2)

$setup = Get-Item "$out/wisp-setup-$version-amd64.exe"
$setupMb = [math]::Round($setup.Length / 1MB, 2)

Write-Host "staged Wisp.exe ($appMb MB) + cli/wisp.exe ($cliMb MB) + plugins + demos in $out"
Write-Host "portable zip $zip ($zipMb MB)"
Write-Host "installer   $($setup.FullName) ($setupMb MB)"
