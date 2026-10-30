@echo off
rem Switch the console to UTF-8, otherwise non-ASCII text in this file would be garbled in GBK terminals.
chcp 65001 >nul 2>&1
rem ARTEX supervisor start script (Windows)
rem
rem Usage:
rem   start.bat                  run in the foreground (Ctrl-C to stop)
rem   start.bat -addr :9000      extra arguments are passed through to artex as-is
rem
rem It does just one thing: keep artex.exe running, and when the process exits decide from the exit code whether to start it again.
rem
rem   0      stopped normally by the user -> leave the loop
rem   75     the program asked for a restart -> run again at once (clicked "one-click update" or "rollback" on the page)
rem   other  crash                        -> run again after backoff (1->2->4… up to 60 seconds)
rem
rem Download, SHA256 verification and swapping are not done here; artex does all of it itself at startup
rem (the selfupdate package). The script is kept dumb; see the notes at the top of start.sh.

setlocal enabledelayedexpansion
cd /d "%~dp0"

set "BIN=artex.exe"
if not exist "%BIN%" (
	echo [artex] executable %BIN% not found 1>&2
	exit /b 1
)

set "RESTART_CODE=75"
set "MAX_DELAY=60"
set /a delay=1

:loop
"%BIN%" %*
set "code=!ERRORLEVEL!"

if "!code!"=="0" (
	echo [artex] exited normally
	exit /b 0
)

if "!code!"=="%RESTART_CODE%" (
	rem Update/rollback is ready: after the rerun artex completes the swap at startup.
	echo [artex] restart requested (applying the new version)…
	set /a delay=1
	goto loop
)

echo [artex] exited abnormally ^(code=!code!^), restarting in !delay!s 1>&2
rem timeout fails in a redirected console, so ping is used as a fallback (a delay of N seconds needs N+1 pings).
set /a pings=!delay!+1
ping -n !pings! 127.0.0.1 >nul 2>&1
set /a delay=!delay!*2
if !delay! gtr %MAX_DELAY% set /a delay=%MAX_DELAY%
goto loop
