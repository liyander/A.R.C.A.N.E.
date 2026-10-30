#!/bin/sh
# ARTEX supervisor start script (Linux / macOS / Docker ENTRYPOINT)
#
# Usage:
#   ./start.sh                       run in the foreground (Ctrl-C to stop)
#   nohup ./start.sh >artex.log 2>&1 &   run in the background, persistently
#   ./start.sh -addr :9000           extra arguments are passed through to artex as-is
#
# It does just one thing: keep artex running, and when the process exits decide from the exit code whether to start it again.
#
#   0      stopped normally by the user  → leave the loop
#   75     the program asked for a restart → run again at once (clicked "one-click update" or "rollback" on the page)
#   other  crash                          → run again after backoff (1→2→4… up to 60 seconds)
#
# Deliberately no download, SHA256 verification or binary swap here: that logic would have to be written twice, for sh and for bat,
# and it is the very step that must not go wrong — once a binary that cannot run is swapped in, this script would faithfully
# keep restarting it and the user would have to rescue the machine by hand. So verification/swapping is all left in Go (the selfupdate package),
# done by artex itself at startup, and the script is kept dumb.
set -u

cd "$(dirname "$0")" || exit 1

BIN=./artex
[ -x "$BIN" ] || { echo "[artex] executable $BIN not found" >&2; exit 1; }

RESTART_CODE=75
MAX_DELAY=60

child=0
stopping=0

# Forward the stop signal to the artex process itself.
#
# This is required under Docker: docker stop only sends SIGTERM to PID 1 (this script),
# not to child processes. Without forwarding, artex never receives the signal and cannot shut down gracefully; after 10 seconds it is killed with SIGKILL,
# and running tasks are cut off halfway.
forward() {
	stopping=1
	if [ "$child" -ne 0 ]; then
		kill -TERM "$child" 2>/dev/null || true
	fi
}
trap forward INT TERM

delay=1
while :; do
	"$BIN" "$@" &
	child=$!

	# A signal interrupts wait and makes it return >128. At that point the child process is actually still shutting down gracefully,
	# so wait must be called once more to get its real exit code.
	wait "$child"
	code=$?
	if [ "$code" -gt 128 ]; then
		wait "$child"
		code=$?
	fi
	child=0

	if [ "$stopping" -eq 1 ]; then
		echo "[artex] stopped"
		exit 0
	fi

	case "$code" in
		0)
			echo "[artex] exited normally"
			exit 0
			;;
		"$RESTART_CODE")
			# Update/rollback is ready: after the rerun artex completes the swap at startup (see selfupdate.Bootstrap).
			echo "[artex] restart requested (applying the new version)…"
			delay=1
			;;
		*)
			echo "[artex] exited abnormally (code=$code), restarting in ${delay}s" >&2
			sleep "$delay"
			delay=$((delay * 2))
			[ "$delay" -gt "$MAX_DELAY" ] && delay=$MAX_DELAY
			;;
	esac
done
