# deploy-tailscale.ps1
#
# One-shot deploy for crush-web over Tailscale:
#   1. Verify the tailscale CLI is available and logged in (100.x IPv4 exists).
#   2. Verify crush server is reachable at http://127.0.0.1:18730/v1/health.
#   3. Launch crush-web bound to the Tailscale IP (default port 8080), so a
#      phone on the same tailnet can open http://<100.x>:<port>.
#
# Usage (PowerShell):
#   powershell -ExecutionPolicy Bypass -File scripts\deploy-tailscale.ps1
#   powershell -ExecutionPolicy Bypass -File scripts\deploy-tailscale.ps1 -Port 8081
#
# This script only LAUNCHES the process. For persistence / auto-restart on
# crash or boot, choose one (comment examples, adjust paths):
#   - Task Scheduler (run at logon, restart on failure):
#       schtasks /Create /TN "crush-web" /TR "\"C:\path\to\crush-web.exe\" --bind 100.x.y.z:8080 --crush-url http://127.0.0.1:18730" /SC ONLOGON /RL HIGHEST /F
#   - nssm (run as a service):
#       nssm install crush-web "C:\path\to\crush-web.exe" "--bind 100.x.y.z:8080 --crush-url http://127.0.0.1:18730"
#       nssm start crush-web

param(
    [int]$Port = 8080
)

$ErrorActionPreference = "Stop"

$CrushURL = "http://127.0.0.1:18730"
$exe = Join-Path (Split-Path $PSScriptRoot -Parent) "crush-web.exe"
$logDir = Join-Path $PSScriptRoot "logs"

# --- 1. crush-web binary -----------------------------------------------------
if (-not (Test-Path $exe)) {
    Write-Host "ERROR: $exe not found. Build it first (see README '快速开始' step 2):" -ForegroundColor Red
    Write-Host '  go build -o crush-web.exe .'
    exit 1
}

# --- 2. tailscale CLI --------------------------------------------------------
$ts = Get-Command tailscale -ErrorAction SilentlyContinue
if (-not $ts) {
    foreach ($p in @("$env:ProgramFiles\Tailscale\tailscale.exe", "${env:ProgramFiles(x86)}\Tailscale\tailscale.exe")) {
        if (Test-Path $p) { $ts = Get-Item $p; break }
    }
}
if (-not $ts) {
    Write-Host "ERROR: tailscale CLI not found. Install Tailscale first." -ForegroundColor Red
    exit 1
}

$ipv4 = (& $ts.Source "ip" "-4" 2>$null) |
    Where-Object { $_ -match "^100\.\d{1,3}\.\d{1,3}\.\d{1,3}$" } |
    Select-Object -First 1
if (-not $ipv4) {
    Write-Host "ERROR: no Tailscale IPv4 (100.x) found. Is Tailscale running and logged in?" -ForegroundColor Red
    Write-Host "Check with: tailscale status"
    exit 1
}
Write-Host "Tailscale IP: $ipv4"

# --- 3. crush server health --------------------------------------------------
try {
    $r = Invoke-WebRequest -UseBasicParsing -TimeoutSec 3 "$CrushURL/v1/health"
    if ($r.StatusCode -ne 200) { throw "status $($r.StatusCode)" }
} catch {
    Write-Host "ERROR: crush server not reachable at $CrushURL/v1/health." -ForegroundColor Red
    Write-Host 'Start it first:  crush server -H tcp://127.0.0.1:18730'
    exit 1
}
Write-Host "crush server OK: $CrushURL"

# --- 4. launch crush-web -----------------------------------------------------
$bindAddr = "${ipv4}:${Port}"
$outLog = Join-Path $logDir "crush-web.out.log"
$errLog = Join-Path $logDir "crush-web.err.log"
New-Item -ItemType Directory -Force -Path $logDir | Out-Null

if (Get-Process -Name "crush-web" -ErrorAction SilentlyContinue) {
    Write-Host "WARNING: a crush-web process is already running; starting another one may fail on port $Port." -ForegroundColor Yellow
}

Write-Host "Launching: $exe --bind $bindAddr --crush-url $CrushURL"
Write-Host "Logs: $outLog / $errLog"
Start-Process -FilePath $exe `
    -ArgumentList @("--bind", $bindAddr, "--crush-url", $CrushURL) `
    -RedirectStandardOutput $outLog `
    -RedirectStandardError $errLog `
    -WindowStyle Hidden

# --- 5. wait until the port answers (200 means the server is up) -------------
$ready = $false
for ($i = 0; $i -lt 20; $i++) {
    Start-Sleep -Milliseconds 500
    try {
        $resp = Invoke-WebRequest -UseBasicParsing -TimeoutSec 2 "http://${bindAddr}/healthz"
        if ($resp.StatusCode -eq 200) { $ready = $true; break }
    } catch {
        # Connection refused -> still starting.
    }
}
if (-not $ready) {
    Write-Host "ERROR: crush-web did not answer on $bindAddr within 10s. Check $errLog." -ForegroundColor Red
    exit 1
}

# --- 6. print access info -----------------------------------------------------
Write-Host ""
Write-Host "crush-web is UP on the tailnet:" -ForegroundColor Green
Write-Host "  URL:     http://${bindAddr}"
Write-Host ""
Write-Host "No auth. Open the URL in the phone browser and start chatting."
