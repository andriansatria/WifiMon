<#
Builds WifiMon and (re)deploys it to a separate release folder that runs as two
Windows services (WinSW): wifimon-web and wifimon-agent.

  powershell -ExecutionPolicy Bypass -File deploy\windows\deploy.ps1 -WinSW C:\path\WinSW-x64.exe   # first install
  powershell -ExecutionPolicy Bypass -File deploy\windows\deploy.ps1                                  # update

Run from an elevated PowerShell. The release folder must already contain a production
.env (APP_ENV=production, APP_DEBUG=false, DATABASE_URL, APP_KEY, ROUTER_CREDENTIALS_FILE...).
The script never touches the modem and never changes WIFIMON_ROUTER_WRITE.
#>
param(
    [string]$Target = "$env:USERPROFILE\wifimon-app",
    [string]$WinSW = ""
)
$ErrorActionPreference = 'Stop'
$repo = (Resolve-Path "$PSScriptRoot\..\..").Path
$services = 'wifimon-web', 'wifimon-agent'

if (-not (Test-Path "$Target\.env")) { throw "Missing $Target\.env - create the production .env first." }

Push-Location $repo
try {
    $node = 'C:\Program Files\nodejs'
    if (Test-Path $node) { $env:Path = "$node;$env:Path" }
    npm run build
    if ($LASTEXITCODE) { throw 'npm run build failed' }
    go build -trimpath -o "$Target\wifimon.next.exe" .
    if ($LASTEXITCODE) { throw 'go build failed' }
} finally { Pop-Location }

New-Item -ItemType Directory -Force "$Target\storage\logs", "$Target\public" | Out-Null

$installed = @($services | Where-Object { Get-Service $_ -ErrorAction SilentlyContinue })
foreach ($s in $installed) { Stop-Service $s -ErrorAction SilentlyContinue }

Move-Item -Force "$Target\wifimon.next.exe" "$Target\wifimon.exe"
robocopy "$repo\public" "$Target\public" /MIR /NFL /NDL /NJH /NJS /NP | Out-Null
if ($LASTEXITCODE -ge 8) { throw 'copying public/ failed' }

& "$Target\wifimon.exe" migrate --force
if ($LASTEXITCODE) { throw 'migrate failed' }

foreach ($s in $services) {
    Copy-Item -Force "$PSScriptRoot\$s.xml" "$Target\$s.xml"
    if (-not (Get-Service $s -ErrorAction SilentlyContinue)) {
        if (-not $WinSW) { throw "Service $s is not installed; pass -WinSW <path to WinSW-x64.exe>." }
        Copy-Item -Force $WinSW "$Target\$s.exe"
        & "$Target\$s.exe" install
        if ($LASTEXITCODE) { throw "installing $s failed" }
    }
    Start-Service $s
}

Get-Service $services | Format-Table Name, Status, StartType -AutoSize
