package secresearch

import (
	"bufio"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// rule is one source-code weakness pattern. It is deliberately conservative:
// it flags the use of a dangerous construct and explains the risk, rather than
// trying to prove reachability. Reachability is confirmed later by DAST
// correlation (see the SAST/DAST engine).
type rule struct {
	category string
	cwe      string
	severity string
	title    string
	detail   string
	exploit  string
	fix      string
	re       *regexp.Regexp
	// langs restricts the rule to files with these extensions (nil = any).
	langs map[string]bool
}

func exts(e ...string) map[string]bool {
	m := map[string]bool{}
	for _, x := range e {
		m[x] = true
	}
	return m
}

var cfamily = exts(".c", ".h", ".cc", ".cpp", ".cxx", ".hpp", ".hh", ".m", ".mm")

// sourceRules covers the high-level memory-safety and injection classes the
// request calls out (use-after-free, overflow, format string, command
// injection) plus a few adjacent classes. Each rule carries remediation.
var sourceRules = []rule{
	{
		category: "buffer-overflow", cwe: "CWE-120", severity: SevHigh,
		title:   "Unbounded copy into a fixed buffer",
		detail:  "strcpy/strcat/gets/sprintf copy attacker-influenced data with no length check, so a long input overruns the destination buffer on the stack or heap.",
		exploit: "A stack overrun can overwrite the saved return address or a stack canary; whether it is exploitable depends on the binary's mitigations (see the binary profile: NX, PIE/ASLR, canary).",
		fix:     "Use bounded equivalents (strncpy/strlcpy/snprintf) with an explicit size, or a length-checked container (std::string).",
		re:      regexp.MustCompile(`\b(strcpy|strcat|gets|sprintf|vsprintf|scanf)\s*\(`),
		langs:   cfamily,
	},
	{
		category: "unchecked-length-copy", cwe: "CWE-787", severity: SevMedium,
		title:   "memcpy/memmove with a non-constant length",
		detail:  "memcpy/memmove/alloca driven by a computed length is a frequent source of out-of-bounds writes when the length derives from untrusted input.",
		exploit: "Out-of-bounds writes corrupt adjacent heap/stack state; a controlled length and source give an attacker a write primitive.",
		fix:     "Validate the length against the destination size before copying; prefer safe containers.",
		re:      regexp.MustCompile(`\b(memcpy|memmove|alloca)\s*\(`),
		langs:   cfamily,
	},
	{
		category: "use-after-free", cwe: "CWE-416", severity: SevHigh,
		title:   "Possible use-after-free / double-free",
		detail:  "A pointer is passed to free() here. If it is dereferenced or freed again afterwards without being set to NULL, the result is a use-after-free or double-free.",
		exploit: "Reclaiming the freed chunk with attacker-controlled data can hijack a later dereference or a function pointer in the freed object.",
		fix:     "Set the pointer to NULL immediately after free(); adopt RAII/smart pointers (std::unique_ptr) or a sanitizer (ASan) in CI.",
		re:      regexp.MustCompile(`\bfree\s*\(`),
		langs:   cfamily,
	},
	{
		category: "format-string", cwe: "CWE-134", severity: SevHigh,
		title:   "Non-constant format string",
		detail:  "printf-family call whose format argument is a variable. If that variable is attacker-controlled, format specifiers let an attacker read or write memory.",
		exploit: "%n writes the number of bytes printed to an address on the stack, giving a write primitive; %x/%s leak memory and defeat ASLR.",
		fix:     `Always pass a constant format string: printf("%s", user) instead of printf(user).`,
		re:      regexp.MustCompile(`\b(printf|fprintf|snprintf|syslog)\s*\(\s*[A-Za-z_]\w*\s*[\),]`),
		langs:   cfamily,
	},
	{
		category: "command-injection", cwe: "CWE-78", severity: SevCritical,
		title:   "Shell execution of a composed string",
		detail:  "system/popen/exec runs a command line. If any part is built from untrusted input, an attacker injects additional shell commands.",
		exploit: "Input containing ; | $() or backticks runs arbitrary commands with the process's privileges.",
		fix:     "Avoid the shell: pass an argv array to execve/posix_spawn and never concatenate untrusted input into a command line.",
		re:      regexp.MustCompile(`\b(system|popen|execlp|execvp)\s*\(`),
		langs:   cfamily,
	},
	{
		category: "integer-overflow", cwe: "CWE-190", severity: SevMedium,
		title:   "Allocation size from arithmetic",
		detail:  "malloc/calloc/realloc sized by multiplication or addition can wrap on 32-bit size_t, producing an undersized buffer that is later overrun.",
		exploit: "A wrapped size allocates a small buffer while the code writes the intended (large) amount, giving a heap overflow.",
		fix:     "Check for overflow before allocating, or use calloc's built-in multiply-overflow check / a checked-arithmetic helper.",
		re:      regexp.MustCompile(`\b(malloc|realloc)\s*\([^)]*[*+][^)]*\)`),
		langs:   cfamily,
	},
	{
		category: "command-injection", cwe: "CWE-78", severity: SevCritical,
		title:   "OS command built from input (managed language)",
		detail:  "os/exec, Runtime.exec, child_process or subprocess with shell=True invoked on a composed string allows command injection when input is untrusted.",
		exploit: "Shell metacharacters in the input run attacker commands.",
		fix:     "Pass arguments as a list and disable shell interpretation; validate/allowlist any value used as a program path.",
		re:      regexp.MustCompile(`(Runtime\.getRuntime\(\)\.exec|child_process\.exec\(|subprocess\.(call|run|Popen)\([^)]*shell\s*=\s*True|os/exec)`),
		langs:   exts(".go", ".java", ".kt", ".js", ".ts", ".py", ".rb"),
	},
	{
		category: "sql-injection", cwe: "CWE-89", severity: SevHigh,
		title:   "SQL built by string concatenation",
		detail:  "A SQL statement assembled with + or string interpolation around a query keyword is a classic injection sink when the pieces come from input.",
		exploit: "Crafted input alters the query to read or modify arbitrary rows, or stacks additional statements.",
		fix:     "Use parameterized queries / prepared statements; never concatenate input into SQL.",
		re:      regexp.MustCompile(`(?i)("(select|insert|update|delete)[^"]*"\s*\+|f"\s*(select|insert|update|delete))`),
		langs:   exts(".go", ".java", ".kt", ".js", ".ts", ".py", ".rb", ".php", ".cs"),
	},
	{
		category: "weak-crypto", cwe: "CWE-327", severity: SevMedium,
		title:   "Weak hash or cipher",
		detail:  "MD5/SHA1/DES/RC4 are broken for security use.",
		exploit: "Collisions (MD5/SHA1) or key recovery (DES/RC4) undermine integrity and confidentiality guarantees.",
		fix:     "Use SHA-256+/SHA-3 for hashing and AES-GCM or ChaCha20-Poly1305 for encryption.",
		re:      regexp.MustCompile(`(?i)\b(MD5|SHA1|DES|RC4)\b`),
		langs:   nil,
	},
	{
		category: "hardcoded-secret", cwe: "CWE-798", severity: SevHigh,
		title:   "Possible hardcoded credential",
		detail:  "A password/secret/API key assigned a non-empty string literal in source.",
		exploit: "Anyone with read access to the source or binary recovers the secret.",
		fix:     "Load secrets from the environment or a secrets manager; rotate any secret that was committed.",
		re:      regexp.MustCompile(`(?i)(password|passwd|secret|api[_-]?key|token)\s*[:=]\s*["'][^"']{6,}["']`),
		langs:   nil,
	},
}

// skipDirs are not scanned.
var skipDirs = map[string]bool{
	".git": true, "node_modules": true, "vendor": true, "dist": true,
	"build": true, "out": true, ".next": true, "target": true, "__pycache__": true,
}

// commentPrefix roughly skips single-line comments to cut obvious noise.
func isComment(line string) bool {
	t := strings.TrimSpace(line)
	return strings.HasPrefix(t, "//") || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "*") || strings.HasPrefix(t, "/*")
}

