package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/reverse"
	actool "github.com/Autumn-27/norma/tool"
)

// Reverse engineering: static analysis of binaries, libraries and mobile apps
// (ELF, PE, Mach-O, APK, JAR, DEX). Files live in the workspace; uploads from the
// Reverse engineering page go to <data>/reverse/. Nothing is ever executed.

const reverseDir = "reverse"

var reverseBindings = map[string][]string{
	"re_analyze":     {"worker", "mainagent"},
	"re_strings":     {"worker", "mainagent"},
	"re_functions":   {"worker", "mainagent"},
	"re_disassemble": {"worker", "mainagent"},
	"re_hexdump":     {"worker", "mainagent"},
	"re_extract":     {"worker", "mainagent"},
}

func (s *Server) reverseTools() []actool.CoreTool {
	return []actool.CoreTool{s.toolREAnalyze(), s.toolREStrings(), s.toolREFunctions(), s.toolREDisassemble(), s.toolREHexdump(), s.toolREExtract()}
}

func (s *Server) seedReverseTools() {
	for _, t := range s.reverseTools() {
		schema, _ := json.Marshal(t.InputSchema())
		agents, _ := json.Marshal(reverseBindings[t.Name()])
		if err := s.m.pg.SeedTool(t.Name(), t.Description(), schema, agents); err != nil {
			log.Printf("[reverse] seed %s: %v", t.Name(), err)
		}
	}
}

// ── analysis cache ───────────────────────────────────────────────────────────

type reCacheEntry struct {
	mod     time.Time
	size    int64
	data    []byte
	report  *reverse.Report
	strings []reverse.String
	used    time.Time
}

var (
	reCacheMu sync.Mutex
	reCache   = map[string]*reCacheEntry{}
)

// reLoad reads (and caches) a file, its report and its strings.
func reLoad(abs string, wantStrings bool) (*reCacheEntry, error) {
	fi, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf("file not found")
	}
	reCacheMu.Lock()
	e := reCache[abs]
	reCacheMu.Unlock()
	if e == nil || !e.mod.Equal(fi.ModTime()) || e.size != fi.Size() {
		data, err := reverse.ReadFile(abs)
		if err != nil {
			return nil, err
		}
		rep, err := reverse.AnalyzeBytes(abs, data)
		if err != nil {
			return nil, err
		}
		e = &reCacheEntry{mod: fi.ModTime(), size: fi.Size(), data: data, report: rep}
	}
	if wantStrings && e.strings == nil {
		e.strings = reverse.ExtractStrings(e.data, 5, 300000)
	}
	e.used = time.Now()
	reCacheMu.Lock()
	reCache[abs] = e
	if len(reCache) > 6 { // keep memory bounded: drop the least recently used
		var oldest string
		var t time.Time
		for k, v := range reCache {
			if oldest == "" || v.used.Before(t) {
				oldest, t = k, v.used
			}
		}
		delete(reCache, oldest)
	}
	reCacheMu.Unlock()
	return e, nil
}

// reResolve maps a path to an absolute file inside the data directory. Relative
// paths are tried against the calling agent's run directory first, then the
// workspace root.
func (s *Server) reResolve(ctx context.Context, p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return "", fmt.Errorf("path is required")
	}
	base := filepath.Clean(s.m.dir)
	inside := func(abs string) bool {
		abs = filepath.Clean(abs)
		return abs == base || strings.HasPrefix(abs, base+string(os.PathSeparator))
	}
	if filepath.IsAbs(p) {
		if !inside(p) {
			return "", fmt.Errorf("path must be inside the workspace (%s)", base)
		}
		return filepath.Clean(p), nil
	}
	if ri := agent.RunInfoFrom(ctx); ri.TaskID > 0 {
		run := filepath.Join(base, "tasks", strconv.FormatInt(ri.TaskID, 10))
		if ri.IntentID > 0 {
			run = filepath.Join(run, "i"+strconv.FormatInt(ri.IntentID, 10))
		}
		if cand := filepath.Join(run, p); inside(cand) {
			if _, err := os.Stat(cand); err == nil {
				return cand, nil
			}
		}
	}
	abs, ok := s.wsResolve(p)
	if !ok {
		return "", fmt.Errorf("invalid path")
	}
	return abs, nil
}

// ── agent tools ──────────────────────────────────────────────────────────────

func pathParam() map[string]any {
	return strParam("File path: absolute inside the workspace, relative to your working directory, or workspace-relative (e.g. reverse/app.apk)")
}

