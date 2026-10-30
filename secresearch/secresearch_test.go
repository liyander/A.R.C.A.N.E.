package secresearch

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestScanSourceFindsMemorySafetyClasses(t *testing.T) {
	dir := t.TempDir()
	src := `#include <string.h>
#include <stdlib.h>
#include <stdio.h>
void f(char *in) {
    char buf[16];
    strcpy(buf, in);            // overflow
    char *p = malloc(8);
    free(p);
    free(p);                    // double-free / UAF
    printf(in);                 // format string
    system(in);                 // command injection
}
`
	if err := os.WriteFile(filepath.Join(dir, "vuln.c"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	obs, files, err := ScanSource(dir)
	if err != nil {
		t.Fatal(err)
	}
	if files != 1 {
		t.Fatalf("files = %d, want 1", files)
	}
	want := map[string]bool{"buffer-overflow": false, "use-after-free": false, "format-string": false, "command-injection": false}
	for _, o := range obs {
		if _, ok := want[o.Category]; ok {
			want[o.Category] = true
		}
		if o.CWE == "" || o.Mitigation == "" {
			t.Errorf("observation %q missing CWE or mitigation", o.Title)
		}
	}
	for cat, found := range want {
		if !found {
			t.Errorf("did not detect %q", cat)
		}
	}
	// Most-severe-first ordering: command injection (critical) before the rest.
	if len(obs) > 0 && obs[0].Severity != SevCritical {
		t.Errorf("first observation severity = %q, want critical", obs[0].Severity)
	}
}

func TestScanSourceSkipsComments(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "c.c"), []byte("// strcpy(a,b) in a comment is ignored\nint x;\n"), 0o644)
	obs, _, err := ScanSource(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(obs) != 0 {
		t.Fatalf("got %d observations from a comment-only hit, want 0", len(obs))
	}
}

// buildELF compiles a tiny program with the given flags, skipping the test if
// the toolchain is unavailable.
func buildELF(t *testing.T, flags ...string) string {
	t.Helper()
	cc, err := exec.LookPath("cc")
	if err != nil {
		if cc, err = exec.LookPath("gcc"); err != nil {
			t.Skip("no C compiler available")
		}
	}
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "m.c")
	os.WriteFile(srcPath, []byte("int main(){return 0;}\n"), 0o644)
	out := filepath.Join(dir, "m")
	args := append([]string{srcPath, "-o", out}, flags...)
	if b, err := exec.Command(cc, args...).CombinedOutput(); err != nil {
		t.Skipf("compile failed (%v): %s", err, b)
	}
	return out
}

func TestAnalyzeELFHardened(t *testing.T) {
	bin := buildELF(t, "-fstack-protector-all", "-pie", "-fPIE", "-Wl,-z,relro,-z,now", "-D_FORTIFY_SOURCE=2", "-O2")
	p, err := AnalyzeBinary(bin)
	if err != nil {
		t.Fatal(err)
	}
	if p.Format != "elf" || p.Bits == 0 {
		t.Fatalf("bad profile: %+v", p)
	}
	if !p.NX {
		t.Error("expected NX on a modern toolchain")
	}
	if !p.PIE {
		t.Error("expected PIE with -pie")
	}
	if p.RELRO != "full" {
		t.Errorf("RELRO = %q, want full", p.RELRO)
	}
	if !p.Canary {
		t.Error("expected canary with -fstack-protector-all")
	}
}

func TestAnalyzeELFUnhardenedProducesObservations(t *testing.T) {
	bin := buildELF(t, "-no-pie", "-fno-stack-protector", "-Wl,-z,norelro")
	p, err := AnalyzeBinary(bin)
	if err != nil {
		t.Fatal(err)
	}
	if p.PIE {
		t.Error("expected no PIE with -no-pie")
	}
	obs := BinaryObservations(p)
	var gotNoPIE, gotNoCanary bool
	for _, o := range obs {
		switch o.Category {
		case "no-pie":
			gotNoPIE = true
		case "no-canary":
			gotNoCanary = true
		}
	}
	if !gotNoPIE {
		t.Error("expected a no-pie observation")
	}
	if !gotNoCanary {
		t.Error("expected a no-canary observation")
	}
}

func TestIsBinaryRejectsSource(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "x.c")
	os.WriteFile(f, []byte("int main(){}\n"), 0o644)
	if IsBinary(f) {
		t.Error("source file misdetected as binary")
	}
}
