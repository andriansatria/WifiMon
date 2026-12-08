<#
Daily WifiMon database backup: pg_dump (custom format) into $BackupDir, keeping $KeepDays days.
Connection settings come from a PG*-style env file (PGHOST, PGPORT, PGUSER, PGPASSWORD, PGDATABASE)
that stays outside the repository.
#>
param(
    [string]$EnvFile = "$env:USERPROFILE\wifimon-secrets\postgres.env",
    [string]$BackupDir = "$env:USERPROFILE\wifimon-backups",
    [string]$PgBin = 'C:\Program Files\PostgreSQL\18\bin',
    [int]$KeepDays = 14
)
$ErrorActionPreference = 'Stop'

foreach ($line in Get-Content $EnvFile) {
    $key, $value = $line.Trim() -split '=', 2
    if ($key -match '^PG[A-Z]+$' -and $value) { Set-Item "env:$key" $value.Trim('"') }
}

New-Item -ItemType Directory -Force $BackupDir | Out-Null
$file = Join-Path $BackupDir ("wifimon-{0:yyyyMMdd-HHmm}.dump" -f (Get-Date))
& "$PgBin\pg_dump.exe" --format=custom --no-owner --file $file
if ($LASTEXITCODE) { Remove-Item $file -ErrorAction SilentlyContinue; throw "pg_dump failed ($LASTEXITCODE)" }

Get-ChildItem $BackupDir -Filter 'wifimon-*.dump' |
    Where-Object LastWriteTime -lt (Get-Date).AddDays(-$KeepDays) |
    Remove-Item

Get-Item $file | Select-Object Name, Length
