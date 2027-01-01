# Downloads (or uses a provided local copy of) the Microsoft Edge WebView2
# Evergreen Bootstrapper and installs the runtime silently.
param(
    [string]$Bootstrapper = ''
)

$ErrorActionPreference = 'Stop'
try {
    [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
} catch {
}

$url = 'https://go.microsoft.com/fwlink/p/?LinkId=2124703'
$tempExe = Join-Path $env:TEMP 'MicrosoftEdgeWebView2Setup-PhoneGlide.exe'
$exe = $Bootstrapper
$downloaded = $false

if (-not $exe -or -not (Test-Path -LiteralPath $exe)) {
    try {
        Invoke-WebRequest -UseBasicParsing -Uri $url -OutFile $tempExe -TimeoutSec 120
    } catch {
        Write-Output "WebView2 bootstrapper download failed: $($_.Exception.Message)"
        exit 1
    }
    $exe = $tempExe
    $downloaded = $true
}

if (-not (Test-Path -LiteralPath $exe) -or ((Get-Item -LiteralPath $exe).Length -lt 1024)) {
    Write-Output "WebView2 bootstrapper is missing or invalid: $exe"
    if ($downloaded) {
        Remove-Item -LiteralPath $tempExe -Force -ErrorAction SilentlyContinue
    }
    exit 1
}

$code = 1
try {
    $proc = Start-Process -FilePath $exe -ArgumentList '/silent', '/install' -Wait -PassThru -WindowStyle Hidden
    $code = $proc.ExitCode
} catch {
    Write-Output "WebView2 bootstrapper failed to run: $($_.Exception.Message)"
    $code = 1
}

if ($downloaded) {
    Remove-Item -LiteralPath $tempExe -Force -ErrorAction SilentlyContinue
}

Write-Output "WebView2 bootstrapper exit code: $code"
if ($code -ne 0) {
    exit $code
}
exit 0
