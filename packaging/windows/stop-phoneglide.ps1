# Stops running PhoneGlide processes before install/upgrade/uninstall.
# 1. Asks the local daemon to shut down gracefully with POST /api/shutdown.
# 2. Closes desktop windows gracefully, then falls back to taskkill /T /F.
# 3. With -StopTools, also stops processes whose executable lives under the
#    per-user PhoneGlide tools directory (for optional data removal).
param(
    [switch]$StopTools
)

$ErrorActionPreference = 'SilentlyContinue'

function Get-ConfigDir {
    $dir = $env:PHONEGLIDE_CONFIG_DIR
    if ([string]::IsNullOrWhiteSpace($dir)) {
        $dir = Join-Path $env:APPDATA 'phoneglide'
    }
    return $dir
}

function Wait-ForExit {
    param([string[]]$Names, [int]$Seconds)
    $deadline = (Get-Date).AddSeconds($Seconds)
    while ((Get-Date) -lt $deadline) {
        $alive = @(Get-Process -ErrorAction SilentlyContinue | Where-Object { $Names -contains $_.ProcessName })
        if ($alive.Count -eq 0) {
            return
        }
        Start-Sleep -Milliseconds 200
    }
}

$configDir = Get-ConfigDir
$token = $env:PHONEGLIDE_TOKEN
if ([string]::IsNullOrWhiteSpace($token)) {
    $tokenPath = Join-Path $configDir 'token'
    if (Test-Path -LiteralPath $tokenPath) {
        try {
            $token = (Get-Content -LiteralPath $tokenPath -Raw).Trim()
        } catch {
            $token = $null
        }
    }
}

# Ask an already-running daemon to stop gracefully (closes sessions/resources).
if (-not [string]::IsNullOrWhiteSpace($token)) {
    try {
        $headers = @{ 'X-PhoneGlide-Token' = $token }
        Invoke-WebRequest -UseBasicParsing -Uri 'http://127.0.0.1:17665/api/shutdown' -Method Post -Headers $headers -TimeoutSec 2 | Out-Null
    } catch {
        # Daemon not running, not reachable, or token changed - fall through.
    }
}

Wait-ForExit -Names @('phoneglide') -Seconds 4

$taskkill = Join-Path $env:SystemRoot 'System32\taskkill.exe'
if (-not (Test-Path -LiteralPath $taskkill)) {
    $taskkill = 'taskkill.exe'
}

# Ask desktop windows to close first (WM_CLOSE). The tray may keep the app
# alive, so this is best-effort and the forced fallback below always runs.
foreach ($image in @('PhoneGlide Desktop.exe', 'phoneglide-desktop.exe')) {
    & $taskkill /IM $image /T 2>$null | Out-Null
}
Start-Sleep -Milliseconds 800

# Force-stop anything still running, including child processes.
foreach ($image in @('PhoneGlide Desktop.exe', 'phoneglide-desktop.exe', 'phoneglide.exe')) {
    & $taskkill /IM $image /T /F 2>$null | Out-Null
}
Wait-ForExit -Names @('PhoneGlide Desktop', 'phoneglide-desktop', 'phoneglide') -Seconds 3

if ($StopTools) {
    $toolsDir = Join-Path $configDir 'tools'
    if (Test-Path -LiteralPath $toolsDir) {
        try {
            $prefix = [System.IO.Path]::GetFullPath($toolsDir).TrimEnd('\') + '\'
        } catch {
            $prefix = $null
        }
        if ($prefix) {
            foreach ($proc in @(Get-Process -ErrorAction SilentlyContinue)) {
                try {
                    $path = $proc.Path
                    if ($path -and ([System.IO.Path]::GetFullPath($path)).StartsWith($prefix, [System.StringComparison]::OrdinalIgnoreCase)) {
                        & $taskkill /PID $proc.Id /T /F 2>$null | Out-Null
                    }
                } catch {
                    # Process exited or path is inaccessible.
                }
            }
        }
    }
}

Start-Sleep -Milliseconds 300
exit 0
