package server

import (
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Autumn-27/artex/sast"
)

type sourceEvidence struct {
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	File        string `json:"file"`
	Line        int    `json:"line"`
	Detail      string `json:"detail,omitempty"`
	SizeBytes   int64  `json:"size_bytes,omitempty"`
	LinesOfCode int    `json:"lines_of_code,omitempty"`
}

type sourceMapEdge struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Relation string `json:"relation"`
	File     string `json:"file"`
	Line     int    `json:"line"`
}

var sourceSymbols = []*regexp.Regexp{
	regexp.MustCompile(`^\s*(?:export\s+)?(?:async\s+)?function\s+([A-Za-z_$][\w$]*)\s*\(`),
	regexp.MustCompile(`^\s*(?:async\s+)?def\s+([A-Za-z_]\w*)\s*\(`),
	regexp.MustCompile(`^\s*func\s+(?:\([^)]*\)\s*)?([A-Za-z_]\w*)\s*\(`),
	regexp.MustCompile(`^\s*(?:public|private|protected)?\s*(?:static\s+)?(?:async\s+)?(?:[A-Za-z_][\w<>]*\s+)?([A-Za-z_]\w*)\s*\([^;]*\)\s*\{`),
}
var terraformResource = regexp.MustCompile(`^\s*resource\s+"([^"]+)"\s+"([^"]+)"`)
var composeService = regexp.MustCompile(`^  ([A-Za-z0-9_.-]+):\s*$`)
var yamlKind = regexp.MustCompile(`^kind:\s*([A-Za-z0-9_-]+)\s*$`)
var dockerBase = regexp.MustCompile(`(?i)^FROM\s+(\S+)`)
var importedModule = regexp.MustCompile(`^\s*(?:import\s+(?:[^'"\n]+\s+from\s+)?|from\s+|require\(|import\s+)(?:['"])?([A-Za-z0-9_./@-]+)`)
var routeHandler = regexp.MustCompile(`[,\s]+(?:[A-Za-z_$][\w$]*\.)?([A-Za-z_$][\w$]*)\s*\)?\s*[;}]?\s*$`)
var functionCall = regexp.MustCompile(`\b([A-Za-z_$][\w$]*)\s*\(`)
var yamlImage = regexp.MustCompile(`^\s+image:\s*(\S+)`)
var yamlDependency = regexp.MustCompile(`^\s+(?:-\s*)?([A-Za-z0-9_.-]+):?\s*$`)
var mapFileExtensions = map[string]bool{".sql": true, ".yaml": true, ".yml": true, ".json": true, ".md": true, ".toml": true, ".rs": true, ".c": true, ".cpp": true, ".h": true, ".sh": true, ".tf": true, ".css": true, ".scss": true, ".html": true, ".xml": true}

