# Stages the release binaries into website/download and publishes the site.
#
# The binaries are build output, so they are never committed: this script is the
# only way they reach the site, and it copies exactly the three files the page
# lists. Run after tools/package.ps1.
#
#   pwsh tools/site.ps1            # stage only
#   pwsh tools/site.ps1 -Deploy    # stage and publish with cf
#
# The GitHub release is the one true artifact: when it exists for this version
# the staged files come from it, byte for byte, so a visitor who switches mirror
# gets the same file. Before the release exists the local build is staged.
param(
    [switch]$Deploy,
    [switch]$RefreshDemos,
    [switch]$LocalBuild,
    [string]$Ffmpeg = ""
)

$ErrorActionPreference = "Stop"
Set-Location (Split-Path -Parent $PSScriptRoot)

$version = (Get-Content mygo.json -Raw | ConvertFrom-Json).version
$slug = "wisp"
$assets = @(
    @{ from = "build/windows-amd64/$slug-setup-$version-amd64.exe"; to = "$slug-setup-$version-amd64.exe" },
    @{ from = "build/$slug-$version-win64-portable.zip";            to = "$slug-$version-win64-portable.zip" },
    @{ from = "build/windows-amd64/cli/$slug.exe";                  to = "$slug.exe" }
)

New-Item -ItemType Directory -Force website/download | Out-Null
# Only the current version's assets may sit here: a stale name would keep
# serving a build the page no longer links.
$keep = $assets | ForEach-Object { $_.to }
Get-ChildItem website/download -File -Filter "wisp*" |
    Where-Object { $keep -notcontains $_.Name } |
    ForEach-Object { Remove-Item $_.FullName -Force; Write-Host "dropped stale $($_.Name)" }
# Sizes are reported in MB with two decimals everywhere, and a non-empty file
# never reads as 0.00.
function Format-MB([long]$bytes) {
    $mb = [math]::Round($bytes / 1MB, 2)
    if ($mb -lt 0.01) { $mb = 0.01 }
    return ('{0:0.00} MB' -f $mb)
}

# The release is the artifact of record: staging its bytes means both mirrors
# hand out an identical file, so a checksum published once is true everywhere.
# Before the tag exists (or with -LocalBuild) the local build is staged.
$fromRelease = $false
if (-not $LocalBuild -and (Get-Command gh -ErrorAction SilentlyContinue)) {
    gh release download "v$version" -D website/download --clobber 2>$null
    $fromRelease = ($LASTEXITCODE -eq 0)
    if ($fromRelease) { Write-Host "staging release v$version" }
}
if (-not $fromRelease) {
    foreach ($a in $assets) {
        if (-not (Test-Path $a.from)) {
            throw "missing build output: $($a.from) (run tools/package.ps1 first)"
        }
        Copy-Item $a.from "website/download/$($a.to)" -Force
    }
}
foreach ($a in $assets) {
    $staged = "website/download/$($a.to)"
    if (-not (Test-Path $staged)) { throw "release v$version has no $($a.to)" }
    Write-Host ("staged {0} ({1})" -f $a.to, (Format-MB (Get-Item $staged).Length))
}

# sources.json drives both the file list and the mirror probe; keep its version
# and sizes in step with what was just staged.
$srcPath = "website/sources.json"
$src = Get-Content $srcPath -Raw | ConvertFrom-Json
$previousVersion = $src.version
$src.version = $version
$src.released = (Get-Date).ToString("yyyy-MM-dd")
foreach ($key in $src.files.PSObject.Properties.Name) {
    $file = $src.files.$key
    # File names carry the version; keep them in step or the links 404.
    $file.name = $file.name -replace '\d+\.\d+\.\d+', $version
    $staged = "website/download/$($file.name)"
    if (Test-Path $staged) {
        $file.size = Format-MB (Get-Item $staged).Length
        # The page prints this so a download can be checked against the file it
        # came from, and against the same asset on the other mirror.
        $file | Add-Member -NotePropertyName sha256 -NotePropertyValue ((Get-FileHash $staged -Algorithm SHA256).Hash.ToLower()) -Force
    }
    foreach ($s in $file.sources) {
        if ($s.url -notmatch '^https?://') {
            $s.url = "download/$($file.name)"
        } elseif ($s.url -match '/releases/download/') {
            # A release URL names a tag and an asset; both move with the version
            # or the mirror hands out last release's file.
            $s.url = $s.url -replace '/download/v[\d.]+/[^/]+$', "/download/v$version/$($file.name)"
        }
    }
}
$src | ConvertTo-Json -Depth 8 | Set-Content $srcPath -Encoding utf8
Write-Host "updated $srcPath for $version"

