param([switch]$Package)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$toolsPath = Join-Path $root '.tools'
New-Item -ItemType Directory -Force $toolsPath | Out-Null

function Invoke-Checked {
    param([string]$Program, [string[]]$Arguments)
    & $Program @Arguments
    if ($LASTEXITCODE -ne 0) { throw "$Program exited with code $LASTEXITCODE." }
}

function Get-BuildAsset {
    param([string]$Name, [string]$Url, [string]$Sha256)
    $target = Join-Path $toolsPath $Name
    if (!(Test-Path -LiteralPath $target)) {
        $download = "$target.download"
        Invoke-Checked curl.exe @('-fsSL', '--retry', '2', '-o', $download, $Url)
        if ($Sha256 -and (Get-FileHash -LiteralPath $download).Hash -ne $Sha256) {
            throw "Checksum mismatch for $Name."
        }
        Move-Item -LiteralPath $download -Destination $target -Force
    }
    if ($Sha256 -and (Get-FileHash -LiteralPath $target).Hash -ne $Sha256) {
        throw "Checksum mismatch for $Name."
    }
    return $target
}

$pythonArchive = Get-BuildAsset 'python.zip' 'https://www.python.org/ftp/python/3.13.11/python-3.13.11-embed-amd64.zip' '1EC066FB61BA5E8C73E29E048CD07C26850F74585E3A116005135B31B8004890'
$numpyHash = 'A899699294F28F7BE8992853C0C60741F16FF199205E2E6CDCA155762CBAA59D'
if (Test-Path -LiteralPath (Join-Path $toolsPath 'numpy.zip')) {
    $numpyArchive = Get-BuildAsset 'numpy.zip' '' $numpyHash
} else {
    $numpyInfo = Invoke-RestMethod 'https://pypi.org/pypi/numpy/2.4.0/json'
    $numpyWheel = $numpyInfo.urls | Where-Object filename -eq 'numpy-2.4.0-cp313-cp313-win_amd64.whl'
    if ($null -eq $numpyWheel) { throw 'NumPy wheel for CPython 3.13 on Windows x64 was not found.' }
    $numpyArchive = Get-BuildAsset 'numpy.zip' $numpyWheel.url $numpyHash
}

$pythonRoot = Join-Path $root 'bin/runtime/python'
Expand-Archive -LiteralPath $pythonArchive -DestinationPath $pythonRoot -Force
Expand-Archive -LiteralPath $numpyArchive -DestinationPath (Join-Path $pythonRoot 'Lib/site-packages') -Force
Add-Content -LiteralPath (Join-Path $pythonRoot 'python313._pth') -Value 'Lib/site-packages'
Invoke-Checked (Join-Path $pythonRoot 'python.exe') @('-I', '-c', 'import numpy; print(numpy.__name__, numpy.__version__)')

$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
$env:GOPATH = Join-Path $root '.go'
$env:GOCACHE = Join-Path $root '.gocache'
$env:WORKBENCH_TEST_PYTHON = Join-Path $pythonRoot 'python.exe'

Push-Location (Join-Path $root 'frontend')
try {
    Invoke-Checked npm.cmd @('ci', '--cache', '../.npm', '--no-audit', '--no-fund')
    Invoke-Checked npm.cmd @('run', 'build')
} finally { Pop-Location }

Push-Location $root
try {
    Invoke-Checked go @('test', './...')
    Invoke-Checked go @('build', '-trimpath', '-ldflags', '-H windowsgui', '-o', 'bin/Workbench.exe', '.')
} finally { Pop-Location }

if ($Package) {
    $nsis = Get-BuildAsset 'nsis.zip' 'https://github.com/tauri-apps/binary-releases/releases/download/nsis-3.11/nsis-3.11.zip' 'C7D27F780DDB6CFFB4730138CD1591E841F4B7EDB155856901CDF5F214394FA1'
    $webview = Get-BuildAsset 'webview.exe' 'https://go.microsoft.com/fwlink/?linkid=2124701' ''
    $signature = Get-AuthenticodeSignature -LiteralPath $webview
    if ($signature.Status -ne 'Valid' -or $signature.SignerCertificate.Subject -notmatch 'CN=Microsoft Corporation') {
        throw 'Could not verify the Microsoft signature on the WebView2 installer.'
    }
    $nsisDir = Join-Path $toolsPath 'nsis'
    Expand-Archive -LiteralPath $nsis -DestinationPath $nsisDir -Force
    $compiler = Get-ChildItem -LiteralPath $nsisDir -Filter 'makensis.exe' -Recurse |
        Where-Object { $_.Directory.Name -ieq 'Bin' } | Select-Object -First 1
    if ($null -eq $compiler) { throw 'NSIS compiler was not found.' }
    Invoke-Checked $compiler.FullName @('/INPUTCHARSET', 'UTF8', (Join-Path $PSScriptRoot 'windows.nsi'))
}