// maxScan bounds how many files and bytes-per-file the scanner reads.
const (
	maxFiles       = 5000
	maxFileBytes   = 2 << 20 // 2 MiB
	maxLineLen     = 4000
	maxPerRuleHits = 200
)

// ScanSource walks root and returns observations plus the number of files
// scanned. It never follows symlinks out of root and skips vendored trees.
func ScanSource(root string) ([]Observation, int, error) {
	var obs []Observation
	files := 0
	ruleHits := map[string]int{}

	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != root && skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if files >= maxFiles {
			return filepath.SkipDir
		}
		ext := strings.ToLower(filepath.Ext(p))
		if !scannableExt[ext] {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() > maxFileBytes {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		files++
		scanFile(p, rel, ext, ruleHits, &obs)
		return nil
	})
	SortObservations(obs)
	return obs, files, err
}

func scanFile(abs, rel, ext string, ruleHits map[string]int, obs *[]Observation) {
	f, err := os.Open(abs)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), maxLineLen)
	ln := 0
	for sc.Scan() {
		ln++
		line := sc.Text()
		if len(line) > maxLineLen || isComment(line) {
			continue
		}
		for i := range sourceRules {
			r := &sourceRules[i]
			if r.langs != nil && !r.langs[ext] {
				continue
			}
			key := r.category + "|" + r.cwe
			if ruleHits[key] >= maxPerRuleHits {
				continue
			}
			if r.re.MatchString(line) {
				ruleHits[key]++
				*obs = append(*obs, Observation{
					Kind: KindSource, Category: r.category, CWE: r.cwe,
					Severity: r.severity, Title: r.title, Detail: r.detail,
					File: rel, Line: ln, Evidence: strings.TrimSpace(line),
					Exploit: r.exploit, Mitigation: r.fix,
				})
			}
		}
	}
}

var scannableExt = exts(
	".c", ".h", ".cc", ".cpp", ".cxx", ".hpp", ".hh", ".m", ".mm",
	".go", ".java", ".kt", ".js", ".jsx", ".ts", ".tsx", ".py", ".rb", ".php", ".cs", ".rs", ".swift",
)