# The page hardcodes the version in the brand, the release links and the
# structured data. Follow mygo.json so a bump cannot leave a 0.4.0 link behind
# pointing at a tag that no longer matches the download.
if ($previousVersion -and $previousVersion -ne $version) {
    # i18n.js carries the English "Free · x.y.z" line, so it moves too.
    foreach ($path in @("website/index.html", "website/i18n.js")) {
        $text = Get-Content $path -Raw
        if ($text.Contains($previousVersion)) {
            Set-Content $path ($text.Replace($previousVersion, $version)) -Encoding utf8NoBOM
            Write-Host "$path : $previousVersion -> $version"
        }
    }
}

# Demo excerpts: rendered by the shipped CLI, mixed to mono 16-bit by
# tools/clip so the page plays them without pulling 8 MB each. Cached in
# website/assets — pass -RefreshDemos after the engine changes. The excerpts are
# mp3: three 14 s mono wav files were 3.84 MB of the first load, the same audio
# at 160k is 0.82 MB. wav -> clip -> mp3 keeps the clip tool unchanged.
$demos = @(
    @{ id = "neon-drive"; from = 0; to = 32 },
    @{ id = "berlin-deep"; from = 0; to = 32 },
    @{ id = "cinematic-drift"; from = 16; to = 48 }
)
$cli = "build/windows-amd64/cli/$slug.exe"
$missing = -not (Test-Path "website/assets/demo-neon-drive.mp3")
if ($RefreshDemos -or $missing) {
    if (-not (Test-Path $cli)) { throw "missing $cli (run tools/package.ps1 first)" }
    if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
        throw "go is not on PATH; tools/clip cannot run (needed only with -RefreshDemos)"
    }
    # -Ffmpeg wins; otherwise WISP_FFMPEG, the per-user Tools install, winget's
    # link, then PATH. The per-user path matches where this project keeps go.
    $encoder = $null
    if ($Ffmpeg) {
        if (Test-Path $Ffmpeg) { $encoder = (Resolve-Path $Ffmpeg).Path }
        else { $encoder = (Get-Command $Ffmpeg -ErrorAction SilentlyContinue).Source }
    }
    if (-not $encoder) {
        foreach ($cand in @($env:WISP_FFMPEG,
                            (Join-Path $env:USERPROFILE "Tools\ffmpeg\bin\ffmpeg.exe"),
                            (Join-Path $env:LOCALAPPDATA "Microsoft\WinGet\Links\ffmpeg.exe"))) {
            if ($cand -and (Test-Path $cand)) { $encoder = (Resolve-Path $cand).Path; break }
        }
    }
    if (-not $encoder) {
        $encoder = (Get-Command ffmpeg -ErrorAction SilentlyContinue).Source
    }
    if (-not $encoder) {
        throw "ffmpeg not found; pass -Ffmpeg <path\to\ffmpeg.exe> or set WISP_FFMPEG (looked in PATH, %USERPROFILE%\Tools\ffmpeg\bin, winget links)"
    }
    $tmp = Join-Path $env:TEMP "wisp-site"
    New-Item -ItemType Directory -Force $tmp | Out-Null
    foreach ($d in $demos) {
        $proj = Join-Path $tmp "$($d.id).wisp"
        $wav = Join-Path $tmp "$($d.id).wav"
        $excerpt = Join-Path $tmp "$($d.id)-14s.wav"
        & $cli demo $d.id -o $proj | Out-Null
        & $cli render $proj -o $wav --from $d.from --to $d.to | Out-Null
        if ($LASTEXITCODE -ne 0) { throw "render failed for $($d.id)" }
        go run ./tools/clip -in $wav -out $excerpt -sec 14
        if ($LASTEXITCODE -ne 0) { throw "clip failed for $($d.id)" }
        & $encoder -hide_banner -loglevel error -y -i $excerpt -ac 1 -ar 48000 `
            -codec:a libmp3lame -b:a 160k "website/assets/demo-$($d.id).mp3"
        if ($LASTEXITCODE -ne 0) { throw "mp3 encode failed for $($d.id)" }
    }
} else {
    Write-Host "demo excerpts already staged (use -RefreshDemos to rebuild)"
}

if (-not $Deploy) {
    Write-Host "staged site; run with -Deploy to publish"
    exit 0
}

# cf, not wrangler: the CLI in use. `cf pages deploy` rejects legacy Pages
# projects, so this publishes as a Worker with static assets.
cf deploy website
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
Write-Host "published https://wisp.neko233.com"