func (s *Server) sourceMap(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Dir string `json:"dir"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := decode(r, &body); err != nil || strings.TrimSpace(body.Dir) == "" {
		writeErr(w, 400, "dir is required")
		return
	}
	root, ok := s.sourceMapRoot(body.Dir)
	if !ok {
		writeErr(w, 400, "invalid directory")
		return
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		writeErr(w, 404, "directory not found")
		return
	}
	records, edges, scanned, truncated := scanSourceMap(root)
	writeJSON(w, 200, map[string]any{"records": records, "edges": edges, "files_scanned": scanned, "truncated": truncated})
}

func (s *Server) sourceMapRoot(dir string) (string, bool) {
	if strings.TrimSpace(dir) == "@project" {
		root, err := os.Getwd()
		if err != nil {
			return "", false
		}
		if info, err := os.Stat(filepath.Join(root, "go.mod")); err == nil && info.Mode().IsRegular() {
			return root, true
		}
		return "", false
	}
	root, ok := s.wsResolve(dir)
	if !ok {
		return "", false
	}
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", false
	}
	base, err := filepath.EvalSymlinks(s.m.dir)
	if err != nil {
		return "", false
	}
	rel, err := filepath.Rel(base, real)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", false
	}
	return real, true
}

func scanSourceMap(root string) ([]sourceEvidence, []sourceMapEdge, int, bool) {
	records := []sourceEvidence{}
	edges := []sourceMapEdge{}
	routes := []sast.Route{}
	scanned := 0
	truncated := false
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != root && (routeScanSkipDirs[d.Name()] || d.Name() == ".arcane" || d.Name() == ".next" || d.Name() == "out" || d.Name() == ".venv") {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 || !d.Type().IsRegular() {
			return nil
		}
		if scanned >= maxRouteScanFiles {
			truncated = true
			return filepath.SkipAll
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		name := strings.ToLower(d.Name())
		ext := strings.ToLower(filepath.Ext(name))
		infra := name == "dockerfile" || name == "docker-compose.yml" || name == "compose.yaml" || name == "compose.yml" || name == "terraform.tf" || ext == ".tf" || name == "deployment.yaml" || name == "service.yaml" || name == "ingress.yaml" || name == "kustomization.yaml"
		if !sast.SourceExtensions[ext] && !infra && !mapFileExtensions[ext] {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		scanned++
		if info.Size() > sast.MaxSourceFileBytes {
			records = append(records, sourceEvidence{Kind: "file", Name: d.Name(), File: rel, Line: 1, SizeBytes: info.Size()})
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		lineCount := 0
		if len(data) > 0 {
			lineCount = 1 + strings.Count(string(data), "\n")
		}
		records = append(records, sourceEvidence{Kind: "file", Name: d.Name(), File: rel, Line: 1, SizeBytes: info.Size(), LinesOfCode: lineCount})
		if infra {
			records = append(records, sourceEvidence{Kind: "infrastructure", Name: d.Name(), File: rel, Line: 1, Detail: "Deployment or infrastructure definition"})
			edges = append(edges, infraFileEdges(rel, data)...)
			inServices := false
			for i, line := range strings.Split(string(data), "\n") {
				if m := terraformResource.FindStringSubmatch(line); m != nil {
					records = append(records, sourceEvidence{Kind: "infrastructure", Name: m[1] + "." + m[2], File: rel, Line: i + 1, Detail: "Terraform resource"})
				}
				if strings.TrimSpace(line) == "services:" {
					inServices = true
					continue
				}
				if inServices && len(line) > 0 && line[0] != ' ' && line[0] != '#' {
					inServices = false
				}
				if inServices {
					if m := composeService.FindStringSubmatch(line); m != nil {
						records = append(records, sourceEvidence{Kind: "infrastructure", Name: m[1], File: rel, Line: i + 1, Detail: "Compose service"})
					}
				}
				if m := yamlKind.FindStringSubmatch(line); m != nil {
					records = append(records, sourceEvidence{Kind: "infrastructure", Name: m[1], File: rel, Line: i + 1, Detail: "Kubernetes resource kind"})
				}
				if m := dockerBase.FindStringSubmatch(line); m != nil {
					records = append(records, sourceEvidence{Kind: "infrastructure", Name: m[1], File: rel, Line: i + 1, Detail: "Container base image"})
				}
			}
		}
		if !sast.SourceExtensions[ext] {
			return nil
		}
		fileRoutes := sast.ExtractRoutes(rel, data)
		routes = append(routes, fileRoutes...)
		edges = append(edges, sourceFileEdges(rel, data, fileRoutes)...)
		for i, line := range strings.Split(string(data), "\n") {
			for _, re := range sourceSymbols {
				if m := re.FindStringSubmatch(line); m != nil {
					records = append(records, sourceEvidence{Kind: "function", Name: m[1], File: rel, Line: i + 1})
					break
				}
			}
		}
		return nil
	})
	for _, route := range routes {
		records = append(records, sourceEvidence{Kind: "route", Name: strings.TrimSpace(route.Method + " " + route.Path), File: route.File, Line: route.Line})
	}
	if len(records) > 10000 {
		records = records[:10000]
		truncated = true
	}
	if len(edges) > 10000 {
		edges = edges[:10000]
		truncated = true
	}
	return records, edges, scanned, truncated
}

func sourceFileEdges(rel string, data []byte, routes []sast.Route) []sourceMapEdge {
	lines := strings.Split(string(data), "\n")
	out := []sourceMapEdge{}
	functions := map[string]int{}
	for i, line := range lines {
		for _, re := range sourceSymbols {
			if m := re.FindStringSubmatch(line); m != nil {
				functions[m[1]] = i + 1
				break
			}
		}
	}
	for i, line := range lines {
		if m := importedModule.FindStringSubmatch(line); m != nil && m[1] != "" {
			out = append(out, sourceMapEdge{From: rel, To: m[1], Relation: "imports", File: rel, Line: i + 1})
		}
	}
	for _, route := range routes {
		handler := ""
		if route.Line > 0 && route.Line <= len(lines) {
			line := lines[route.Line-1]
			if m := routeHandler.FindStringSubmatch(line); m != nil {
				if _, ok := functions[m[1]]; ok {
					handler = m[1]
				}
			}
		}
		if handler == "" {
			for name, line := range functions {
				if line > route.Line && line <= route.Line+8 && (handler == "" || line < functions[handler]) {
					handler = name
				}
			}
		}
		if handler != "" {
			out = append(out, sourceMapEdge{From: strings.TrimSpace(route.Method + " " + route.Path), To: handler, Relation: "handled_by", File: rel, Line: route.Line})
		}
	}
	current := ""
	for i, line := range lines {
		for name, n := range functions {
			if n == i+1 {
				current = name
				break
			}
		}
		if current == "" {
			continue
		}
		for _, m := range functionCall.FindAllStringSubmatch(line, -1) {
			callee := m[1]
			if callee != current && functions[callee] > 0 {
				out = append(out, sourceMapEdge{From: current, To: callee, Relation: "calls", File: rel, Line: i + 1})
			}
		}
	}
	return out
}

func infraFileEdges(rel string, data []byte) []sourceMapEdge {
	out := []sourceMapEdge{}
	services := false
	current := ""
	depends := false
	for i, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == "services:" {
			services = true
			continue
		}
		if services && len(line) > 0 && line[0] != ' ' && line[0] != '#' {
			services = false
			current = ""
			depends = false
		}
		if services {
			if m := composeService.FindStringSubmatch(line); m != nil {
				current = m[1]
				depends = false
				continue
			}
		}
		if current == "" {
			continue
		}
		if strings.HasPrefix(line, "    depends_on:") {
			depends = true
			continue
		}
		if strings.HasPrefix(line, "    ") && !strings.HasPrefix(line, "      ") {
			depends = false
		}
		if depends {
			if m := yamlDependency.FindStringSubmatch(line); m != nil {
				out = append(out, sourceMapEdge{From: current, To: m[1], Relation: "depends_on", File: rel, Line: i + 1})
			}
		}
		if m := yamlImage.FindStringSubmatch(line); m != nil {
			out = append(out, sourceMapEdge{From: current, To: m[1], Relation: "uses_image", File: rel, Line: i + 1})
		}
	}
	return out
}
