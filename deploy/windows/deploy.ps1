<#
Builds WifiMon and (re)deploys it to a separate release folder that runs as two
Windows services (WinSW): wifimon-web and wifimon-agent.

  powershell -ExecutionPolicy Bypass -File deploy\windows\deploy.ps1 -WinSW C:\path\WinSW-x64.exe   # first install
  powershell -ExecutionPolicy Bypass -File deploy\windows\deploy.ps1                                  # update

Run from an elevated PowerShell. The release folder must already contain a production
.env (APP_ENV=production, APP_DEBUG=false, DATABASE_URL, APP_KEY, ROUTER_CREDENTIALS_FILE...).
The script never touches the modem and never changes WIFIMON_ROUTER_WRITE.

Before building, govulncheck checks the Go dependencies against the Go vulnerability
database and stops the deploy if a reachable vulnerability is found. It needs internet
access; -SkipVulnCheck skips it (e.g. offline), which is printed as a warning.
Install once: go install golang.org/x/vuln/cmd/govulncheck@latest
#>
param(
    [string]$Target = "$env:USERPROFILE\wifimon-app",
    [string]$WinSW = "",
    [switch]$SkipVulnCheck
)
$ErrorActionPreference = 'Stop'
$repo = (Resolve-Path "$PSScriptRoot\..\..").Path
$services = 'wifimon-web', 'wifimon-agent'

if (-not (Test-Path "$Target\.env")) { throw "Missing $Target\.env - create the production .env first." }

Push-Location $repo
try {
    if ($SkipVulnCheck) {
        Write-Warning 'govulncheck skipped (-SkipVulnCheck)'
    } else {
        $govulncheck = (Get-Command govulncheck -ErrorAction SilentlyContinue).Source
        if (-not $govulncheck) { $govulncheck = "$env:USERPROFILE\go\bin\govulncheck.exe" }
        if (-not (Test-Path $govulncheck)) {
            throw 'govulncheck not found. Install: go install golang.org/x/vuln/cmd/govulncheck@latest (or pass -SkipVulnCheck)'
        }
        & $govulncheck ./...
        if ($LASTEXITCODE) { throw 'govulncheck found vulnerable dependencies (or could not run); deploy stopped. Update the module (go get <module>@<fixed version>) and deploy again.' }
    }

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
