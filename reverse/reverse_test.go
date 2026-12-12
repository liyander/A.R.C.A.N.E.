package reverse

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestEntropy(t *testing.T) {
	if e := Entropy([]byte("aaaaaaaa")); e != 0 {
		t.Errorf("uniform data entropy = %v", e)
	}
	all := make([]byte, 256)
	for i := range all {
		all[i] = byte(i)
	}
	if e := Entropy(all); e != 8 {
		t.Errorf("all-bytes entropy = %v, want 8", e)
	}
}

func TestExtractAndClassifyStrings(t *testing.T) {
	data := []byte("\x00\x01https://api.example.com/v1/login\x00\x02\x03AKIAABCDEFGHIJKLMNOP\x00ab\x00")
	// a UTF-16LE string
	for _, c := range "C:\\Windows\\Temp\\x.dll" {
		data = append(data, byte(c), 0)
	}
	strs := ExtractStrings(data, 5, 100)
	var vals []string
	for _, s := range strs {
		vals = append(vals, s.Value)
	}
	joined := strings.Join(vals, "|")
	if !strings.Contains(joined, "https://api.example.com/v1/login") || !strings.Contains(joined, `C:\Windows\Temp\x.dll`) {
		t.Fatalf("strings: %q", vals)
	}
	if strings.Contains(joined, "|ab|") {
		t.Error("short string should be skipped")
	}
	c := Classify(vals, 10)
	if len(c["url"]) != 1 || len(c["secret"]) != 1 || len(c["path"]) != 1 {
		t.Errorf("classify: %v", c)
	}
	rows, total := FilterStrings(strs, "api.", "", 0, 10)
	if total != 1 || rows[0].Category != "url" {
		t.Errorf("filter: %v %d", rows, total)
	}
}

func TestHexDump(t *testing.T) {
	d := HexDump([]byte("ABCDEFGHIJKLMNOPQR"), 0, 18)
	if !strings.HasPrefix(d, "00000000  41 42 43") || !strings.Contains(d, "|ABCDEFGHIJKLMNOP|") {
		t.Errorf("dump:\n%s", d)
	}
}

// The test binary itself is a real native executable (PE on Windows, ELF on
// Linux, Mach-O on macOS), so it exercises parsing, Go build info, function
// recovery and disassembly on every platform.
func TestAnalyzeSelf(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Skip(err)
	}
	r, err := Analyze(exe)
	if err != nil {
		t.Fatal(err)
	}
	if r.Format != "ELF" && r.Format != "PE" && r.Format != "Mach-O" {
		t.Fatalf("format %q", r.Format)
	}
	if r.Language != "Go" || r.Compiler["go_version"] == "" {
		t.Errorf("language %q compiler %v", r.Language, r.Compiler)
	}
	if len(r.Sections) == 0 || r.FuncCount == 0 {
		t.Errorf("sections %d funcs %d", len(r.Sections), r.FuncCount)
	}
	if !r.CanDisasm {
		t.Skip("no disassembler for " + r.Arch)
	}
	data, _ := os.ReadFile(exe)
	fns, total, err := Functions(data, "reverse.TestAnalyzeSelf", 5)
	if err != nil || total == 0 {
		t.Fatalf("functions: %v total=%d", err, total)
	}
	d, err := Disassemble(data, fns[0].Name, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Instructions) < 5 || len(d.Calls) == 0 {
		t.Errorf("disassembly too small: %d instructions, calls %v", len(d.Instructions), d.Calls)
	}
	if _, err := Disassemble(data, "entry", 10); err != nil {
		t.Errorf("entry: %v", err)
	}
	// Branch targets inside a function are written and resolved as name+0xoff.
	mid := d.Instructions[2].Addr
	d2, err := Disassemble(data, fmt.Sprintf("%s+0x%x", fns[0].Name, mid-d.Start), 5)
	if err != nil || d2.Start != mid {
		t.Errorf("name+offset: %v start=%#x want %#x", err, d2.Start, mid)
	}
}

func TestAXMLRejectsText(t *testing.T) {
	if _, err := ParseAXML([]byte("<manifest/>")); err == nil {
		t.Error("plain XML should be rejected")
	}
}
