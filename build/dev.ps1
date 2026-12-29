param([ValidateRange(1, 65535)][int]$Port = 9245)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$frontend = Join-Path $root 'frontend'
$url = "http://127.0.0.1:$Port"
$env:GOPATH = Join-Path $root '.go'
$env:GOCACHE = Join-Path $root '.gocache'
$env:CGO_ENABLED = '0'
$vite = $null
$app = $null
$probe = $null

Push-Location $root
try {
    if (!(Test-Path -LiteralPath 'bin/runtime/python/python.exe')) {
        & (Join-Path $PSScriptRoot 'windows.ps1')
    }

    Push-Location $frontend
    try {
        $lockHash = (Get-FileHash -LiteralPath 'package-lock.json').Hash
        $stamp = 'node_modules/.workbench-dev-lock'
        if (!(Test-Path -LiteralPath $stamp) -or (Get-Content -LiteralPath $stamp -Raw).Trim() -ne $lockHash) {
            npm.cmd ci --cache ../.npm --no-audit --no-fund
            if ($LASTEXITCODE -ne 0) { throw 'Could not install frontend dependencies.' }
            Set-Content -LiteralPath $stamp -Value $lockHash
        }
        # go:embed requires a built frontend even when Wails serves assets from Vite.
        if (!(Test-Path -LiteralPath 'dist/index.html')) {
            npm.cmd run build
            if ($LASTEXITCODE -ne 0) { throw 'Could not build the frontend.' }
        }
    } finally { Pop-Location }

    $appPath = Join-Path $root 'bin/Workbench-dev.exe'
    go build -o $appPath .
    if ($LASTEXITCODE -ne 0) { throw 'Could not build the Wails development app.' }

    $viteOptions = @{
        FilePath = (Get-Command node.exe).Source
        WorkingDirectory = $frontend
        ArgumentList = @('node_modules/vite/bin/vite.js', '--port', $Port)
        WindowStyle = 'Hidden'
        PassThru = $true
        RedirectStandardOutput = (Join-Path $root 'bin/vite-dev.log')
        RedirectStandardError = (Join-Path $root 'bin/vite-dev-error.log')
    }
    $vite = Start-Process @viteOptions

    Add-Type -AssemblyName System.Net.Http
    $probeHandler = [System.Net.Http.HttpClientHandler]::new()
    $probeHandler.UseProxy = $false
    $probe = [System.Net.Http.HttpClient]::new($probeHandler)
    $probe.Timeout = [TimeSpan]::FromSeconds(1)
    $ready = $false
    $probeError = 'No response received.'
    for ($attempt = 0; $attempt -lt 40 -and !$vite.HasExited; $attempt++) {
        try {
            $response = $probe.GetAsync("$url/@vite/client").GetAwaiter().GetResult()
            try {
                if ($response.IsSuccessStatusCode) {
                    $ready = $true
                    break
                }
                $probeError = "HTTP $([int]$response.StatusCode)"
            } finally { $response.Dispose() }
        } catch { $probeError = $_.Exception.GetBaseException().Message }
        Start-Sleep -Milliseconds 250
    }
    if ($vite.HasExited) {
        throw 'Vite exited before it was ready. See bin/vite-dev-error.log.'
    }
    if (!$ready) {
        throw "Vite did not respond at $url. Last check: $probeError See bin/vite-dev.log and bin/vite-dev-error.log."
    }

    $env:FRONTEND_DEVSERVER_URL = $url
    Write-Host "Development mode at $url. Close the app window or press Ctrl+C to exit."
    $appOptions = @{
        FilePath = $appPath
        WorkingDirectory = $root
        WindowStyle = 'Normal'
        PassThru = $true
        RedirectStandardOutput = (Join-Path $root 'bin/wails-dev.log')
        RedirectStandardError = (Join-Path $root 'bin/wails-dev-error.log')
    }
    $app = Start-Process @appOptions
    # Keep the process handle available when Windows PowerShell reads ExitCode.
    [void]$app.Handle
    Wait-Process -Id $app.Id -ErrorAction SilentlyContinue
    $appExitCode = $app.ExitCode
    if ($null -ne $appExitCode -and $appExitCode -ne 0) {
        throw "Wails exited with code $appExitCode. See bin/wails-dev-error.log."
    }
} finally {
    if ($probe) { $probe.Dispose() }
    if ($app -and !$app.HasExited) { Stop-Process -Id $app.Id -ErrorAction SilentlyContinue }
    if ($vite -and !$vite.HasExited) { Stop-Process -Id $vite.Id -ErrorAction SilentlyContinue }
    Pop-Location
}
