# The verification gate in one place, so the GUI, the agent and CI all run the
# same thing. Wisp is pure Go: CGO_ENABLED=0 is a hard rule, not a preference.
$ErrorActionPreference = "Stop"
Set-Location (Split-Path -Parent $PSScriptRoot)
$env:CGO_ENABLED = "0"

function Fail($what) {
    Write-Host "FAIL: $what"
    exit 1
}

go build ./... 2>&1 | Out-Host
if ($LASTEXITCODE -ne 0) { Fail "go build" }

$cgo = go list -f "{{if .CgoFiles}}{{.ImportPath}} {{.CgoFiles}}{{end}}" ./... 2>&1
if ($LASTEXITCODE -ne 0) { Fail "go list" }
$cgo = ($cgo | Where-Object { $_.Trim() -ne "" })
if ($cgo) {
    $cgo | Out-Host
    Fail "cgo files present - Wisp must build with CGO_ENABLED=0"
}

go vet ./... 2>&1 | Out-Host
if ($LASTEXITCODE -ne 0) { Fail "go vet" }

go test ./... 2>&1 | Out-Host
if ($LASTEXITCODE -ne 0) { Fail "go test" }

go tool mygo vet 2>&1 | Out-Host
if ($LASTEXITCODE -ne 0) { Fail "mygo vet" }

Write-Host "checks: build, cgo=0, vet, test, mygo vet all clean"