func (s *Server) toolREAnalyze() actool.CoreTool {
	return roTool("re_analyze",
		"Static reverse-engineering overview of a binary or app, without running it: format (ELF/PE/Mach-O/APK/JAR/DEX), architecture, language and compiler (Go build info, .NET, Rust…), "+
			"hardening (NX/PIE/RELRO/canary or ASLR/DEP/CFG), packing, sections with entropy, imported libraries and functions, exports, and categorized interesting strings (URLs, IPs, secrets, commands, paths, SQL). "+
			"For APKs: package, SDK levels, permissions, debuggable/backup/cleartext flags, exported components and deep links, frameworks (Flutter, React Native, Unity, Xamarin), native libraries and DEX strings. "+
			"Start every reverse-engineering job here, then drill down with re_strings, re_functions and re_disassemble.",
		objSchema(map[string]any{"path": pathParam()}, "path"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Path string `json:"path"`
			}
			_ = json.Unmarshal(in, &a)
			abs, err := s.reResolve(ctx, a.Path)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			e, err := reLoad(abs, false)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			r := *e.report
			// keep the tool output compact
			imps := r.Imports
			if total := countImports(imps); total > 300 {
				r.Imports = trimImports(imps, 300)
			}
			if len(r.Exports) > 200 {
				r.Exports = append(r.Exports[:200:200], fmt.Sprintf("… %d more (use re_functions)", len(e.report.Exports)-200))
			}
			if r.APK != nil {
				apk := *r.APK
				if len(apk.Manifest) > 6000 {
					apk.Manifest = apk.Manifest[:6000] + "\n… (truncated)"
				}
				r.APK = &apk
			}
			if r.Archive != nil {
				ar := *r.Archive
				if len(ar.Members) > 150 {
					ar.Members = ar.Members[:150]
				}
				r.Archive = &ar
			}
			return jsonResult(r)
		})
}

func countImports(imps []reverse.Import) int {
	n := 0
	for _, i := range imps {
		n += len(i.Functions)
	}
	return n
}

func trimImports(imps []reverse.Import, max int) []reverse.Import {
	out := make([]reverse.Import, 0, len(imps))
	left := max
	for _, i := range imps {
		fns := i.Functions
		if len(fns) > left {
			fns = append(fns[:left:left], fmt.Sprintf("… %d more", len(i.Functions)-left))
		}
		left -= min(left, len(i.Functions))
		out = append(out, reverse.Import{Library: i.Library, Functions: fns})
	}
	return out
}

func (s *Server) toolREStrings() actool.CoreTool {
	return roTool("re_strings",
		"Search the printable strings (ASCII and UTF-16) of a file, with their file offsets. Filter by text and/or category: url, ip, email, secret, crypto, command, registry, path, sql, format, debug.",
		objSchema(map[string]any{
			"path":     pathParam(),
			"query":    strParam("Substring to search for (optional)"),
			"category": strParam("Category filter (optional)"),
			"offset":   map[string]any{"type": "integer", "description": "Paging offset"},
			"limit":    map[string]any{"type": "integer", "description": "Max results (default 200, max 1000)"},
		}, "path"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Path, Query, Category string
				Offset, Limit         int
			}
			_ = json.Unmarshal(in, &a)
			abs, err := s.reResolve(ctx, a.Path)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			e, err := reLoad(abs, true)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			if a.Limit <= 0 || a.Limit > 1000 {
				a.Limit = 200
			}
			rows, total := reverse.FilterStrings(e.strings, a.Query, a.Category, a.Offset, a.Limit)
			return jsonResult(map[string]any{"total": total, "offset": a.Offset, "strings": rows})
		})
}

func (s *Server) toolREFunctions() actool.CoreTool {
	return roTool("re_functions",
		"List the named functions of an executable (symbols, exports, and for Go binaries the names recovered from the pclntab even when stripped), with addresses and sizes. Filter by substring.",
		objSchema(map[string]any{"path": pathParam(), "query": strParam("Substring filter, e.g. main. or auth or license"), "limit": map[string]any{"type": "integer", "description": "Max results (default 300)"}}, "path"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Path, Query string
				Limit       int
			}
			_ = json.Unmarshal(in, &a)
			abs, err := s.reResolve(ctx, a.Path)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			e, err := reLoad(abs, false)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			if a.Limit <= 0 || a.Limit > 3000 {
				a.Limit = 300
			}
			fns, total, err := reverse.Functions(e.data, a.Query, a.Limit)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			return jsonResult(map[string]any{"total": total, "functions": fns})
		})
}

