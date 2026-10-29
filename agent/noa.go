package agent

import (
	"log"
	"path/filepath"

	"github.com/Autumn-27/norma/agentcore"
	"github.com/Autumn-27/norma/noaadapter"
)

// noaWarn returns a diagnostics sink tagging non-fatal noa messages with the
// session, routed through the package logger (agents have no per-instance one).
func noaWarn(session string) func(string) {
	return func(msg string) { log.Printf("[noa] %s: %s", session, msg) }
}

// noa is the "model-driven context compression" mechanism introduced in norma v0.4.0, offered as a platform experimental feature that users toggle in
// system settings. It is mutually exclusive with the built-in compaction: noaadapter.Enable is the only entry point, attaching in one go
// the context takeover (Compactor), the Compress tool, and the three resident prompt sections; not calling Enable means it's off
// (built-in compaction works as usual). The switch is resolved by the noaEnabledFn injected into each agent, read once per run,
// so toggling only affects runs started afterwards, with no need to rebuild the agent.

// enableNoa wires noa into opts when the resolver reports it's on. archiveRoot is the persistent base directory for compressed originals
// (taken from the global workDir; all agents land under <workDir>/noa, not scattered across task/intent directories), and sessionID
// names the archive subdirectory beneath it (globally unique, so no conflicts within the same base directory).
//
// noa is an experimental feature: a failure to wire it in must not interrupt real tasks. On error it reports via onWarn and falls back to built-in compression.
// On successful enable, opts.Compaction is cleared, to avoid agentcore warning about "two context managers set at once".
func enableNoa(opts *agentcore.Options, enabled func() bool, archiveRoot, sessionID string, onWarn func(string)) {
	if enabled == nil || !enabled() {
		return
	}
	if opts.OnWarn == nil {
		opts.OnWarn = onWarn
	}
	if err := noaadapter.Enable(opts, noaadapter.Options{
		ArchiveBaseDir: filepath.Join(archiveRoot, "noa"),
		SessionID:      sessionID,
		OnWarn:         onWarn,
	}); err != nil {
		if onWarn != nil {
			onWarn("noa compression failed to enable, falling back to built-in compression: " + err.Error())
		}
		return
	}
	// Compactor overrides Compaction, but agentcore warns every time when both are present; clear it explicitly.
	opts.Compaction = nil
}
