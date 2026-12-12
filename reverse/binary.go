// Package reverse is a static reverse-engineering engine: it identifies a file,
// reads its headers, sections, imports, exports and hardening flags, extracts and
// classifies strings, disassembles code (x86, x86-64, ARM, ARM64), and unpacks
// Android APKs (manifest, DEX strings, native libraries, frameworks). It never
// executes the file. Everything is pure Go, so it works the same on every OS.
package reverse

import (
	"bytes"
	"crypto/md5"  //nolint:gosec // file identification hash, not security
	"crypto/sha1" //nolint:gosec // file identification hash, not security
	"crypto/sha256"
	"debug/buildinfo"
	"debug/elf"
	"debug/gosym"
	"debug/macho"
	"debug/pe"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
)

// MaxFileSize caps what is read into memory.
const MaxFileSize = 256 << 20

// Section is one section (or segment) of an executable.
type Section struct {
	Name    string  `json:"name"`
	Addr    uint64  `json:"addr"`
	Offset  uint64  `json:"offset"`
	Size    uint64  `json:"size"`
	Entropy float64 `json:"entropy"`
	Flags   string  `json:"flags"`
}

// Import is one imported function, grouped by library.
type Import struct {
	Library   string   `json:"library"`
	Functions []string `json:"functions"`
}

// Function is a named code location.
type Function struct {
	Name string `json:"name"`
	Addr uint64 `json:"addr"`
	Size uint64 `json:"size"`
}

// Report is the full static analysis of one file.
type Report struct {
	Path        string              `json:"path"`
	Name        string              `json:"name"`
	Size        int64               `json:"size"`
	MD5         string              `json:"md5"`
	SHA1        string              `json:"sha1"`
	SHA256      string              `json:"sha256"`
	Format      string              `json:"format"` // ELF, PE, Mach-O, APK, JAR, DEX, ZIP, data
	Kind        string              `json:"kind"`   // executable, shared library, object, ...
	Arch        string              `json:"arch"`
	Bits        int                 `json:"bits"`
	Endian      string              `json:"endian"`
	Entry       uint64              `json:"entry"`
	ImageBase   uint64              `json:"image_base,omitempty"`
	Language    string              `json:"language,omitempty"` // Go, Rust, .NET, C/C++ ...
	Compiler    map[string]string   `json:"compiler,omitempty"` // Go build info and similar
	Stripped    bool                `json:"stripped"`
	Packed      string              `json:"packed,omitempty"` // reason it looks packed
	Entropy     float64             `json:"entropy"`
	Security    map[string]string   `json:"security,omitempty"`
	Sections    []Section           `json:"sections"`
	Imports     []Import            `json:"imports"`
	Exports     []string            `json:"exports"`
	Libraries   []string            `json:"libraries"`
	FuncCount   int                 `json:"function_count"`
	Notes       []string            `json:"notes"`
	Interesting map[string][]string `json:"interesting"`
	APK         *APKInfo            `json:"apk,omitempty"`
	Archive     *ArchiveInfo        `json:"archive,omitempty"`
	CanDisasm   bool                `json:"can_disassemble"`
}

// ReadFile reads a file with the size cap.
func ReadFile(path string) ([]byte, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if fi.IsDir() {
		return nil, errors.New("path is a directory")
	}
	if fi.Size() > MaxFileSize {
		return nil, fmt.Errorf("file is %d MB; the limit is %d MB", fi.Size()>>20, MaxFileSize>>20)
	}
	return os.ReadFile(path)
}

// Entropy is the Shannon entropy of b in bits per byte (0-8).
func Entropy(b []byte) float64 {
	if len(b) == 0 {
		return 0
	}
	var counts [256]int
	for _, c := range b {
		counts[c]++
	}
	var e float64
	n := float64(len(b))
	for _, c := range counts {
		if c == 0 {
			continue
		}
		p := float64(c) / n
		e -= p * math.Log2(p)
	}
	return math.Round(e*100) / 100
}