func (s *Server) toolREDisassemble() actool.CoreTool {
	return roTool("re_disassemble",
		"Disassemble code from an ELF, PE or Mach-O file (x86, x86-64, ARM64, ARM): pass a function name, an address (0x…) or \"entry\". A named function is decoded in full; "+
			"calls and jumps are annotated with their target names (including Windows imports). Returns the instructions and the list of functions it calls. Use it to follow license checks, crypto, auth logic and hardcoded secrets.",
		objSchema(map[string]any{"path": pathParam(), "target": strParam("Function name, address like 0x401000, or entry"), "count": map[string]any{"type": "integer", "description": "Instructions to decode when the function size is unknown (default 150)"}}, "path", "target"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Path, Target string
				Count        int
			}
			_ = json.Unmarshal(in, &a)
			abs, err := s.reResolve(ctx, a.Path)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			e, err := reLoad(abs, false)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			d, err := reverse.Disassemble(e.data, a.Target, a.Count)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			var b strings.Builder
			fmt.Fprintf(&b, "%s @ 0x%x (%s, %d instructions)\n", nz(d.Function, a.Target), d.Start, d.Arch, len(d.Instructions))
			for _, in := range d.Instructions {
				fmt.Fprintf(&b, "%x  %-24s %s", in.Addr, in.Bytes, in.Text)
				if in.Target != "" && !strings.Contains(in.Text, in.Target) {
					b.WriteString("    ; " + in.Target)
				}
				b.WriteString("\n")
				if b.Len() > 60000 {
					b.WriteString("… truncated; disassemble a narrower range\n")
					break
				}
			}
			if len(d.Calls) > 0 {
				b.WriteString("\ncalls: " + strings.Join(d.Calls, ", ") + "\n")
			}
			return actool.Text(b.String()), nil
		})
}

func (s *Server) toolREHexdump() actool.CoreTool {
	return roTool("re_hexdump",
		"Hex dump of a byte range of a file (offset and length in bytes, max 4096).",
		objSchema(map[string]any{"path": pathParam(), "offset": map[string]any{"type": "integer"}, "length": map[string]any{"type": "integer"}}, "path"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct {
				Path           string
				Offset, Length int
			}
			_ = json.Unmarshal(in, &a)
			abs, err := s.reResolve(ctx, a.Path)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			e, err := reLoad(abs, false)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			if a.Length <= 0 || a.Length > 4096 {
				a.Length = 512
			}
			return actool.Text(reverse.HexDump(e.data, a.Offset, a.Length)), nil
		})
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func (s *Server) extractMember(abs, member string) (string, error) {
	e, err := reLoad(abs, false)
	if err != nil {
		return "", err
	}
	b, err := reverse.ZipMember(e.data, member)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(s.m.dir, reverseDir, "extracted")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := unsafeName.ReplaceAllString(strings.TrimSuffix(filepath.Base(abs), filepath.Ext(abs))+"__"+strings.ReplaceAll(member, "/", "_"), "_")
	out := filepath.Join(dir, name)
	if err := os.WriteFile(out, b, 0o644); err != nil {
		return "", err
	}
	return out, nil
}

func (s *Server) toolREExtract() actool.CoreTool {
	return wrTool("re_extract",
		"Extract one member of an APK, JAR or ZIP (for example lib/arm64-v8a/libnative.so, classes.dex, assets/config.json) into the workspace so it can be analyzed. Returns the new file path.",
		objSchema(map[string]any{"path": pathParam(), "member": strParam("Member name exactly as listed by re_analyze")}, "path", "member"),
		func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
			var a struct{ Path, Member string }
			_ = json.Unmarshal(in, &a)
			abs, err := s.reResolve(ctx, a.Path)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			out, err := s.extractMember(abs, a.Member)
			if err != nil {
				return actool.Errorf(err.Error()), nil
			}
			return actool.Text("Extracted to " + out), nil
		})
}

// ── HTTP API ─────────────────────────────────────────────────────────────────

type reFile struct {
	Path     string    `json:"path"`
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
	Format   string    `json:"format"`
}

func sniffFile(abs string) string {
	f, err := os.Open(abs)
	if err != nil {
		return ""
	}
	defer f.Close()
	head := make([]byte, 16)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	switch {
	case strings.HasPrefix(string(head), "\x7fELF"):
		return "ELF"
	case strings.HasPrefix(string(head), "MZ"):
		return "PE"
	case strings.HasPrefix(string(head), "PK\x03\x04"):
		switch strings.ToLower(filepath.Ext(abs)) {
		case ".apk", ".aab", ".xapk":
			return "APK"
		case ".jar", ".war", ".ear":
			return "JAR"
		}
		return "ZIP"
	case strings.HasPrefix(string(head), "dex\n"):
		return "DEX"
	case len(head) >= 4 && (string(head[:4]) == "\xcf\xfa\xed\xfe" || string(head[:4]) == "\xce\xfa\xed\xfe" || string(head[:4]) == "\xca\xfe\xba\xbe"):
		return "Mach-O"
	}
	return "data"
}

