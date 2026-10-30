package secresearch

import (
	"debug/elf"
	"debug/pe"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// AnalyzeBinary reverse-engineers a compiled artifact's hardening posture from
// its headers and symbols — the exploitation surface a security review needs:
// which anti-exploitation mitigations (NX/DEP, PIE/ASLR, RELRO, stack canary,
// FORTIFY) are present, and whether symbols were stripped. It reads metadata
// only; it does not execute the file.
func AnalyzeBinary(path string) (*BinaryProfile, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	magic := make([]byte, 4)
	if _, err := f.ReadAt(magic, 0); err != nil {
		return nil, fmt.Errorf("read header: %w", err)
	}
	name := filepath.Base(path)
	switch {
	case string(magic) == "\x7fELF":
		return analyzeELF(path, name)
	case string(magic[:2]) == "MZ":
		return analyzePE(path, name)
	case string(magic) == "\xcf\xfa\xed\xfe" || string(magic) == "\xfe\xed\xfa\xcf":
		return &BinaryProfile{Name: name, Format: "macho"}, nil
	default:
		return nil, fmt.Errorf("unrecognized binary format")
	}
}

// IsBinary reports whether path looks like an analyzable executable/object.
func IsBinary(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	magic := make([]byte, 4)
	if _, err := f.ReadAt(magic, 0); err != nil {
		return false
	}
	return string(magic) == "\x7fELF" || string(magic[:2]) == "MZ" ||
		string(magic) == "\xcf\xfa\xed\xfe" || string(magic) == "\xfe\xed\xfa\xcf"
}

func analyzeELF(path, name string) (*BinaryProfile, error) {
	ef, err := elf.Open(path)
	if err != nil {
		return nil, err
	}
	defer ef.Close()

	p := &BinaryProfile{Name: name, Format: "elf"}
	switch ef.Class {
	case elf.ELFCLASS32:
		p.Bits = 32
	case elf.ELFCLASS64:
		p.Bits = 64
	}
	p.Arch = elfArch(ef.Machine)
	p.PIE = ef.Type == elf.ET_DYN // position-independent executable → ASLR of the image

	// NX: a PT_GNU_STACK program header without the execute flag means a
	// non-executable stack. Absence of the header means the old default
	// (executable stack).
	nxSeen := false
	hasBindNow := false
	hasRelroSeg := false
	for _, prog := range ef.Progs {
		switch prog.Type {
		case elf.PT_GNU_STACK:
			nxSeen = true
			p.NX = prog.Flags&elf.PF_X == 0
		case elf.PT_GNU_RELRO:
			hasRelroSeg = true
		}
	}
	if !nxSeen {
		p.NX = false
	}

	// RELRO: GNU_RELRO segment = partial; add BIND_NOW (DF_BIND_NOW / DF_1_NOW)
	// = full RELRO (GOT mapped read-only after resolution).
	if ds := ef.SectionByType(elf.SHT_DYNAMIC); ds != nil {
		if vals, err := ef.DynValue(elf.DT_FLAGS); err == nil {
			for _, v := range vals {
				if v&uint64(elf.DF_BIND_NOW) != 0 {
					hasBindNow = true
				}
			}
		}
		if vals, err := ef.DynValue(elf.DT_FLAGS_1); err == nil {
			for _, v := range vals {
				if v&uint64(elf.DF_1_NOW) != 0 {
					hasBindNow = true
				}
			}
		}
	}
	switch {
	case hasRelroSeg && hasBindNow:
		p.RELRO = "full"
	case hasRelroSeg:
		p.RELRO = "partial"
	default:
		p.RELRO = "none"
	}

	// Canary / FORTIFY / static / stripped from the symbol tables.
	p.StaticLink = ef.SectionByType(elf.SHT_DYNAMIC) == nil
	syms := elfSymbolNames(ef)
	if len(syms) == 0 {
		p.Stripped = true
	}
	for s := range syms {
		if s == "__stack_chk_fail" || s == "__stack_chk_guard" {
			p.Canary = true
		}
		if strings.HasSuffix(s, "_chk") && strings.Contains(s, "__") {
			p.Fortify = true
		}
	}
	return p, nil
}

func elfSymbolNames(ef *elf.File) map[string]struct{} {
	out := map[string]struct{}{}
	add := func(ss []elf.Symbol) {
		for _, s := range ss {
			if s.Name != "" {
				out[s.Name] = struct{}{}
			}
		}
	}
	if ss, err := ef.Symbols(); err == nil {
		add(ss)
	}
	if ss, err := ef.DynamicSymbols(); err == nil {
		add(ss)
	}
	return out
}

func elfArch(m elf.Machine) string {
	switch m {
	case elf.EM_X86_64:
		return "amd64"
	case elf.EM_386:
		return "386"
	case elf.EM_AARCH64:
		return "arm64"
	case elf.EM_ARM:
		return "arm"
	case elf.EM_RISCV:
		return "riscv"
	case elf.EM_MIPS:
		return "mips"
	default:
		return strings.ToLower(strings.TrimPrefix(m.String(), "EM_"))
	}
}

func analyzePE(path, name string) (*BinaryProfile, error) {
	pf, err := pe.Open(path)
	if err != nil {
		return nil, err
	}
	defer pf.Close()
	p := &BinaryProfile{Name: name, Format: "pe"}

	var characteristics uint16
	var dllChar uint16
	switch oh := pf.OptionalHeader.(type) {
	case *pe.OptionalHeader64:
		p.Bits = 64
		p.Arch = "amd64"
		dllChar = oh.DllCharacteristics
	case *pe.OptionalHeader32:
		p.Bits = 32
		p.Arch = "386"
		dllChar = oh.DllCharacteristics
	}
	characteristics = pf.FileHeader.Characteristics
	const (
		dynamicBase = 0x0040 // ASLR
		nxCompat    = 0x0100 // DEP
		guardCF     = 0x4000 // Control Flow Guard
		relocStrip  = 0x0001 // IMAGE_FILE_RELOCS_STRIPPED
	)
	p.PIE = dllChar&dynamicBase != 0 && characteristics&relocStrip == 0 // ASLR usable
	p.NX = dllChar&nxCompat != 0
	if dllChar&guardCF != 0 {
		p.Canary = true // CFG is the closest PE analogue we surface
	}
	p.RELRO = "n/a"
	p.Stripped = pf.Symbols == nil || len(pf.Symbols) == 0
	return p, nil
}

// BinaryObservations turns a profile into severity-ranked observations about
// missing mitigations, so the binary posture shows up alongside source findings.
func BinaryObservations(p *BinaryProfile) []Observation {
	var obs []Observation
	add := func(cat, cwe, sev, title, detail, exploit, fix string) {
		obs = append(obs, Observation{
			Kind: KindBinary, Category: cat, CWE: cwe, Severity: sev,
			Title: title, Detail: detail, File: p.Name, Exploit: exploit, Mitigation: fix,
		})
	}
	if p.Format == "macho" {
		return obs
	}
	if !p.NX {
		add("no-nx", "CWE-119", SevHigh, "No NX / DEP (executable stack or heap)",
			"The binary does not mark the stack non-executable, so injected shellcode on the stack can run directly.",
			"Classic 'jump to shellcode on the stack' works without any ROP.",
			"Link without an executable stack (drop -z execstack); modern toolchains default to NX.")
	}
	if !p.PIE {
		sev := SevMedium
		if !p.NX {
			sev = SevHigh
		}
		add("no-pie", "CWE-'ASLR'", sev, "No PIE — image not randomized (weak ASLR)",
			"The executable loads at a fixed base, so the addresses of its code and GOT are known in advance. ASLR only randomizes libraries, not the main image.",
			"Fixed .text gives ready ROP/ret2plt gadgets without an info leak; the attacker needs no address-leak primitive to defeat ASLR for the main image.",
			"Compile and link position-independent: -fPIE -pie (full ASLR of the image).")
	}
	switch p.RELRO {
	case "none":
		add("no-relro", "CWE-'GOT-overwrite'", SevMedium, "No RELRO (GOT is writable)",
			"Relocations are not read-only, so the Global Offset Table stays writable at runtime.",
			"A single write primitive can overwrite a GOT entry to redirect a library call to attacker-chosen code.",
			"Link with -Wl,-z,relro,-z,now for full RELRO.")
	case "partial":
		add("partial-relro", "CWE-'GOT-overwrite'", SevLow, "Partial RELRO (GOT still lazily bound)",
			"RELRO is on but lazy binding leaves the .got.plt writable.",
			"The PLT GOT remains a target for a write primitive until it is resolved.",
			"Add -z now (BIND_NOW) for full RELRO.")
	}
	if !p.Canary {
		add("no-canary", "CWE-121", SevMedium, "No stack canary",
			"No stack-smashing protector was detected, so a linear stack overflow can overwrite the saved return address undetected.",
			"A stack buffer overflow reaches the return address with no canary to catch it.",
			"Build with -fstack-protector-strong (or -all).")
	}
	if p.Stripped {
		add("stripped", "", SevInfo, "Symbols stripped",
			"The symbol table was removed. This is informational — it slows analysis but is not itself a weakness.",
			"", "No action needed; noted for context.")
	}
	SortObservations(obs)
	return obs
}

// ScanBinaries finds and profiles executables under root (bounded).
func ScanBinaries(root string, limit int) ([]BinaryProfile, []Observation) {
	var profiles []BinaryProfile
	var obs []Observation
	count := 0
	_ = filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			if err == nil && info != nil && info.IsDir() && skipDirs[info.Name()] && p != root {
				return filepath.SkipDir
			}
			return nil
		}
		if count >= limit {
			return filepath.SkipDir
		}
		if info.Size() < 4 || info.Size() > 512<<20 {
			return nil
		}
		if !IsBinary(p) {
			return nil
		}
		prof, err := AnalyzeBinary(p)
		if err != nil {
			return nil
		}
		count++
		profiles = append(profiles, *prof)
		obs = append(obs, BinaryObservations(prof)...)
		return nil
	})
	return profiles, obs
}
