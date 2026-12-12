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
		if start >= 0 && len(buf) >= minLen {
			out = append(out, String{Offset: int64(start), Value: string(utf16.Decode(buf)), Encoding: "utf16le"})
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
	{"secret", regexp.MustCompile(`(AKIA|ASIA)[0-9A-Z]{16}|AIza[0-9A-Za-z_\-]{35}|\bxox[baprs]-[0-9A-Za-z\-]{10,}|\b(ghp|gho|ghs)_[0-9A-Za-z]{36}\b|\b(sk|rk)_live_[0-9A-Za-z]{20,}|-----BEGIN [A-Z ]*PRIVATE KEY-----|\beyJ[A-Za-z0-9_\-]{10,}\.eyJ[A-Za-z0-9_\-]{10,}\.|(?i)(api[_-]?key|secret|passw(or)?d|token|auth)["'\s]*[:=]\s*["'][^"'\s]{8,}`)},
	{"url", regexp.MustCompile(`(?i)(https?|wss?|ftp|file|content|jdbc:[a-z]+)://[^\s"'<>]{3,}`)},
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

// blobLen is the length past which a "string" is almost certainly several
// strings run together (Go and Rust store string data without terminators).
// Such blobs are only scanned for precise patterns, and the matches are
// reported instead of the whole blob.
const blobLen = 160

var blobCats = map[string]bool{"secret": true, "url": true, "ip": true, "email": true, "registry": true}

// Category returns the most interesting category of a string ("" when none).
func Category(s string) string {
	long := len(s) > blobLen
	for _, c := range classifiers {
		if long && !blobCats[c.cat] {
			continue
		}
		if c.cat == "ip" {
			if len(ipMatches(s)) > 0 {
				return c.cat
			}
			continue
		}
		if c.re.MatchString(s) {
			return c.cat
		}
	}
	return ""
}

// ipMatches returns dotted quads that are not part of a longer number run,
// version string or ASN.1 OID (2.5.4.10, 1.3.6.1...).
func ipMatches(s string) []string {
	var out []string
	for _, loc := range ipRe.FindAllStringIndex(s, 8) {
		a, b := loc[0], loc[1]
		if a > 0 && (s[a-1] == '.' || s[a-1] >= '0' && s[a-1] <= '9') {
			continue
		}
		if b < len(s) && (s[b] == '.' || s[b] >= '0' && s[b] <= '9') {
			continue
		}
		m := s[a:b]
		if strings.HasPrefix(m, "1.3.6.") || strings.HasPrefix(m, "2.5.") || strings.HasPrefix(m, "0.") {
			continue
		}
		out = append(out, m)
	}
	return out
}

var ipRe = classifiers[2].re

// Classify groups interesting strings by category, at most perCat each.
func Classify(values []string, perCat int) map[string][]string {
	out := map[string][]string{}
	seen := map[string]bool{}
	add := func(cat, v string) {
		if seen[v] || len(out[cat]) >= perCat {
			return
		}
		seen[v] = true
		if len(v) > 300 {
			v = v[:300] + "…"
		}
		out[cat] = append(out[cat], v)
	}
	for _, v := range values {
		v = strings.TrimSpace(v)
		if len(v) < 4 || seen[v] {
			continue
		}
		if len(v) > blobLen {
			for _, c := range classifiers {
				if !blobCats[c.cat] {
					continue
				}
				var ms []string
				if c.cat == "ip" {
					ms = ipMatches(v)
				} else {
					ms = c.re.FindAllString(v, 8)
				}
				for _, m := range ms {
					add(c.cat, strings.TrimSpace(m))
				}
			}
			continue
		}
		cat := Category(v)
		if cat == "" || cat == "format" || cat == "debug" && len(v) > 120 {
			continue
		}
		add(cat, v)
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
		if len(s.Value) > blobLen {
			s.Value = snippet(s.Value, q, cat)
		}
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

// snippet cuts a long run of joined strings down to the part around the
// search match or the category match, so results stay readable.
func snippet(v, q, cat string) string {
	a, b := -1, -1
	if q != "" {
		if i := strings.Index(strings.ToLower(v), q); i >= 0 {
			a, b = i, i+len(q)
		}
	}
	if a < 0 && cat != "" {
		for _, c := range classifiers {
			if c.cat != cat {
				continue
			}
			if cat == "ip" {
				if ms := ipMatches(v); len(ms) > 0 {
					i := strings.Index(v, ms[0])
					a, b = i, i+len(ms[0])
				}
			} else if loc := c.re.FindStringIndex(v); loc != nil {
				a, b = loc[0], loc[1]
			}
		}
	}
	if a < 0 {
		a, b = 0, 0
	}
	from, to := max(0, a-60), min(len(v), b+60)
	out := v[from:to]
	if from > 0 {
		out = "…" + out
	}
	if to < len(v) {
		out += "…"
	}
	return out
}
