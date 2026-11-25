@echo off
rem A.R.C.A.N.E. - one-file launcher for Windows.
rem
rem Double-click this file (or run it from a terminal). On first run it:
rem   1. builds artex.exe from this source tree if it is not already next to this file
rem      (needs Go and Node.js; skipped when artex.exe is present),
rem   2. downloads a portable PostgreSQL into .arcane\pgsql and creates a private database
rem      (skipped when ARTEX_PG_DSN is already set, so you can use your own PostgreSQL),
rem   3. starts the console and opens http://127.0.0.1:2705 in your browser.
rem Closing the window (or Ctrl+C) stops A.R.C.A.N.E. and the bundled database.
rem Extra arguments are passed to artex.exe, e.g. run-arcane-windows.bat -addr 127.0.0.1:9000
rem
rem The PowerShell program below the ::PSBEGIN line is read and run by the line that follows.
setlocal
set "ARCANE_SELF=%~f0"
set "ARCANE_ARGS=%*"
title A.R.C.A.N.E.
powershell -NoProfile -ExecutionPolicy Bypass -Command "$s=[IO.File]::ReadAllText($env:ARCANE_SELF); Invoke-Expression $s.Substring($s.IndexOf(\"`n::PSBEGIN\")+10)"
set "RC=%ERRORLEVEL%"
if not "%RC%"=="0" pause
exit /b %RC%
::PSBEGIN
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

$Root     = Split-Path -Parent $env:ARCANE_SELF
$Work     = Join-Path $Root '.arcane'
$PgHome   = Join-Path $Work 'pgsql'
$PgData   = Join-Path $Work 'pgdata'
$PgPort   = 54329
$PgUrl    = 'https://get.enterprisedb.com/postgresql/postgresql-16.4-1-windows-x64-binaries.zip'
$Exe      = Join-Path $Root 'artex.exe'
$Url      = 'http://127.0.0.1:2705'
$pgStarted = $false

function Info($m) { Write-Host "[*] $m" -ForegroundColor Cyan }
function Ok($m)   { Write-Host "[+] $m" -ForegroundColor Green }
function Die($m)  { Write-Host "[x] $m" -ForegroundColor Red; exit 1 }
function Has($c)  { [bool](Get-Command $c -ErrorAction SilentlyContinue) }

New-Item -ItemType Directory -Force -Path $Work | Out-Null
Set-Location $Root

# ---- 1. application binary -------------------------------------------------
if (-not (Test-Path $Exe)) {
  Info 'artex.exe not found; building it from source'
  if (-not (Has 'go'))  { Die 'Go is required to build. Install it with: winget install GoLang.Go  (or put a prebuilt artex.exe next to this file)' }
  if (-not (Has 'npm')) { Die 'Node.js is required to build the web UI. Install it with: winget install OpenJS.NodeJS.LTS' }
  Push-Location (Join-Path $Root 'web')
  try {
    if (-not (Test-Path 'node_modules')) { Info 'Installing web dependencies'; npm ci; if ($LASTEXITCODE) { Die 'npm ci failed' } }
    Info 'Building the web UI'
    npm run build:static; if ($LASTEXITCODE) { Die 'web build failed' }
  } finally { Pop-Location }
  $dist = Join-Path $Root 'server\webui\dist'
  if (Test-Path $dist) { Remove-Item -Recurse -Force $dist }
  New-Item -ItemType Directory -Force -Path $dist | Out-Null
  Copy-Item -Recurse -Force (Join-Path $Root 'web\out\*') $dist
  Info 'Compiling artex.exe'
  go build -tags embedui -trimpath -ldflags '-s -w' -o $Exe ./cmd/artex
  if ($LASTEXITCODE) { Die 'go build failed' }
  Ok 'Built artex.exe'
}

