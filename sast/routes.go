package sast

import (
	"path"
	"regexp"
	"sort"
	"strings"
)

// Route is an HTTP route declaration found in source code.
type Route struct {
	Method string `json:"method"` // upper case, "" when unknown / any
	Path   string `json:"path"`   // always starts with "/"
	File   string `json:"file"`
	Line   int    `json:"line"`
}

// MaxSourceFileBytes bounds the files scanned for routes.
const MaxSourceFileBytes = 1 << 20

var (
	reJS     = regexp.MustCompile("(?i)\\b(?:app|router|server|api|fastify|route)\\.(get|post|put|delete|patch|all)\\(\\s*['\"`](/[^'\"`]*)['\"`]")
	rePyRte  = regexp.MustCompile(`@\w+(?:\.\w+)*\.route\(\s*['"](/[^'"]*)['"](?:[^)]*methods\s*=\s*\[([^\]]*)\])?`)
	rePyVerb = regexp.MustCompile(`@\w+(?:\.\w+)*\.(get|post|put|delete|patch)\(\s*['"](/[^'"]*)['"]`)
	rePyDj   = regexp.MustCompile(`\b(?:re_)?path\(\s*r?['"]([^'"]*)['"]`)
	reJava   = regexp.MustCompile(`@(Get|Post|Put|Delete|Patch|Request)Mapping\(\s*(?:(?:value|path)\s*=\s*)?\{?\s*"([^"]*)"`)
	reJavaM  = regexp.MustCompile(`method\s*=\s*(?:\{\s*)?RequestMethod\.(\w+)`)
	rePHP    = regexp.MustCompile(`(?i)Route::(get|post|put|delete|patch|any)\(\s*['"](/?[^'"]*)['"]`)
	reGoStd  = regexp.MustCompile(`\.(?:Handle|HandleFunc)\(\s*"(?:(GET|POST|PUT|DELETE|PATCH) +)?(/[^"]*)"`)
	reGoVerb = regexp.MustCompile(`\.(GET|POST|PUT|DELETE|PATCH|Get|Post|Put|Delete|Patch)\(\s*"(/[^"]*)"`)
	reRuby   = regexp.MustCompile(`^\s*(get|post|put|delete|patch)\s+['"](/?[^'"]*)['"]`)
	reCS     = regexp.MustCompile(`\[Http(Get|Post|Put|Delete|Patch)(?:\(\s*"([^"]*)"\s*\))?\]`)
	reClass  = regexp.MustCompile(`\b(?:class|interface)\s+\w+`)
)

// SourceExtensions lists the file extensions ExtractRoutes understands.
var SourceExtensions = map[string]bool{
	".js": true, ".jsx": true, ".ts": true, ".tsx": true, ".mjs": true, ".cjs": true,
	".py": true, ".java": true, ".kt": true, ".php": true, ".go": true, ".rb": true, ".cs": true,
}

func joinRoute(prefix, p string) string {
	p = strings.TrimSpace(p)
	if !strings.HasPrefix(p, "/") && p != "" {
		p = "/" + p
	}
	out := strings.TrimRight(prefix, "/") + p
	if out == "" {
		out = "/"
	}
	return out
}

func ensureSlash(p string) string {
	if !strings.HasPrefix(p, "/") {
		return "/" + p
	}
	return p
}

