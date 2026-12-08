# Builds the app and stages the example plugins next to the executable so a
# fresh install can be tried with File > Open (or a plugin drop) right away.
$ErrorActionPreference = "Stop"
Set-Location (Split-Path -Parent $PSScriptRoot)

go tool mygo build
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

$out = "build/windows-amd64"
New-Item -ItemType Directory -Force "$out/plugins" | Out-Null
Copy-Item "examples/plugins/py-drive" "$out/plugins/py-drive" -Recurse -Force
Copy-Item "examples/demos/*.wisp" "$out/" -Force

Write-Host "staged plugins and demos into $out"
