package reverse

import (
	"regexp"
	"sort"
	"strings"
	"unicode/utf16"
)

// String is one printable string found in a file.
type String struct {
	Offset   int64  `json:"offset"`
	Value    string `json:"value"`
	Encoding string `json:"encoding"` // ascii | utf16le
	Category string `json:"category,omitempty"`
}

func printable(c byte) bool { return c >= 0x20 && c < 0x7f || c == '\t' }

// ExtractStrings finds ASCII and UTF-16LE strings of at least minLen characters,
// in file order, stopping after limit results.
func ExtractStrings(data []byte, minLen, limit int) []String {
	if minLen < 3 {
		minLen = 3
	}
	out := []String{}
	// ASCII
	start := -1
	for i := 0; i <= len(data); i++ {
		if i < len(data) && printable(data[i]) {
			if start < 0 {
				start = i
			}
			continue
		}
		if start >= 0 && i-start >= minLen {
			v := string(data[start:i])
			if len(v) > 2000 {
				v = v[:2000]
			}
			out = append(out, String{Offset: int64(start), Value: v, Encoding: "ascii"})
			if len(out) >= limit {
				return out
			}
		}
		start = -1
	}
	// UTF-16LE (Windows binaries, .NET, resources)
	for align := 0; align < 2; align++ {
		start = -1
		var buf []uint16
		for i := align; i+1 < len(data); i += 2 {
			lo, hi := data[i], data[i+1]
			if hi == 0 && printable(lo) {
				if start < 0 {
					start = i
				}
				buf = append(buf, uint16(lo))
				continue
			}
			if start >= 0 && len(buf) >= minLen {
				out = append(out, String{Offset: int64(start), Value: string(utf16.Decode(buf)), Encoding: "utf16le"})
				if len(out) >= limit*2 {
					break
				}
			}
			start = -1
			buf = buf[:0]
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Offset < out[j].Offset })
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

var classifiers = []struct {
	cat string
	re  *regexp.Regexp
}{
	{"secret", regexp.MustCompile(`\b(AKIA|ASIA)[0-9A-Z]{16}\b|\bAIza[0-9A-Za-z_\-]{35}\b|\bxox[baprs]-[0-9A-Za-z\-]{10,}|\b(ghp|gho|ghs)_[0-9A-Za-z]{36}\b|\b(sk|rk)_live_[0-9A-Za-z]{20,}|-----BEGIN [A-Z ]*PRIVATE KEY-----|\beyJ[A-Za-z0-9_\-]{10,}\.eyJ[A-Za-z0-9_\-]{10,}\.|(?i)(api[_-]?key|secret|passw(or)?d|token|auth)["'\s]*[:=]\s*["'][^"'\s]{8,}`)},
	{"url", regexp.MustCompile(`(?i)\b(https?|wss?|ftp|file|content|jdbc:[a-z]+)://[^\s"'<>]{3,}`)},
	{"ip", regexp.MustCompile(`\b(25[0-5]|2[0-4]\d|1?\d?\d)(\.(25[0-5]|2[0-4]\d|1?\d?\d)){3}(:\d{2,5})?\b`)},
	{"email", regexp.MustCompile(`\b[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}\b`)},
	{"crypto", regexp.MustCompile(`(?i)\b(aes|des|rsa|hmac|sha(1|256|512)|md5|pbkdf2|bcrypt|chacha|rc4|ecdsa|x509|pkcs)\b`)},
	{"command", regexp.MustCompile(`(?i)(\bcmd(\.exe)?\s+/c\b|powershell|/bin/(ba)?sh|\bchmod\b|\bwget\b|\bcurl\b|\bsystem\(|\bexecve?\b|CreateProcess|ShellExecute|WinExec)`)},
	{"registry", regexp.MustCompile(`(?i)\b(HKEY_[A-Z_]+|HKLM|HKCU)\\`)},
	{"path", regexp.MustCompile(`(?i)([a-z]:\\[^\s"'<>|*?]{3,}|(^|\s)/(etc|var|tmp|usr|home|root|proc|data|system|sdcard|opt|dev)/[^\s"'<>]*)`)},
	{"sql", regexp.MustCompile(`(?i)\b(select\s+.+\s+from|insert\s+into|update\s+\w+\s+set|delete\s+from|create\s+table)\b`)},
	{"format", regexp.MustCompile(`%[-+ #0]*\d*(\.\d+)?(l|ll|h|z)?[sdxnp]`)},
	{"debug", regexp.MustCompile(`(?i)\b(debug|todo|fixme|hack|backdoor|test(ing)? mode|admin|root|bypass|hardcoded)\b`)},
}

// Category returns the most interesting category of a string ("" when none).
func Category(s string) string {
	for _, c := range classifiers {
		if c.re.MatchString(s) {
			return c.cat
		}
	}
	return ""
}

// Classify groups interesting strings by category, at most perCat each.
func Classify(values []string, perCat int) map[string][]string {
	out := map[string][]string{}
	seen := map[string]bool{}
	for _, v := range values {
		v = strings.TrimSpace(v)
		if len(v) < 4 || seen[v] {
			continue
		}
		cat := Category(v)
		if cat == "" || cat == "format" || cat == "debug" && len(v) > 120 {
			continue
		}
		seen[v] = true
		if len(out[cat]) < perCat {
			if len(v) > 300 {
				v = v[:300] + "…"
			}
			out[cat] = append(out[cat], v)
		}
	}
	return out
}

// FilterStrings returns strings matching a substring (case-insensitive) and/or a
// category, with paging.
func FilterStrings(all []String, query, category string, offset, limit int) ([]String, int) {
	q := strings.ToLower(strings.TrimSpace(query))
	matched := make([]String, 0, 256)
	for _, s := range all {
		if q != "" && !strings.Contains(strings.ToLower(s.Value), q) {
			continue
		}
		cat := Category(s.Value)
		if category != "" && category != "all" && cat != category {
			continue
		}
		s.Category = cat
		matched = append(matched, s)
	}
	total := len(matched)
	if offset > total {
		offset = total
	}
	end := offset + limit
	if limit <= 0 || end > total {
		end = total
	}
	return matched[offset:end], total
}