func sniff(data []byte) string {
	switch {
	case bytes.HasPrefix(data, []byte("\x7fELF")):
		return "ELF"
	case bytes.HasPrefix(data, []byte("MZ")):
		return "PE"
	case len(data) >= 4 && (binary.LittleEndian.Uint32(data) == 0xfeedface || binary.LittleEndian.Uint32(data) == 0xfeedfacf ||
		binary.BigEndian.Uint32(data) == 0xfeedface || binary.BigEndian.Uint32(data) == 0xfeedfacf):
		return "Mach-O"
	case len(data) >= 4 && (binary.BigEndian.Uint32(data) == 0xcafebabe && len(data) > 8 && binary.BigEndian.Uint32(data[4:]) < 40):
		return "Mach-O (universal)"
	case bytes.HasPrefix(data, []byte{0xca, 0xfe, 0xba, 0xbe}):
		return "Java class"
	case bytes.HasPrefix(data, []byte("dex\n")):
		return "DEX"
	case bytes.HasPrefix(data, []byte("PK\x03\x04")):
		return "ZIP"
	}
	return "data"
}

// Analyze runs the full static analysis of the file at path.
func Analyze(path string) (*Report, error) {
	data, err := ReadFile(path)
	if err != nil {
		return nil, err
	}
	return AnalyzeBytes(path, data)
}

