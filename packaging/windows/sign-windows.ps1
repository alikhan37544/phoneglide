# Optional Authenticode signing helper for Windows release artifacts.
# Requires env WINDOWS_CERTIFICATE (base64-encoded PFX) and
# WINDOWS_CERTIFICATE_PASSWORD. When WINDOWS_CERTIFICATE is not set the script
# exits successfully without signing so workflows can gate on it.
param(
    [Parameter(Mandatory = $true)]
    [string[]]$Files
)

$ErrorActionPreference = 'Stop'

if ([string]::IsNullOrWhiteSpace($env:WINDOWS_CERTIFICATE)) {
    Write-Output 'WINDOWS_CERTIFICATE is not set; skipping Authenticode signing.'
    exit 0
}

$tempRoot = $env:RUNNER_TEMP
if ([string]::IsNullOrWhiteSpace($tempRoot)) {
    $tempRoot = $env:TEMP
}
$pfxPath = Join-Path $tempRoot ('phoneglide-signing-{0}.pfx' -f [Guid]::NewGuid().ToString('N'))

$signTool = $null
$kitsBin = Join-Path ${env:ProgramFiles(x86)} 'Windows Kits\10\bin'
if (Test-Path -LiteralPath $kitsBin) {
    $found = Get-ChildItem -Path $kitsBin -Filter 'signtool.exe' -Recurse -ErrorAction SilentlyContinue |
        Where-Object { $_.FullName -match '\\x64\\signtool\.exe$' } |
        Sort-Object FullName -Descending |
        Select-Object -First 1
    if ($found) {
        $signTool = $found.FullName
    }
}
if (-not $signTool) {
    $cmd = Get-Command signtool.exe -ErrorAction SilentlyContinue
    if ($cmd) {
        $signTool = $cmd.Source
    }
}
if (-not $signTool) {
    throw 'signtool.exe was not found. Install the Windows SDK or put signtool.exe on PATH.'
}

$timestamp = $env:WINDOWS_TIMESTAMP_URL
if ([string]::IsNullOrWhiteSpace($timestamp)) {
    $timestamp = 'http://timestamp.digicert.com'
}

$password = $env:WINDOWS_CERTIFICATE_PASSWORD
if ($null -eq $password) {
    $password = ''
}

try {
    $bytes = [Convert]::FromBase64String($env:WINDOWS_CERTIFICATE)
    [IO.File]::WriteAllBytes($pfxPath, $bytes)
    foreach ($file in $Files) {
        if (-not (Test-Path -LiteralPath $file)) {
            throw "File to sign not found: $file"
        }
        Write-Output "Signing $file"
        $signArgs = @('sign', '/fd', 'SHA256', '/f', $pfxPath)
        if (-not [string]::IsNullOrEmpty($password)) {
            $signArgs += @('/p', $password)
        }
        $signArgs += @('/tr', $timestamp, '/td', 'SHA256', $file)
        & $signTool @signArgs
        if ($LASTEXITCODE -ne 0) {
            throw "signtool failed for $file (exit code $LASTEXITCODE)"
        }
    }
} finally {
    Remove-Item -LiteralPath $pfxPath -Force -ErrorAction SilentlyContinue
}
