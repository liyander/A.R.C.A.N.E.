package vulnintel

import (
	"bufio"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Software-composition analysis: find declared dependencies in a source tree.
// Only pinned/resolved versions are reported — a range like "^1.2.0" says what
// is allowed, not what is installed, so lockfiles are preferred when present.

var manifestSkip = map[string]bool{
	".git": true, "node_modules": true, "vendor": true, ".venv": true, "venv": true,
	"dist": true, "build": true, ".next": true, "target": true, "__pycache__": true,
}

// ScanManifests walks root and returns the components it finds (bounded).
func ScanManifests(root string, limit int) ([]Component, int) {
	var out []Component
	seen := map[string]bool{}
	files := 0
	add := func(c Component) {
		c.Name = strings.TrimSpace(c.Name)
		c.Version = strings.TrimSpace(c.Version)
		if c.Name == "" || c.Version == "" || len(out) >= limit {
			return
		}
		key := c.Ecosystem + "|" + NormalizePackage(c.Name) + "|" + c.Version
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, c)
	}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != root && manifestSkip[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if len(out) >= limit {
			return filepath.SkipAll
		}
		rel, _ := filepath.Rel(root, p)
		var cs []Component
		switch d.Name() {
		case "package-lock.json":
			cs = parsePackageLock(p)
		case "package.json":
			// Only used when no lockfile sits next to it.
			if _, err := os.Stat(filepath.Join(filepath.Dir(p), "package-lock.json")); err == nil {
				return nil
			}
			cs = parsePackageJSON(p)
		case "requirements.txt":
			cs = parseRequirements(p)
		case "go.mod":
			cs = parseGoMod(p)
		default:
			return nil
		}
		files++
		for _, c := range cs {
			c.Source = filepath.ToSlash(rel)
			add(c)
		}
		return nil
	})
	return out, files
}

func readSmall(p string) []byte {
	st, err := os.Stat(p)
	if err != nil || st.Size() > 32<<20 {
		return nil
	}
	b, _ := os.ReadFile(p)
	return b
}

func parsePackageLock(p string) []Component {
	var lock struct {
		Packages map[string]struct {
			Version string `json:"version"`
		} `json:"packages"`
		Dependencies map[string]struct {
			Version string `json:"version"`
		} `json:"dependencies"`
	}
	if json.Unmarshal(readSmall(p), &lock) != nil {
		return nil
	}
	var out []Component
	for path, pkg := range lock.Packages {
		if path == "" || pkg.Version == "" {
			continue // "" is the root project itself
		}
		name := path[strings.LastIndex(path, "node_modules/")+len("node_modules/"):]
		out = append(out, Component{Name: name, Version: pkg.Version, Ecosystem: "npm"})
	}
	if len(out) == 0 { // lockfile v1
		for name, dep := range lock.Dependencies {
			out = append(out, Component{Name: name, Version: dep.Version, Ecosystem: "npm"})
		}
	}
	return out
}

var exactNPM = regexp.MustCompile(`^=?v?(\d+\.\d+\.\d+[0-9A-Za-z.\-+]*)$`)

func parsePackageJSON(p string) []Component {
	var pkg struct {
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if json.Unmarshal(readSmall(p), &pkg) != nil {
		return nil
	}
	var out []Component
	for _, deps := range []map[string]string{pkg.Dependencies, pkg.DevDependencies} {
		for name, spec := range deps {
			if m := exactNPM.FindStringSubmatch(strings.TrimSpace(spec)); m != nil {
				out = append(out, Component{Name: name, Version: m[1], Ecosystem: "npm"})
			}
		}
	}
	return out
}

var pinnedReq = regexp.MustCompile(`^([A-Za-z0-9_.\-\[\]]+)\s*==\s*([0-9][0-9A-Za-z.\-+!]*)`)

func parseRequirements(p string) []Component {
	f, err := os.Open(p)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []Component
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if i := strings.Index(line, "#"); i >= 0 {
			line = strings.TrimSpace(line[:i])
		}
		if m := pinnedReq.FindStringSubmatch(line); m != nil {
			name := m[1]
			if i := strings.IndexByte(name, '['); i >= 0 { // drop extras: pkg[extra]
				name = name[:i]
			}
			out = append(out, Component{Name: name, Version: m[2], Ecosystem: "PyPI"})
		}
	}
	return out
}

var goRequire = regexp.MustCompile(`^\s*(?:require\s+)?([a-zA-Z0-9.\-_/~]+\.[a-zA-Z]{2,}[^\s]*)\s+(v[0-9][^\s]*)`)

func parseGoMod(p string) []Component {
	f, err := os.Open(p)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []Component
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(strings.TrimSpace(line), "module ") || strings.Contains(line, "=>") {
			continue
		}
		if m := goRequire.FindStringSubmatch(line); m != nil {
			out = append(out, Component{Name: m[1], Version: m[2], Ecosystem: "Go"})
		}
	}
	return out
}
