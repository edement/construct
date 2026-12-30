$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $false
$root = Split-Path -Parent $PSScriptRoot
$appPath = Join-Path $root 'bin/Workbench-local.exe'

$running = Get-Process -Name 'Workbench-local' -ErrorAction SilentlyContinue |
    Where-Object Path -EQ $appPath
if ($running) { throw 'Close the running Workbench-local.exe before rebuilding.' }

if (!(Test-Path -LiteralPath (Join-Path $root 'bin/runtime/python/python.exe'))) {
    # Reuse the standard setup to prepare Python and build the first executable.
    & (Join-Path $PSScriptRoot 'windows.ps1')
    Copy-Item -LiteralPath (Join-Path $root 'bin/Workbench.exe') -Destination $appPath -Force
} else {
    Push-Location (Join-Path $root 'frontend')
    try {
        $lockHash = (Get-FileHash -LiteralPath 'package-lock.json').Hash
        $stamp = 'node_modules/.workbench-dev-lock'
        if (!(Test-Path -LiteralPath $stamp) -or (Get-Content -LiteralPath $stamp -Raw).Trim() -ne $lockHash) {
            npm.cmd ci --cache ../.npm --no-audit --no-fund
            if ($LASTEXITCODE -ne 0) { throw 'Could not install frontend dependencies.' }
            Set-Content -LiteralPath $stamp -Value $lockHash
        }
        npm.cmd run build -- --configLoader runner
        if ($LASTEXITCODE -ne 0) { throw 'Could not build the frontend.' }
    } finally { Pop-Location }

    $env:GOPATH = Join-Path $root '.go'
    $env:GOCACHE = Join-Path $root '.gocache'
    $env:GOOS = 'windows'
    $env:GOARCH = 'amd64'
    $env:CGO_ENABLED = '0'
    Push-Location $root
    try {
        go build -trimpath -ldflags '-H windowsgui' -o $appPath .
        if ($LASTEXITCODE -ne 0) { throw 'Could not build Workbench-local.exe.' }
    } finally { Pop-Location }
}

$devServerUrl = $env:FRONTEND_DEVSERVER_URL
try {
    $env:FRONTEND_DEVSERVER_URL = $null
    Start-Process -FilePath $appPath -WorkingDirectory $root -WindowStyle Normal
} finally {
    $env:FRONTEND_DEVSERVER_URL = $devServerUrl
}
