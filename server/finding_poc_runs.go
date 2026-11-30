package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Autumn-27/artex/db"
)

const maxPoCOutput = 32 << 10

func (s *Server) pocFinding(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id := int64(atoiDefault(r.PathValue("id"), 0))
	if id <= 0 {
		writeErr(w, 400, "bad finding id")
		return 0, false
	}
	finding, err := s.m.pg.GetFinding(id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return 0, false
	}
	if finding == nil {
		writeErr(w, 404, "finding not found")
		return 0, false
	}
	if contextTaskID := strings.TrimSpace(r.URL.Query().Get("context_task")); contextTaskID != "" {
		task := s.m.ResolveTask(contextTaskID)
		if task == nil {
			writeErr(w, 404, "context task not found")
			return 0, false
		}
		_, inherited, allowed := findingProvenanceInTask(task, finding.TaskID)
		if !allowed {
			writeErr(w, 404, "finding not available in task context")
			return 0, false
		}
		if inherited && r.Method != http.MethodGet {
			writeErr(w, 403, "inherited finding is read-only")
			return 0, false
		}
	}
	return id, true
}

func (s *Server) findingPoCRuns(w http.ResponseWriter, r *http.Request) {
	id, ok := s.pocFinding(w, r)
	if !ok {
		return
	}
	if r.Method == http.MethodGet {
		runs, err := s.m.pg.ListFindingPoCRuns(r.Context(), id)
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, runs)
		return
	}
	if runtime.GOOS != "linux" {
		writeErr(w, 501, "PoC validation requires the Linux runtime")
		return
	}
	var input struct {
		ArtifactPath string `json:"artifact_path"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := decode(r, &input); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	input.ArtifactPath = strings.TrimSpace(input.ArtifactPath)
	artifact := ""
	var err error
	if input.ArtifactPath != "" {
		path, ok := s.wsResolve(input.ArtifactPath)
		if !ok {
			writeErr(w, 400, "invalid artifact path")
			return
		}
		artifact, err = filepath.EvalSymlinks(path)
		if err != nil {
			writeErr(w, 404, "artifact not found")
			return
		}
		base, err := filepath.EvalSymlinks(s.m.dir)
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		rel, err := filepath.Rel(base, artifact)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			writeErr(w, 400, "artifact must stay inside the workspace")
			return
		}
		info, err := os.Stat(artifact)
		if err != nil || !(info.IsDir() || info.Mode().IsRegular()) {
			writeErr(w, 400, "artifact must be a file or directory")
			return
		}
	}
	draft, err := s.m.pg.GetFindingExploit(r.Context(), id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if draft == nil || strings.TrimSpace(draft.Script) == "" {
		writeErr(w, 400, "save a PoC script first")
		return
	}
	var cmdName, extension string
	switch strings.ToLower(strings.TrimSpace(draft.Language)) {
	case "python", "python3":
		cmdName = "/usr/bin/python3"
		extension = ".py"
	case "shell", "sh", "bash":
		cmdName = "/bin/sh"
		extension = ".sh"
	default:
		writeErr(w, 400, "validation supports Python or shell drafts")
		return
	}
	bwrap, err := exec.LookPath("bwrap")
	if err != nil {
		writeErr(w, 501, "bubblewrap is unavailable")
		return
	}
	prlimit, err := exec.LookPath("prlimit")
	if err != nil {
		writeErr(w, 501, "resource limits are unavailable")
		return
	}
	dir, err := os.MkdirTemp("", "artex-poc-")
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer os.RemoveAll(dir)
	script := filepath.Join(dir, "poc"+extension)
	if err := os.WriteFile(script, []byte(draft.Script), 0600); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	// The test process has no network access and sees only system executables and its own script.
	args := []string{"--unshare-all", "--new-session", "--die-with-parent", "--clearenv", "--setenv", "PATH", "/usr/bin:/bin", "--ro-bind", "/usr", "/usr", "--ro-bind", "/bin", "/bin", "--ro-bind", "/lib", "/lib"}
	if _, err := os.Stat("/lib64"); err == nil {
		args = append(args, "--ro-bind", "/lib64", "/lib64")
	}
	if artifact != "" {
		args = append(args, "--dir", "/artifact", "--ro-bind", artifact, "/artifact/input")
	}
	args = append(args, "--proc", "/proc", "--dev", "/dev", "--tmpfs", "/tmp", "--dir", "/work", "--ro-bind", script, "/work/poc"+extension, "--chdir", "/work", "--", cmdName, "/work/poc"+extension)
	limitedArgs := append([]string{"--as=536870912", "--cpu=10", "--nproc=64", "--nofile=128", "--", bwrap}, args...)
	command := exec.CommandContext(ctx, prlimit, limitedArgs...)
	var stdout, stderr cappedBuffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err = command.Run()
	code := 0
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
		} else {
			code = -1
		}
	}
	run := &db.FindingPoCRun{FindingID: id, DraftVersion: draft.Version, ArtifactPath: input.ArtifactPath, ScriptSnapshot: draft.Script, ScriptSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(draft.Script))), Language: draft.Language, ExitCode: code, TimedOut: ctx.Err() == context.DeadlineExceeded, Stdout: stdout.String(), Stderr: stderr.String()}
	if err := s.m.pg.AddFindingPoCRun(r.Context(), run); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, run)
}

type cappedBuffer struct{ bytes.Buffer }

func (b *cappedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	if b.Len() < maxPoCOutput {
		remain := maxPoCOutput - b.Len()
		if len(p) > remain {
			p = p[:remain]
		}
		_, _ = b.Buffer.Write(p)
	}
	return n, nil
}

func (s *Server) findingPoCVerdict(w http.ResponseWriter, r *http.Request) {
	id, ok := s.pocFinding(w, r)
	if !ok {
		return
	}
	runID := int64(atoiDefault(r.PathValue("runID"), 0))
	if runID <= 0 {
		writeErr(w, 400, "bad run id")
		return
	}
	var body struct {
		Verdict string `json:"verdict"`
	}
	if err := decode(r, &body); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if body.Verdict != "unconfirmed" && body.Verdict != "confirmed" && body.Verdict != "rejected" {
		writeErr(w, 400, "invalid verdict")
		return
	}
	changed, err := s.m.pg.SetFindingPoCRunVerdict(r.Context(), id, runID, body.Verdict)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if !changed {
		writeErr(w, 404, "run not found")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}
