@echo off
rem A.R.C.A.N.E. - run the whole application with one command on Windows.
rem
rem   start-arcane.bat        fast mode (default): optimized UI built once and served by the
rem                           backend itself -> http://127.0.0.1:2705
rem   start-arcane.bat dev    development mode: Next.js dev server with hot reload
rem                           -> http://127.0.0.1:5173 (/api forwarded to :2705); slower pages
rem
rem It provisions a portable PostgreSQL in .arcane\ on first run (about 300 MB, one time) and
rem starts it (skipped when ARTEX_PG_DSN is already set), installs web dependencies if needed,
rem builds what changed since the last run, starts everything and opens your browser.
rem In fast mode the UI is rebuilt only when files under web\ changed (about a minute).
rem Ctrl+C (or closing the window) stops the app and the bundled database.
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

$Root        = Split-Path -Parent $env:ARCANE_SELF
$Work        = Join-Path $Root '.arcane'
$PgHome      = Join-Path $Work 'pgsql'
$PgData      = Join-Path $Work 'pgdata'
$PgPort      = 54329
$PgUrl       = 'https://get.enterprisedb.com/postgresql/postgresql-16.4-1-windows-x64-binaries.zip'
$BackendPort = 2705
$ProxyPort   = 8788
$WebPort     = 5173
$DevMode     = " $env:ARCANE_ARGS " -match '\s-{0,2}dev\s'
if ($DevMode) {
  $BackendExe = Join-Path $Work 'artex-dev.exe'
  $Url        = "http://127.0.0.1:$WebPort"
} else {
  $BackendExe = Join-Path $Work 'artex.exe'
  $Url        = "http://127.0.0.1:$BackendPort"
}
$WebDir      = Join-Path $Root 'web'
$DistDir     = Join-Path $Root 'server\webui\dist'
$UiStamp     = Join-Path $Work 'ui-build.stamp'

$pgStarted = $false
$procs     = @()

function Info($m) { Write-Host "[*] $m" -ForegroundColor Cyan }
function Ok($m)   { Write-Host "[+] $m" -ForegroundColor Green }
function Warn($m) { Write-Host "[!] $m" -ForegroundColor Yellow }
function Die($m)  { Write-Host "[x] $m" -ForegroundColor Red; exit 1 }
function Has($c)  { [bool](Get-Command $c -ErrorAction SilentlyContinue) }

function Get-PortOwner($port) {
  $c = Get-NetTCPConnection -State Listen -LocalPort $port -ErrorAction SilentlyContinue | Select-Object -First 1
  if (-not $c) { return $null }
  $p = Get-Process -Id $c.OwningProcess -ErrorAction SilentlyContinue
  if ($p) { return "$($p.ProcessName) (PID $($p.Id))" }
  return "PID $($c.OwningProcess)"
}

function Wait-Port($port, $seconds, $proc) {
  $deadline = (Get-Date).AddSeconds($seconds)
  while ((Get-Date) -lt $deadline) {
    if (Get-NetTCPConnection -State Listen -LocalPort $port -ErrorAction SilentlyContinue) { return $true }
    if ($proc -and $proc.HasExited) { return $false }
    Start-Sleep -Milliseconds 500
  }
  return $false
}

# Runs pg_ctl without wiring its output to a PowerShell pipe. `pg_ctl start | Out-Null`
# hangs forever: the postgres server it spawns inherits the pipe, so the pipe never closes.
function Invoke-PgCtl([string[]]$PgArgs) {
  $psi = New-Object Diagnostics.ProcessStartInfo
  $psi.FileName = Join-Path $PgHome 'bin\pg_ctl.exe'
  $psi.Arguments = ($PgArgs | ForEach-Object { if ($_ -match '\s') { '"' + $_ + '"' } else { $_ } }) -join ' '
  $psi.UseShellExecute = $true
  $psi.WindowStyle = 'Hidden'
  $p = [Diagnostics.Process]::Start($psi)
  $p.WaitForExit()
  return $p.ExitCode
}