func (s *Server) reverseFilesAPI(w http.ResponseWriter, r *http.Request) {
	root := filepath.Join(s.m.dir, reverseDir)
	_ = os.MkdirAll(root, 0o755)
	files := []reFile{}
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return nil
		}
		files = append(files, reFile{Path: s.wsRel(p), Name: d.Name(), Size: fi.Size(), Modified: fi.ModTime(), Format: sniffFile(p)})
		return nil
	})
	sort.Slice(files, func(i, j int) bool { return files[i].Modified.After(files[j].Modified) })
	writeJSON(w, 200, map[string]any{"files": files, "dir": s.wsRel(root)})
}

func (s *Server) reverseUploadAPI(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, reverse.MaxFileSize+(1<<20))
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeErr(w, 400, "upload failed or too large (max 256 MB): "+err.Error())
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeErr(w, 400, "missing file")
		return
	}
	defer file.Close()
	root := filepath.Join(s.m.dir, reverseDir)
	if err := os.MkdirAll(root, 0o755); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	name := unsafeName.ReplaceAllString(filepath.Base(hdr.Filename), "_")
	if name == "" || name == "." || name == ".." {
		name = "upload.bin"
	}
	dst := filepath.Join(root, name)
	out, err := os.Create(dst)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if _, err := io.Copy(out, file); err != nil {
		out.Close()
		writeErr(w, 500, err.Error())
		return
	}
	out.Close()
	writeJSON(w, 200, map[string]any{"path": s.wsRel(dst)})
}

func (s *Server) reverseDeleteAPI(w http.ResponseWriter, r *http.Request) {
	abs, ok := s.wsResolve(r.URL.Query().Get("path"))
	root := filepath.Join(filepath.Clean(s.m.dir), reverseDir)
	if !ok || !strings.HasPrefix(abs, root+string(os.PathSeparator)) {
		writeErr(w, 400, "only files under the reverse folder can be deleted here")
		return
	}
	if err := os.Remove(abs); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) reEntry(w http.ResponseWriter, r *http.Request, wantStrings bool) (*reCacheEntry, bool) {
	abs, ok := s.wsResolve(r.URL.Query().Get("path"))
	if !ok {
		writeErr(w, 400, "invalid path")
		return nil, false
	}
	e, err := reLoad(abs, wantStrings)
	if err != nil {
		writeErr(w, 400, err.Error())
		return nil, false
	}
	return e, true
}

func (s *Server) reverseAnalyzeAPI(w http.ResponseWriter, r *http.Request) {
	e, ok := s.reEntry(w, r, false)
	if !ok {
		return
	}
	rep := *e.report
	rep.Path = r.URL.Query().Get("path")
	writeJSON(w, 200, rep)
}

func (s *Server) reverseStringsAPI(w http.ResponseWriter, r *http.Request) {
	e, ok := s.reEntry(w, r, true)
	if !ok {
		return
	}
	q := r.URL.Query()
	off, _ := strconv.Atoi(q.Get("offset"))
	lim, _ := strconv.Atoi(q.Get("limit"))
	if lim <= 0 || lim > 2000 {
		lim = 500
	}
	rows, total := reverse.FilterStrings(e.strings, q.Get("q"), q.Get("category"), off, lim)
	writeJSON(w, 200, map[string]any{"strings": rows, "total": total})
}

func (s *Server) reverseFunctionsAPI(w http.ResponseWriter, r *http.Request) {
	e, ok := s.reEntry(w, r, false)
	if !ok {
		return
	}
	fns, total, err := reverse.Functions(e.data, r.URL.Query().Get("q"), 2000)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"functions": fns, "total": total})
}

func (s *Server) reverseDisasmAPI(w http.ResponseWriter, r *http.Request) {
	e, ok := s.reEntry(w, r, false)
	if !ok {
		return
	}
	count, _ := strconv.Atoi(r.URL.Query().Get("count"))
	d, err := reverse.Disassemble(e.data, r.URL.Query().Get("target"), count)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, d)
}

func (s *Server) reverseHexAPI(w http.ResponseWriter, r *http.Request) {
	e, ok := s.reEntry(w, r, false)
	if !ok {
		return
	}
	off, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	n, _ := strconv.Atoi(r.URL.Query().Get("length"))
	if n <= 0 || n > 16384 {
		n = 2048
	}
	writeJSON(w, 200, map[string]any{"offset": off, "length": n, "size": len(e.data), "dump": reverse.HexDump(e.data, off, n)})
}

func (s *Server) reverseExtractAPI(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path   string `json:"path"`
		Member string `json:"member"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "invalid JSON")
		return
	}
	abs, ok := s.wsResolve(req.Path)
	if !ok {
		writeErr(w, 400, "invalid path")
		return
	}
	out, err := s.extractMember(abs, req.Member)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"path": s.wsRel(out)})
}