// ExtractRoutes finds HTTP route declarations in one source file. relPath is
// only recorded and used to pick the language by extension.
func ExtractRoutes(relPath string, content []byte) []Route {
	ext := strings.ToLower(path.Ext(relPath))
	if !SourceExtensions[ext] || len(content) > MaxSourceFileBytes {
		return nil
	}
	lines := strings.Split(string(content), "\n")
	var out []Route
	add := func(method, p string, line int) {
		out = append(out, Route{Method: strings.ToUpper(method), Path: p, File: relPath, Line: line})
	}
	classPrefix := ""
	for i, ln := range lines {
		n := i + 1
		switch ext {
		case ".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs":
			if m := reJS.FindStringSubmatch(ln); m != nil {
				method := strings.ToUpper(m[1])
				if method == "ALL" {
					method = ""
				}
				add(method, m[2], n)
			}
		case ".py":
			if m := rePyRte.FindStringSubmatch(ln); m != nil {
				methods := strings.ToUpper(strings.NewReplacer("'", "", `"`, "", " ", "").Replace(m[2]))
				if methods == "" {
					add("", m[1], n)
				}
				for _, mt := range strings.Split(methods, ",") {
					if mt != "" {
						add(mt, m[1], n)
					}
				}
			} else if m := rePyVerb.FindStringSubmatch(ln); m != nil {
				add(m[1], m[2], n)
			} else if m := rePyDj.FindStringSubmatch(ln); m != nil && m[1] != "" {
				add("", ensureSlash(m[1]), n)
			}
		case ".java", ".kt":
			if m := reJava.FindStringSubmatch(ln); m != nil {
				kind, p := m[1], m[2]
				if kind == "Request" {
					// Class-level prefix when a class declaration follows within 3 lines.
					isClass := false
					for j := i; j < len(lines) && j < i+4; j++ {
						if reClass.MatchString(lines[j]) {
							isClass = true
							break
						}
					}
					if isClass {
						classPrefix = p
						continue
					}
					method := ""
					if mm := reJavaM.FindStringSubmatch(ln); mm != nil {
						method = mm[1]
					}
					add(method, joinRoute(classPrefix, p), n)
					continue
				}
				add(kind, joinRoute(classPrefix, p), n)
			}
		case ".php":
			if m := rePHP.FindStringSubmatch(ln); m != nil {
				method := strings.ToUpper(m[1])
				if method == "ANY" {
					method = ""
				}
				add(method, ensureSlash(m[2]), n)
			}
		case ".go":
			if m := reGoStd.FindStringSubmatch(ln); m != nil {
				add(m[1], m[2], n)
			} else if m := reGoVerb.FindStringSubmatch(ln); m != nil {
				add(m[1], m[2], n)
			}
		case ".rb":
			if m := reRuby.FindStringSubmatch(ln); m != nil {
				add(m[1], ensureSlash(m[2]), n)
			}
		case ".cs":
			if m := reCS.FindStringSubmatch(ln); m != nil {
				add(m[1], joinRoute(classPrefix, m[2]), n)
			}
		}
	}
	return out
}

var paramRe = regexp.MustCompile(`\{(?:\w+:)?(\w+)(?::[^}]*)?\}|<(?:\w+:)?(\w+)>|:(\w+)`)

// PathParams returns the parameter names of a route such as "/users/{id}".
func PathParams(route string) []string {
	var out []string
	for _, m := range paramRe.FindAllStringSubmatch(route, -1) {
		for _, g := range m[1:] {
			if g != "" {
				out = append(out, g)
				break
			}
		}
	}
	return out
}

func samePath(a, b string) bool {
	a, b = strings.Trim(path.Clean("/"+filepathSlash(a)), "/"), strings.Trim(path.Clean("/"+filepathSlash(b)), "/")
	if a == "" || b == "" {
		return false
	}
	return a == b || strings.HasSuffix(a, "/"+b) || strings.HasSuffix(b, "/"+a)
}

func filepathSlash(s string) string {
	return strings.ReplaceAll(strings.TrimPrefix(s, "file://"), "\\", "/")
}

// Assignment is the route inferred for one static finding.
type Assignment struct {
	Route string
	Param string
}

// AssignRoute finds the route a static finding sits under: the nearest route
// declaration at or above the finding's line in the same file. If the finding
// is above every declaration, a file with exactly one route still matches.
func AssignRoute(file string, line int, routes []Route) (Assignment, bool) {
	var inFile []Route
	for _, r := range routes {
		if samePath(file, r.File) {
			inFile = append(inFile, r)
		}
	}
	if len(inFile) == 0 {
		return Assignment{}, false
	}
	sort.Slice(inFile, func(i, j int) bool { return inFile[i].Line < inFile[j].Line })
	pick := -1
	for i, r := range inFile {
		if r.Line <= line {
			pick = i
		}
	}
	if pick < 0 {
		if len(inFile) != 1 {
			return Assignment{}, false
		}
		pick = 0
	}
	a := Assignment{Route: inFile[pick].Path}
	if ps := PathParams(a.Route); len(ps) == 1 {
		a.Param = ps[0]
	}
	return a, true
}