// AnalyzeBytes analyzes data that was read from path.
func AnalyzeBytes(path string, data []byte) (*Report, error) {
	r := &Report{Path: path, Size: int64(len(data)), Format: sniff(data), Sections: []Section{}, Imports: []Import{}, Exports: []string{}, Libraries: []string{}, Notes: []string{}}
	if i := strings.LastIndexAny(path, `/\`); i >= 0 {
		r.Name = path[i+1:]
	} else {
		r.Name = path
	}
	m := md5.Sum(data)   //nolint:gosec
	s1 := sha1.Sum(data) //nolint:gosec
	s2 := sha256.Sum256(data)
	r.MD5, r.SHA1, r.SHA256 = hex.EncodeToString(m[:]), hex.EncodeToString(s1[:]), hex.EncodeToString(s2[:])
	r.Entropy = Entropy(data)

	var err error
	switch r.Format {
	case "ELF":
		err = analyzeELF(r, data)
	case "PE":
		err = analyzePE(r, data)
	case "Mach-O":
		err = analyzeMachO(r, data)
	case "ZIP":
		err = analyzeZip(r, data)
	case "DEX":
		r.Kind = "Android Dalvik bytecode"
		strs, classes := dexStrings(data)
		r.Notes = append(r.Notes, fmt.Sprintf("%d classes, %d strings", classes, len(strs)))
		r.Interesting = Classify(strs, 60)
	case "Java class":
		r.Kind = "Java class file"
		r.Notes = append(r.Notes, "Decompile with a Java decompiler (CFR, Procyon, JD-GUI) for source.")
	}
	if err != nil {
		r.Notes = append(r.Notes, "Header parsing failed: "+err.Error())
	}
	if r.Interesting == nil {
		strs := ExtractStrings(data, 6, 200000)
		vals := make([]string, 0, len(strs))
		for _, s := range strs {
			vals = append(vals, s.Value)
		}
		r.Interesting = Classify(vals, 60)
	}
	detectPacking(r)
	return r, nil
}

func detectPacking(r *Report) {
	for _, s := range r.Sections {
		n := strings.ToLower(s.Name)
		if strings.HasPrefix(n, "upx") || n == ".aspack" || n == ".petite" || n == ".mpress1" || n == ".themida" || n == ".vmp0" || n == ".enigma1" {
			r.Packed = "section " + s.Name + " is typical of a packer/protector"
			return
		}
	}
	if r.Format == "ELF" || r.Format == "PE" || r.Format == "Mach-O" {
		for _, s := range r.Sections {
			if s.Size > 4096 && s.Entropy >= 7.4 && strings.Contains(s.Flags, "x") {
				r.Packed = fmt.Sprintf("executable section %s has entropy %.2f (compressed or encrypted code)", s.Name, s.Entropy)
				return
			}
		}
		if r.Entropy >= 7.6 {
			r.Packed = fmt.Sprintf("whole-file entropy %.2f", r.Entropy)
		}
	}
}

func sectionEntropy(data []byte, off, size uint64) float64 {
	if off >= uint64(len(data)) || size == 0 {
		return 0
	}
	end := off + size
	if end > uint64(len(data)) {
		end = uint64(len(data))
	}
	return Entropy(data[off:end])
}

func goInfo(r *Report, data []byte) {
	bi, err := buildinfo.Read(bytes.NewReader(data))
	if err != nil {
		return
	}
	r.Language = "Go"
	r.Compiler = map[string]string{"go_version": bi.GoVersion, "module": bi.Main.Path, "module_version": bi.Main.Version}
	if bi.Path != "" {
		r.Compiler["main_package"] = bi.Path
	}
	deps := []string{}
	for _, d := range bi.Deps {
		deps = append(deps, d.Path+"@"+d.Version)
	}
	if len(deps) > 0 {
		sort.Strings(deps)
		if len(deps) > 40 {
			deps = append(deps[:40], fmt.Sprintf("… %d more", len(deps)-40))
		}
		r.Compiler["dependencies"] = strings.Join(deps, ", ")
	}
	for _, s := range bi.Settings {
		switch s.Key {
		case "vcs.revision", "vcs.time", "GOOS", "GOARCH", "-ldflags", "CGO_ENABLED":
			r.Compiler[s.Key] = s.Value
		}
	}
}

// ── ELF ──────────────────────────────────────────────────────────────────────

func elfArch(m elf.Machine) string {
	switch m {
	case elf.EM_X86_64:
		return "x86-64"
	case elf.EM_386:
		return "x86"
	case elf.EM_AARCH64:
		return "arm64"
	case elf.EM_ARM:
		return "arm"
	case elf.EM_MIPS:
		return "mips"
	case elf.EM_RISCV:
		return "riscv"
	case elf.EM_PPC64:
		return "ppc64"
	}
	return strings.ToLower(strings.TrimPrefix(m.String(), "EM_"))
}

func analyzeELF(r *Report, data []byte) error {
	f, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer f.Close()
	r.Arch = elfArch(f.Machine)
	r.Bits = map[elf.Class]int{elf.ELFCLASS32: 32, elf.ELFCLASS64: 64}[f.Class]
	r.Endian = strings.ToLower(strings.TrimSuffix(strings.TrimPrefix(f.Data.String(), "ELFDATA2"), ""))
	r.Endian = map[string]string{"lsb": "little", "msb": "big"}[r.Endian]
	r.Entry = f.Entry
	switch f.Type {
	case elf.ET_EXEC:
		r.Kind = "executable"
	case elf.ET_DYN:
		r.Kind = "shared object / PIE executable"
	case elf.ET_REL:
		r.Kind = "relocatable object"
	case elf.ET_CORE:
		r.Kind = "core dump"
	}
	for _, s := range f.Sections {
		if s.Type == elf.SHT_NULL {
			continue
		}
		flags := ""
		if s.Flags&elf.SHF_ALLOC != 0 {
			flags += "r"
		}
		if s.Flags&elf.SHF_WRITE != 0 {
			flags += "w"
		}
		if s.Flags&elf.SHF_EXECINSTR != 0 {
			flags += "x"
		}
		ent := 0.0
		if s.Type != elf.SHT_NOBITS {
			ent = sectionEntropy(data, s.Offset, s.Size)
		}
		r.Sections = append(r.Sections, Section{Name: s.Name, Addr: s.Addr, Offset: s.Offset, Size: s.Size, Entropy: ent, Flags: flags})
	}
	libs, _ := f.ImportedLibraries()
	r.Libraries = append(r.Libraries, libs...)
	syms, _ := f.ImportedSymbols()
	byLib := map[string][]string{}
	for _, s := range syms {
		lib := s.Library
		if lib == "" {
			lib = "(dynamic)"
		}
		byLib[lib] = append(byLib[lib], s.Name)
	}
	for lib, fns := range byLib {
		sort.Strings(fns)
		r.Imports = append(r.Imports, Import{Library: lib, Functions: fns})
	}
	sort.Slice(r.Imports, func(i, j int) bool { return r.Imports[i].Library < r.Imports[j].Library })
	dyn, _ := f.DynamicSymbols()
	for _, s := range dyn {
		if s.Section != elf.SHN_UNDEF && elf.ST_TYPE(s.Info) == elf.STT_FUNC && s.Value != 0 {
			r.Exports = append(r.Exports, s.Name)
		}
	}
	sort.Strings(r.Exports)
	_, symErr := f.Symbols()
	r.Stripped = symErr != nil
	r.FuncCount = len(elfFunctions(f, data))

	// hardening
	sec := map[string]string{}
	nx, relro, bindNow := "disabled", "none", false
	for _, p := range f.Progs {
		switch p.Type {
		case elf.PT_GNU_STACK:
			if p.Flags&elf.PF_X == 0 {
				nx = "enabled"
			}
		case elf.PT_GNU_RELRO:
			relro = "partial"
		}
	}
	if ds, err := f.DynValue(elf.DT_FLAGS); err == nil {
		for _, v := range ds {
			if elf.DynFlag(v)&elf.DF_BIND_NOW != 0 {
				bindNow = true
			}
		}
	}
	if ds, err := f.DynValue(elf.DT_FLAGS_1); err == nil {
		for _, v := range ds {
			if elf.DynFlag1(v)&elf.DF_1_NOW != 0 {
				bindNow = true
			}
		}
	}
	if ds, err := f.DynValue(elf.DT_BIND_NOW); err == nil && len(ds) > 0 {
		bindNow = true
	}
	if relro == "partial" && bindNow {
		relro = "full"
	}
	sec["NX"] = nx
	sec["RELRO"] = relro
	if f.Type == elf.ET_DYN {
		sec["PIE"] = "enabled"
	} else {
		sec["PIE"] = "disabled"
	}
	canary, fortify := "not found", "not found"
	for _, s := range syms {
		if s.Name == "__stack_chk_fail" || s.Name == "__stack_chk_guard" {
			canary = "enabled"
		}
		if strings.HasSuffix(s.Name, "_chk") && strings.HasPrefix(s.Name, "__") {
			fortify = "enabled"
		}
	}
	sec["Stack canary"] = canary
	sec["FORTIFY_SOURCE"] = fortify
	r.Security = sec

	goInfo(r, data)
	if r.Language == "" {
		r.Language = guessLanguage(data, r.Imports)
	}
	r.CanDisasm = r.Arch == "x86-64" || r.Arch == "x86" || r.Arch == "arm64" || r.Arch == "arm"
	return nil
}

func guessLanguage(data []byte, imps []Import) string {
	switch {
	case bytes.Contains(data, []byte("/rustc/")) || bytes.Contains(data, []byte("rust_panic")) || bytes.Contains(data, []byte("RUST_BACKTRACE")):
		return "Rust"
	case bytes.Contains(data, []byte("Nim")) && bytes.Contains(data, []byte("nimMain")):
		return "Nim"
	}
	for _, im := range imps {
		l := strings.ToLower(im.Library)
		if strings.Contains(l, "libstdc++") || strings.Contains(l, "libc++") || strings.HasPrefix(l, "msvcp") {
			return "C++"
		}
		if strings.Contains(l, "python") {
			return "Python (embedded / frozen)"
		}
	}
	if bytes.Contains(data, []byte("PyInstaller")) || bytes.Contains(data, []byte("_MEIPASS")) {
		return "Python (PyInstaller)"
	}
	return "C/C++ (likely)"
}

func elfFunctions(f *elf.File, data []byte) []Function {
	seen := map[uint64]bool{}
	out := []Function{}
	add := func(syms []elf.Symbol) {
		for _, s := range syms {
			if elf.ST_TYPE(s.Info) != elf.STT_FUNC || s.Value == 0 || s.Section == elf.SHN_UNDEF || seen[s.Value] {
				continue
			}
			seen[s.Value] = true
			out = append(out, Function{Name: s.Name, Addr: s.Value, Size: s.Size})
		}
	}
	if syms, err := f.Symbols(); err == nil {
		add(syms)
	}
	if syms, err := f.DynamicSymbols(); err == nil {
		add(syms)
	}
	if len(out) == 0 {
		out = append(out, goFunctions(data, f.Section(".gopclntab"), f.Section(".text"))...)
	}
	return out
}

// goFunctions recovers function names from the Go pclntab, which survives stripping.
func goFunctions(_ []byte, pcln, text *elf.Section) []Function {
	if pcln == nil || text == nil {
		return nil
	}
	b, err := pcln.Data()
	if err != nil {
		return nil
	}
	tab, err := gosym.NewTable(nil, gosym.NewLineTable(b, text.Addr))
	if err != nil {
		return nil
	}
	out := make([]Function, 0, len(tab.Funcs))
	for _, fn := range tab.Funcs {
		out = append(out, Function{Name: fn.Name, Addr: fn.Entry, Size: fn.End - fn.Entry})
	}
	return out
}

// ── PE ───────────────────────────────────────────────────────────────────────

func peArch(m uint16) string {
	switch m {
	case pe.IMAGE_FILE_MACHINE_AMD64:
		return "x86-64"
	case pe.IMAGE_FILE_MACHINE_I386:
		return "x86"
	case pe.IMAGE_FILE_MACHINE_ARM64:
		return "arm64"
	case pe.IMAGE_FILE_MACHINE_ARMNT, pe.IMAGE_FILE_MACHINE_ARM:
		return "arm"
	}
	return fmt.Sprintf("0x%x", m)
}

type peInfo struct {
	f         *pe.File
	imageBase uint64
	is64      bool
	dirs      []pe.DataDirectory
	dllChars  uint16
	entry     uint64
}

func openPE(data []byte) (*peInfo, error) {
	f, err := pe.NewFile(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	p := &peInfo{f: f}
	switch oh := f.OptionalHeader.(type) {
	case *pe.OptionalHeader64:
		p.is64, p.imageBase, p.dirs, p.dllChars, p.entry = true, oh.ImageBase, oh.DataDirectory[:oh.NumberOfRvaAndSizes], oh.DllCharacteristics, uint64(oh.AddressOfEntryPoint)
	case *pe.OptionalHeader32:
		p.imageBase, p.dirs, p.dllChars, p.entry = uint64(oh.ImageBase), oh.DataDirectory[:oh.NumberOfRvaAndSizes], oh.DllCharacteristics, uint64(oh.AddressOfEntryPoint)
	default:
		return nil, errors.New("PE file without an optional header (object file?)")
	}
	return p, nil
}

func (p *peInfo) rvaToOff(rva uint32) (uint32, bool) {
	for _, s := range p.f.Sections {
		size := s.VirtualSize
		if s.Size > size {
			size = s.Size
		}
		if rva >= s.VirtualAddress && rva < s.VirtualAddress+size {
			off := rva - s.VirtualAddress + s.Offset
			return off, true
		}
	}
	return 0, false
}

func cstr(data []byte, off uint32) string {
	if int(off) >= len(data) {
		return ""
	}
	end := bytes.IndexByte(data[off:], 0)
	if end < 0 || end > 512 {
		end = min(512, len(data)-int(off))
	}
	return string(data[off : int(off)+end])
}

// peImports parses the import directory; it returns imports grouped by DLL and a
// map from IAT slot address to "dll!function" for symbolizing indirect calls.
func (p *peInfo) peImports(data []byte) ([]Import, map[uint64]string) {
	iat := map[uint64]string{}
	out := []Import{}
	if len(p.dirs) < 2 || p.dirs[1].VirtualAddress == 0 {
		return out, iat
	}
	off, ok := p.rvaToOff(p.dirs[1].VirtualAddress)
	if !ok {
		return out, iat
	}
	ptr := uint32(4)
	if p.is64 {
		ptr = 8
	}
	for i := 0; i < 512; i++ {
		d := off + uint32(i*20)
		if int(d)+20 > len(data) {
			break
		}
		oft := binary.LittleEndian.Uint32(data[d:])
		nameRVA := binary.LittleEndian.Uint32(data[d+12:])
		ft := binary.LittleEndian.Uint32(data[d+16:])
		if oft == 0 && nameRVA == 0 && ft == 0 {
			break
		}
		nOff, ok := p.rvaToOff(nameRVA)
		if !ok {
			continue
		}
		dll := cstr(data, nOff)
		lookup := oft
		if lookup == 0 {
			lookup = ft
		}
		lOff, ok := p.rvaToOff(lookup)
		if !ok {
			continue
		}
		fns := []string{}
		for j := uint32(0); j < 8192; j++ {
			e := lOff + j*ptr
			if int(e+ptr) > len(data) {
				break
			}
			var v uint64
			var ordinal bool
			if p.is64 {
				v = binary.LittleEndian.Uint64(data[e:])
				ordinal = v&(1<<63) != 0
			} else {
				v = uint64(binary.LittleEndian.Uint32(data[e:]))
				ordinal = v&(1<<31) != 0
			}
			if v == 0 {
				break
			}
			name := ""
			if ordinal {
				name = fmt.Sprintf("ordinal_%d", v&0xffff)
			} else if hOff, ok := p.rvaToOff(uint32(v & 0x7fffffff)); ok {
				name = cstr(data, hOff+2)
			}
			fns = append(fns, name)
			iat[p.imageBase+uint64(ft)+uint64(j*ptr)] = strings.TrimSuffix(strings.ToLower(dll), ".dll") + "!" + name
		}
		out = append(out, Import{Library: dll, Functions: fns})
	}
	return out, iat
}

func (p *peInfo) peExports(data []byte) []Function {
	out := []Function{}
	if len(p.dirs) < 1 || p.dirs[0].VirtualAddress == 0 {
		return out
	}
	off, ok := p.rvaToOff(p.dirs[0].VirtualAddress)
	if !ok || int(off)+40 > len(data) {
		return out
	}
	nFuncs := binary.LittleEndian.Uint32(data[off+20:])
	nNames := binary.LittleEndian.Uint32(data[off+24:])
	fAddr, _ := p.rvaToOff(binary.LittleEndian.Uint32(data[off+28:]))
	nAddr, _ := p.rvaToOff(binary.LittleEndian.Uint32(data[off+32:]))
	oAddr, _ := p.rvaToOff(binary.LittleEndian.Uint32(data[off+36:]))
	for i := uint32(0); i < nNames && i < 65536; i++ {
		if int(nAddr+i*4+4) > len(data) || int(oAddr+i*2+2) > len(data) {
			break
		}
		nOff, ok := p.rvaToOff(binary.LittleEndian.Uint32(data[nAddr+i*4:]))
		if !ok {
			continue
		}
		ord := uint32(binary.LittleEndian.Uint16(data[oAddr+i*2:]))
		if ord >= nFuncs || int(fAddr+ord*4+4) > len(data) {
			continue
		}
		rva := binary.LittleEndian.Uint32(data[fAddr+ord*4:])
		out = append(out, Function{Name: cstr(data, nOff), Addr: p.imageBase + uint64(rva)})
	}
	return out
}

func analyzePE(r *Report, data []byte) error {
	p, err := openPE(data)
	if err != nil {
		return err
	}
	defer p.f.Close()
	r.Arch = peArch(p.f.Machine)
	r.Endian = "little"
	r.Bits = 32
	if p.is64 {
		r.Bits = 64
	}
	r.ImageBase = p.imageBase
	r.Entry = p.imageBase + p.entry
	if p.f.Characteristics&pe.IMAGE_FILE_DLL != 0 {
		r.Kind = "DLL"
	} else {
		r.Kind = "executable"
	}
	for _, s := range p.f.Sections {
		flags := ""
		if s.Characteristics&pe.IMAGE_SCN_MEM_READ != 0 {
			flags += "r"
		}
		if s.Characteristics&pe.IMAGE_SCN_MEM_WRITE != 0 {
			flags += "w"
		}
		if s.Characteristics&pe.IMAGE_SCN_MEM_EXECUTE != 0 {
			flags += "x"
		}
		r.Sections = append(r.Sections, Section{Name: s.Name, Addr: p.imageBase + uint64(s.VirtualAddress), Offset: uint64(s.Offset), Size: uint64(s.Size), Entropy: sectionEntropy(data, uint64(s.Offset), uint64(s.Size)), Flags: flags})
	}
	r.Imports, _ = p.peImports(data)
	for _, im := range r.Imports {
		r.Libraries = append(r.Libraries, im.Library)
	}
	for _, e := range p.peExports(data) {
		r.Exports = append(r.Exports, e.Name)
	}
	r.Stripped = len(p.f.Symbols) == 0
	if im, err := loadImage(data); err == nil {
		r.FuncCount = len(im.funcs)
	}
	dc := p.dllChars
	on := func(b bool) string {
		if b {
			return "enabled"
		}
		return "disabled"
	}
	r.Security = map[string]string{
		"ASLR (dynamic base)": on(dc&0x40 != 0),
		"DEP (NX compatible)": on(dc&0x100 != 0),
		"Control Flow Guard":  on(dc&0x4000 != 0),
		"High-entropy ASLR":   on(dc&0x20 != 0),
		"SafeSEH / no SEH":    on(dc&0x400 != 0),
		"Authenticode signed": on(len(p.dirs) > 4 && p.dirs[4].Size > 0),
	}
	if len(p.dirs) > 14 && p.dirs[14].VirtualAddress != 0 {
		r.Language = ".NET (managed)"
		r.Notes = append(r.Notes, ".NET assembly: decompile with ILSpy or dnSpy for C# source. Native disassembly only covers the loader stub.")
	}
	goInfo(r, data)
	if r.Language == "" {
		r.Language = guessLanguage(data, r.Imports)
	}
	r.CanDisasm = r.Arch == "x86-64" || r.Arch == "x86" || r.Arch == "arm64"
	return nil
}

func peFunctions(p *peInfo, data []byte) []Function {
	out := p.peExports(data)
	for _, s := range p.f.Symbols {
		if s.Type == 0x20 && s.SectionNumber > 0 && int(s.SectionNumber) <= len(p.f.Sections) {
			sec := p.f.Sections[s.SectionNumber-1]
			out = append(out, Function{Name: s.Name, Addr: p.imageBase + uint64(sec.VirtualAddress) + uint64(s.Value)})
		}
	}
	out = append(out, Function{Name: "entry", Addr: p.imageBase + p.entry})
	return out
}

// ── Mach-O ───────────────────────────────────────────────────────────────────

func analyzeMachO(r *Report, data []byte) error {
	f, err := macho.NewFile(bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer f.Close()
	switch f.Cpu {
	case macho.CpuAmd64:
		r.Arch, r.Bits = "x86-64", 64
	case macho.Cpu386:
		r.Arch, r.Bits = "x86", 32
	case macho.CpuArm64:
		r.Arch, r.Bits = "arm64", 64
	case macho.CpuArm:
		r.Arch, r.Bits = "arm", 32
	default:
		r.Arch = f.Cpu.String()
	}
	r.Endian = "little"
	r.Kind = strings.ToLower(strings.TrimPrefix(f.Type.String(), "Type"))
	for _, s := range f.Sections {
		flags := "r"
		if s.Seg == "__TEXT" && (s.Name == "__text" || s.Name == "__stubs") {
			flags += "x"
		}
		if s.Seg == "__DATA" {
			flags += "w"
		}
		r.Sections = append(r.Sections, Section{Name: s.Seg + "," + s.Name, Addr: s.Addr, Offset: uint64(s.Offset), Size: s.Size, Entropy: sectionEntropy(data, uint64(s.Offset), s.Size), Flags: flags})
	}
	libs, _ := f.ImportedLibraries()
	r.Libraries = append(r.Libraries, libs...)
	syms, _ := f.ImportedSymbols()
	if len(syms) > 0 {
		sort.Strings(syms)
		r.Imports = append(r.Imports, Import{Library: "(dynamic)", Functions: syms})
	}
	funcs := machoFunctions(f)
	r.FuncCount = len(funcs)
	r.Stripped = f.Symtab == nil || len(f.Symtab.Syms) == 0
	pie := f.Flags&0x200000 != 0
	canary := "not found"
	for _, s := range syms {
		if s == "___stack_chk_fail" || s == "___stack_chk_guard" {
			canary = "enabled"
		}
	}
	r.Security = map[string]string{"PIE": map[bool]string{true: "enabled", false: "disabled"}[pie], "Stack canary": canary}
	for _, s := range syms {
		if strings.HasPrefix(s, "_objc_") {
			r.Language = "Objective-C"
			break
		}
		if strings.HasPrefix(s, "_swift_") || strings.HasPrefix(s, "_$s") {
			r.Language = "Swift"
		}
	}
	goInfo(r, data)
	if r.Language == "" {
		r.Language = guessLanguage(data, r.Imports)
	}
	// entry point from LC_MAIN
	for _, l := range f.Loads {
		raw := l.Raw()
		if len(raw) >= 16 && f.ByteOrder.Uint32(raw) == 0x80000028 { // LC_MAIN
			entryOff := f.ByteOrder.Uint64(raw[8:])
			if text := f.Segment("__TEXT"); text != nil {
				r.Entry = text.Addr + entryOff
			}
		}
	}
	r.CanDisasm = r.Arch == "x86-64" || r.Arch == "x86" || r.Arch == "arm64"
	return nil
}

func machoFunctions(f *macho.File) []Function {
	out := []Function{}
	if f.Symtab == nil {
		return out
	}
	text := f.Section("__text")
	for _, s := range f.Symtab.Syms {
		if s.Type&0x0e != 0x0e || s.Value == 0 { // N_SECT
			continue
		}
		if text != nil && (s.Value < text.Addr || s.Value >= text.Addr+text.Size) {
			continue
		}
		out = append(out, Function{Name: s.Name, Addr: s.Value})
	}
	return out
}