# ---- 2. database -----------------------------------------------------------
if (-not $env:ARTEX_PG_DSN) {
  $pgctl = Join-Path $PgHome 'bin\pg_ctl.exe'
  if (-not (Test-Path $pgctl)) {
    Info 'Downloading portable PostgreSQL (one time, about 300 MB)'
    $zip = Join-Path $Work 'pgsql.zip'
    Invoke-WebRequest -Uri $PgUrl -OutFile $zip -UseBasicParsing
    Info 'Extracting PostgreSQL'
    Expand-Archive -Path $zip -DestinationPath $Work -Force
    Remove-Item $zip -Force
    if (-not (Test-Path $pgctl)) { Die 'PostgreSQL download did not contain pgsql\bin\pg_ctl.exe' }
  }
  $pwFile = Join-Path $Work 'pg.password'
  if (-not (Test-Path $pwFile)) {
    $bytes = New-Object byte[] 24
    [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($bytes)
    [IO.File]::WriteAllText($pwFile, ([Convert]::ToBase64String($bytes) -replace '[^A-Za-z0-9]', 'x'))
  }
  $pw = ([IO.File]::ReadAllText($pwFile)).Trim()
  $env:PGPASSWORD = $pw
  if (-not (Test-Path (Join-Path $PgData 'PG_VERSION'))) {
    Info 'Initialising the database cluster'
    & (Join-Path $PgHome 'bin\initdb.exe') -D $PgData -U arcane -A scram-sha-256 -E UTF8 --pwfile=$pwFile | Out-Null
    if ($LASTEXITCODE) { Die 'initdb failed' }
  }
  Info "Starting PostgreSQL on 127.0.0.1:$PgPort"
  # Not piped: `pg_ctl start | Out-Null` hangs because the server inherits the pipe.
  $psi = New-Object Diagnostics.ProcessStartInfo
  $psi.FileName = $pgctl
  $psi.Arguments = "-D `"$PgData`" -o `"-p $PgPort -c listen_addresses=127.0.0.1`" -l `"$(Join-Path $Work 'postgres.log')`" -w start"
  $psi.UseShellExecute = $true
  $psi.WindowStyle = 'Hidden'
  $pgProc = [Diagnostics.Process]::Start($psi); $pgProc.WaitForExit()
  if ($pgProc.ExitCode) { Die "PostgreSQL did not start; see $Work\postgres.log" }
  $pgStarted = $true
  $psql = Join-Path $PgHome 'bin\psql.exe'
  $has = & $psql -h 127.0.0.1 -p $PgPort -U arcane -d postgres -tAc "SELECT 1 FROM pg_database WHERE datname='arcane'"
  if ("$has".Trim() -ne '1') {
    & (Join-Path $PgHome 'bin\createdb.exe') -h 127.0.0.1 -p $PgPort -U arcane arcane
    if ($LASTEXITCODE) { Die 'could not create the database' }
  }
  $env:ARTEX_PG_DSN = "postgres://arcane:$pw@127.0.0.1:$PgPort/arcane?sslmode=disable"
}

# ---- 3. run ---------------------------------------------------------------
$extra = @()
if ($env:ARCANE_ARGS) { $extra = $env:ARCANE_ARGS -split ' ' | Where-Object { $_ } }
Ok "A.R.C.A.N.E. is starting at $Url (Ctrl+C to stop)"
Start-Job { Start-Sleep -Seconds 4; Start-Process $using:Url } | Out-Null
$delay = 1
try {
  while ($true) {
    & $Exe @extra
    $code = $LASTEXITCODE
    if ($code -eq 0) { break }
    if ($code -eq 75) { Info 'Restart requested (applying update)'; $delay = 1; continue }
    Write-Host "[!] artex.exe exited with code $code; restarting in ${delay}s" -ForegroundColor Yellow
    Start-Sleep -Seconds $delay
    $delay = [Math]::Min($delay * 2, 60)
  }
} finally {
  if ($pgStarted) {
    Info 'Stopping PostgreSQL'
    & (Join-Path $PgHome 'bin\pg_ctl.exe') -D $PgData -m fast stop | Out-Null
  }
}
