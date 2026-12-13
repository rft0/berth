# Builds the dashboard, then berth for this PC and for Linux servers, into .\dist
# -SkipWeb keeps the dashboard from the last build.
param([switch]$SkipWeb)
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
$version = if (Test-Path .git) { git describe --tags --always --dirty } else { 'dev' }
$flags = "-s -w -X berth/internal/cli.Version=$version"
New-Item -ItemType Directory -Force dist | Out-Null

function Invoke-Checked($what, [scriptblock]$command) {
    & $command
    if ($LASTEXITCODE -ne 0) { throw "$what failed" }
}

if (-not $SkipWeb) {
    Push-Location web
    try {
        if (-not (Test-Path node_modules)) { Invoke-Checked 'npm ci' { npm ci --no-fund --no-audit } }
        Invoke-Checked 'the type check' { npm run check --silent }
        Invoke-Checked 'the web tests' { npm test --silent }
        Invoke-Checked 'the dashboard build' { npm run build --silent | Out-Null }
    } finally { Pop-Location }
}

function Invoke-Build($os, $arch, $name) {
    $env:CGO_ENABLED = '0'; $env:GOOS = $os; $env:GOARCH = $arch
    try {
        Invoke-Checked "the build for $os/$arch" { go build -trimpath -ldflags $flags -o "dist/$name" ./cmd/berth }
    } finally {
        Remove-Item Env:CGO_ENABLED, Env:GOOS, Env:GOARCH
    }
}

Invoke-Build 'windows' (go env GOARCH) 'berth.exe'
Invoke-Build 'linux' 'amd64' 'berth-linux-amd64'
Invoke-Build 'linux' 'arm64' 'berth-linux-arm64'

# dist now holds everything a GitHub release needs.
Copy-Item install.sh dist/install.sh
$sums = Get-ChildItem dist -File | Where-Object Name -ne 'checksums.txt' | ForEach-Object {
    '{0}  {1}' -f (Get-FileHash $_ -Algorithm SHA256).Hash.ToLower(), $_.Name
}
[IO.File]::WriteAllText("$PSScriptRoot/dist/checksums.txt", ($sums -join "`n") + "`n")
Get-ChildItem dist | Select-Object Name, @{ n = 'MB'; e = { [math]::Round($_.Length / 1MB, 1) } }