function Stop-Tree($proc) {
  if ($proc -and -not $proc.HasExited) { & taskkill.exe /T /F /PID $proc.Id 2>&1 | Out-Null }
}

New-Item -ItemType Directory -Force -Path $Work | Out-Null
Set-Location $Root

# ---- 0. prerequisites and free ports ----------------------------------------
if (-not (Has 'go'))  { Die 'Go is required. Install it with: winget install GoLang.Go' }
if (-not (Has 'npm')) { Die 'Node.js is required. Install it with: winget install OpenJS.NodeJS.LTS' }
$needPorts = @($BackendPort, $ProxyPort); if ($DevMode) { $needPorts += $WebPort }
foreach ($port in $needPorts) {
  $owner = Get-PortOwner $port
  if ($owner) { Die "Port $port is already in use by $owner. Stop it (e.g. an earlier 'npm run dev' or backend) and run this again." }
}

try {
  # ---- 1. database ------------------------------------------------------------
  if ($env:ARTEX_PG_DSN) {
    Info 'Using the database from ARTEX_PG_DSN'
  } else {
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
    $pgOwner = Get-PortOwner $PgPort
    if ($pgOwner) {
      Info "PostgreSQL already running on 127.0.0.1:$PgPort ($pgOwner); reusing it"
    } else {
      Info "Starting PostgreSQL on 127.0.0.1:$PgPort"
      $rc = Invoke-PgCtl @('-D', $PgData, '-o', "-p $PgPort -c listen_addresses=127.0.0.1", '-l', (Join-Path $Work 'postgres.log'), '-w', 'start')
      if ($rc) { Die "PostgreSQL did not start; see $Work\postgres.log" }
      $pgStarted = $true
    }
    $psql = Join-Path $PgHome 'bin\psql.exe'
    $has = & $psql -h 127.0.0.1 -p $PgPort -U arcane -d postgres -tAc "SELECT 1 FROM pg_database WHERE datname='arcane'"
    if ("$has".Trim() -ne '1') {
      & (Join-Path $PgHome 'bin\createdb.exe') -h 127.0.0.1 -p $PgPort -U arcane arcane
      if ($LASTEXITCODE) { Die 'could not create the database' }
    }
    $env:ARTEX_PG_DSN = "postgres://arcane:$pw@127.0.0.1:$PgPort/arcane?sslmode=disable"
    Ok 'Database ready'
  }

  # ---- 2. web dependencies -----------------------------------------------------
  if (-not (Test-Path (Join-Path $WebDir 'node_modules'))) {
    Info 'Installing web dependencies (npm ci)'
    Push-Location $WebDir
    try { npm ci; if ($LASTEXITCODE) { Die 'npm ci failed' } } finally { Pop-Location }
  }

  # ---- 3. optimized UI (fast mode): rebuild only when web\ changed --------------
  if (-not $DevMode) {
    $stale = -not (Test-Path $UiStamp) -or -not (Test-Path (Join-Path $DistDir 'index.html'))
    if (-not $stale) {
      $built = (Get-Item $UiStamp).LastWriteTimeUtc
      # Look only at the sources: never descend into node_modules / build output.
      $newer = Get-ChildItem -Path $WebDir -Force -ErrorAction SilentlyContinue |
        Where-Object { $_.Name -notin @('node_modules', '.next', 'out') } |
        ForEach-Object { if ($_.PSIsContainer) { Get-ChildItem -Path $_.FullName -Recurse -File -Force -ErrorAction SilentlyContinue } else { $_ } } |
        Where-Object { $_.LastWriteTimeUtc -gt $built } |
        Select-Object -First 1
      $stale = [bool]$newer
    }
    if ($stale) {
      Info 'Building the optimized UI (only when web\ changed; about a minute)'
      Push-Location $WebDir
      try { npm run build:static; if ($LASTEXITCODE) { Die 'UI build failed; see the log above.' } } finally { Pop-Location }
      if (Test-Path $DistDir) { Remove-Item -Recurse -Force $DistDir }
      New-Item -ItemType Directory -Force -Path $DistDir | Out-Null
      Copy-Item -Recurse -Force (Join-Path $WebDir 'out\*') $DistDir
      [IO.File]::WriteAllText($UiStamp, (Get-Date).ToString('o'))
      Ok 'UI built'
    } else {
      Info 'UI unchanged since the last build; reusing it'
    }
  }

  # ---- 4. backend ---------------------------------------------------------------
  Info 'Building the backend'
  if ($DevMode) { go build -o $BackendExe ./cmd/artex }
  else          { go build -tags embedui -trimpath -o $BackendExe ./cmd/artex }
  if ($LASTEXITCODE) { Die 'go build failed. If it could not download (e.g. "lookup proxy.golang.org: no such host"), check your network/DNS or set a reachable mirror first, e.g.  $env:GOPROXY = "https://goproxy.io,direct"' }
  $backendArgs = @('-addr', "127.0.0.1:$BackendPort", '-proxy', "127.0.0.1:$ProxyPort")
  Info "Starting the backend on 127.0.0.1:$BackendPort (traffic proxy 127.0.0.1:$ProxyPort)"
  $backend = Start-Process -FilePath $BackendExe -WorkingDirectory $Root -NoNewWindow -PassThru -ArgumentList $backendArgs
  $null = $backend.Handle  # keeps ExitCode readable after exit
  $procs += $backend
  if (-not (Wait-Port $BackendPort 60 $backend)) { Die 'The backend did not come up; see the log above.' }
  Ok 'Backend ready'

  # ---- 5. frontend dev server (dev mode only) -------------------------------------
  $frontend = $null
  if ($DevMode) {
    Info "Starting the frontend dev server on 127.0.0.1:$WebPort"
    $env:AUTOPENTEST_API = "http://127.0.0.1:$BackendPort"
    $frontend = Start-Process -FilePath 'cmd.exe' -WorkingDirectory $WebDir -NoNewWindow -PassThru `
      -ArgumentList '/c', 'npm', 'run', 'dev', '--', '--port', "$WebPort"
    $null = $frontend.Handle
    $procs += $frontend
    if (-not (Wait-Port $WebPort 120 $frontend)) { Die 'The frontend dev server did not come up; see the log above.' }
  }

  $mode = if ($DevMode) { 'dev mode, hot reload' } else { 'fast mode' }
  Ok "A.R.C.A.N.E. is running at $Url  ($mode; backend :$BackendPort, proxy :$ProxyPort). Press Ctrl+C to stop."
  Start-Process $Url

  # ---- 6. supervise -----------------------------------------------------------------
  while ($true) {
    if ($backend.HasExited) {
      if ($backend.ExitCode -eq 75) {   # the in-app updater asks for a restart with exit code 75
        Info 'Restart requested; restarting the backend'
        $backend = Start-Process -FilePath $BackendExe -WorkingDirectory $Root -NoNewWindow -PassThru -ArgumentList $backendArgs
        $null = $backend.Handle  # keeps ExitCode readable after exit
        $procs += $backend
        continue
      }
      Warn "The backend exited (code $($backend.ExitCode)); shutting down."; break
    }
    if ($frontend -and $frontend.HasExited) { Warn "The frontend exited (code $($frontend.ExitCode)); shutting down."; break }
    Start-Sleep -Seconds 1
  }
} finally {
  Info 'Stopping'
  foreach ($p in $procs) { Stop-Tree $p }
  if ($pgStarted) {
    Info 'Stopping PostgreSQL'
    [void](Invoke-PgCtl @('-D', $PgData, '-m', 'fast', 'stop'))
  }
}
