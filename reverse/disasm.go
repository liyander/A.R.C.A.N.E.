package reverse

import (
	"bytes"
	"debug/elf"
	"debug/gosym"
	"debug/macho"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/arch/arm/armasm"
	"golang.org/x/arch/arm64/arm64asm"
	"golang.org/x/arch/x86/x86asm"
)

// Instruction is one disassembled instruction.
type Instruction struct {
	Addr   uint64 `json:"addr"`
	Bytes  string `json:"bytes"`
	Text   string `json:"text"`
	Kind   string `json:"kind,omitempty"` // call | jump | ret
	Target string `json:"target,omitempty"`
}

// Disassembly is the result of disassembling one location.
type Disassembly struct {
	Arch         string        `json:"arch"`
	Start        uint64        `json:"start"`
	Function     string        `json:"function,omitempty"`
	Instructions []Instruction `json:"instructions"`
	Calls        []string      `json:"calls"`
	Truncated    bool          `json:"truncated"`
}

type segment struct{ addr, off, size uint64 }

type image struct {
	arch  string
	bits  int
	segs  []segment
	funcs []Function // sorted by address
	names map[uint64]string
	entry uint64
}

func (im *image) addrToOff(a uint64) (uint64, uint64, bool) {
	for _, s := range im.segs {
		if a >= s.addr && a < s.addr+s.size {
			return s.off + (a - s.addr), s.addr + s.size - a, true
		}
	}
	return 0, 0, false
}

// funcAt returns the function containing a (by start address and size, or the
// nearest preceding start when sizes are unknown).
func (im *image) funcAt(a uint64) (Function, bool) {
	i := sort.Search(len(im.funcs), func(i int) bool { return im.funcs[i].Addr > a })
	if i == 0 {
		return Function{}, false
	}
	f := im.funcs[i-1]
	if f.Size > 0 && a >= f.Addr+f.Size {
		return Function{}, false
	}
	if f.Size == 0 && a != f.Addr {
		return Function{}, false // unknown extent: only an exact start is a safe label
	}
	return f, true
}

func (im *image) symName(a uint64) (string, uint64) {
	if n, ok := im.names[a]; ok {
		return n, a
	}
	if f, ok := im.funcAt(a); ok {
		if a != f.Addr {
			// A branch into the middle of a function: keep the offset so the
			// target stays an exact, clickable location.
			return fmt.Sprintf("%s+0x%x", f.Name, a-f.Addr), f.Addr
		}
		return f.Name, f.Addr
	}
	return "", 0
}

func goFuncsFrom(pcln []byte, textAddr uint64) []Function {
	tab, err := gosym.NewTable(nil, gosym.NewLineTable(pcln, textAddr))
	if err != nil {
		return nil
	}
	out := make([]Function, 0, len(tab.Funcs))
	for _, fn := range tab.Funcs {
		out = append(out, Function{Name: fn.Name, Addr: fn.Entry, Size: fn.End - fn.Entry})
	}
	return out
}

// findPclntab locates the Go function table by its header magic. It survives
// stripping, so function names can be recovered from any stripped Go binary.
func findPclntab(data []byte) []byte {
	magics := [][]byte{{0xf1, 0xff, 0xff, 0xff}, {0xf0, 0xff, 0xff, 0xff}, {0xfa, 0xff, 0xff, 0xff}, {0xfb, 0xff, 0xff, 0xff}}
	for _, m := range magics {
		for from := 0; from < len(data); {
			i := bytes.Index(data[from:], m)
			if i < 0 {
				break
			}
			i += from
			if i+8 <= len(data) && data[i+4] == 0 && data[i+5] == 0 && (data[i+6] == 1 || data[i+6] == 2 || data[i+6] == 4) && (data[i+7] == 4 || data[i+7] == 8) {
				return data[i:]
			}
			from = i + 1
		}
	}
	return nil
}

// goFuncsScan recovers Go functions from a located pclntab; textAddr is used by
// pre-1.18 tables (newer ones carry their own text start).
func goFuncsScan(data []byte, textAddr uint64) []Function {
	tab := findPclntab(data)
	if tab == nil {
		return nil
	}
	fns := goFuncsFrom(tab, textAddr)
	if len(fns) < 10 {
		return nil
	}
	return fns
}

func loadImage(data []byte) (*image, error) {
	im := &image{names: map[uint64]string{}}
	switch sniff(data) {
	case "ELF":
		f, err := elf.NewFile(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		im.arch = elfArch(f.Machine)
		im.bits = map[elf.Class]int{elf.ELFCLASS32: 32, elf.ELFCLASS64: 64}[f.Class]
		im.entry = f.Entry
		for _, p := range f.Progs {
			if p.Type == elf.PT_LOAD && p.Filesz > 0 {
				im.segs = append(im.segs, segment{p.Vaddr, p.Off, p.Filesz})
			}
		}
		if len(im.segs) == 0 { // relocatable objects: use sections
			for _, s := range f.Sections {
				if s.Flags&elf.SHF_EXECINSTR != 0 {
					im.segs = append(im.segs, segment{s.Addr, s.Offset, s.Size})
				}
			}
		}
		im.funcs = elfFunctions(f, data)
	case "PE":
		p, err := openPE(data)
		if err != nil {
			return nil, err
		}
		im.arch = peArch(p.f.Machine)
		im.bits = 32
		if p.is64 {
			im.bits = 64
		}
		im.entry = p.imageBase + p.entry
		for _, s := range p.f.Sections {
			im.segs = append(im.segs, segment{p.imageBase + uint64(s.VirtualAddress), uint64(s.Offset), uint64(s.Size)})
		}
		im.funcs = peFunctions(p, data)
		if len(im.funcs) <= 1+len(p.peExports(data)) {
			var textAddr uint64
			for _, s := range p.f.Sections {
				if s.Name == ".text" {
					textAddr = p.imageBase + uint64(s.VirtualAddress)
				}
			}
			im.funcs = append(im.funcs, goFuncsScan(data, textAddr)...)
		}
		_, iat := p.peImports(data)
		for a, n := range iat {
			im.names[a] = n
		}
	case "Mach-O":
		f, err := macho.NewFile(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		r := &Report{}
		_ = analyzeMachO(r, data)
		im.arch, im.bits, im.entry = r.Arch, r.Bits, r.Entry
		for _, l := range f.Loads {
			if s, ok := l.(*macho.Segment); ok && s.Filesz > 0 {
				im.segs = append(im.segs, segment{s.Addr, s.Offset, s.Filesz})
			}
		}
		im.funcs = machoFunctions(f)
		if len(im.funcs) == 0 {
			if pc, text := f.Section("__gopclntab"), f.Section("__text"); pc != nil && text != nil {
				if b, err := pc.Data(); err == nil {
					im.funcs = goFuncsFrom(b, text.Addr)
				}
			}
		}
	default:
		return nil, errors.New("disassembly needs an ELF, PE or Mach-O executable")
	}
	sort.Slice(im.funcs, func(i, j int) bool { return im.funcs[i].Addr < im.funcs[j].Addr })
	for _, f := range im.funcs {
		if _, ok := im.names[f.Addr]; !ok {
			im.names[f.Addr] = f.Name
		}
	}
	if im.entry != 0 {
		if _, ok := im.names[im.entry]; !ok {
			im.names[im.entry] = "entry"
		}
	}
	return im, nil
}

// Functions lists the named functions of an executable, filtered by substring.
func Functions(data []byte, query string, limit int) ([]Function, int, error) {
	im, err := loadImage(data)
	if err != nil {
		return nil, 0, err
	}
	q := strings.ToLower(strings.TrimSpace(query))
	out := []Function{}
	total := 0
	for _, f := range im.funcs {
		if q != "" && !strings.Contains(strings.ToLower(f.Name), q) {
			continue
		}
		total++
		if limit <= 0 || len(out) < limit {
			out = append(out, f)
		}
	}
	return out, total, nil
}

// resolveTarget turns "entry", a hex/decimal address or a function name into an address.
func (im *image) resolveTarget(target string) (uint64, string, uint64, error) {
	t := strings.TrimSpace(target)
	if t == "" || strings.EqualFold(t, "entry") {
		if im.entry == 0 {
			return 0, "", 0, errors.New("file has no entry point; pass a function name or address")
		}
		f, _ := im.funcAt(im.entry)
		return im.entry, nz(f.Name, "entry"), f.Size, nil
	}
	if strings.HasPrefix(strings.ToLower(t), "0x") || isDigits(t) {
		a, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(t), "0x"), map[bool]int{true: 16, false: 10}[strings.HasPrefix(strings.ToLower(t), "0x")], 64)
		if err != nil {
			return 0, "", 0, fmt.Errorf("bad address %q", t)
		}
		f, ok := im.funcAt(a)
		if ok && f.Addr == a {
			return a, f.Name, f.Size, nil
		}
		return a, "", 0, nil
	}
	for _, f := range im.funcs {
		if f.Name == t {
			return f.Addr, f.Name, f.Size, nil
		}
	}
	// "name+0xoff", as symName writes branch targets inside a function.
	if i := strings.LastIndex(t, "+0x"); i > 0 {
		off, err := strconv.ParseUint(t[i+3:], 16, 64)
		if err == nil {
			for _, f := range im.funcs {
				if f.Name == t[:i] && (f.Size == 0 || off < f.Size) {
					rest := uint64(0)
					if f.Size > 0 {
						rest = f.Size - off
					}
					return f.Addr + off, t, rest, nil
				}
			}
		}
	}
	lt := strings.ToLower(t)
	var cands []Function
	for _, f := range im.funcs {
		if strings.Contains(strings.ToLower(f.Name), lt) {
			cands = append(cands, f)
		}
	}
	if len(cands) == 1 {
		return cands[0].Addr, cands[0].Name, cands[0].Size, nil
	}
	if len(cands) > 1 {
		names := []string{}
		for i, c := range cands {
			if i == 8 {
				names = append(names, "…")
				break
			}
			names = append(names, c.Name)
		}
		return 0, "", 0, fmt.Errorf("%q matches %d functions: %s", t, len(cands), strings.Join(names, ", "))
	}
	return 0, "", 0, fmt.Errorf("no function named %q", t)
}

func isDigits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}

func nz(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

// Disassemble decodes code at target ("entry", an address or a function name).
// When the function size is known the whole function is decoded (up to max);
// otherwise count instructions are decoded.
func Disassemble(data []byte, target string, count int) (*Disassembly, error) {
	im, err := loadImage(data)
	if err != nil {
		return nil, err
	}
	addr, fname, fsize, err := im.resolveTarget(target)
	if err != nil {
		return nil, err
	}
	off, avail, ok := im.addrToOff(addr)
	if !ok {
		return nil, fmt.Errorf("address 0x%x is not backed by file data", addr)
	}
	const max = 3000
	if count <= 0 {
		count = 150
	}
	if fsize > 0 {
		count = max
		if fsize < avail {
			avail = fsize
		}
	}
	if count > max {
		count = max
	}
	end := off + avail
	if end > uint64(len(data)) {
		end = uint64(len(data))
	}
	code := data[off:end]
	d := &Disassembly{Arch: im.arch, Start: addr, Function: fname, Instructions: []Instruction{}, Calls: []string{}}
	seenCall := map[string]bool{}
	sym := func(a uint64) (string, uint64) { return im.symName(a) }
	pc := addr
	i := 0
	for len(d.Instructions) < count && i < len(code) {
		ins := Instruction{Addr: pc}
		n := 0
		switch im.arch {
		case "x86-64", "x86":
			mode := 64
			if im.arch == "x86" {
				mode = 32
			}
			inst, err := x86asm.Decode(code[i:], mode)
			if err != nil || inst.Len == 0 {
				n = 1
				ins.Text = fmt.Sprintf(".byte 0x%02x", code[i])
				break
			}
			n = inst.Len
			ins.Text = x86asm.IntelSyntax(inst, pc, sym)
			switch {
			case inst.Op == x86asm.CALL:
				ins.Kind = "call"
			case inst.Op == x86asm.RET:
				ins.Kind = "ret"
			case inst.Op >= x86asm.JA && inst.Op <= x86asm.JS || inst.Op == x86asm.JMP:
				ins.Kind = "jump"
			}
			if rel, ok := inst.Args[0].(x86asm.Rel); ok && ins.Kind != "" {
				t := uint64(int64(pc) + int64(inst.Len) + int64(rel))
				if n, _ := im.symName(t); n != "" {
					ins.Target = n
				} else {
					ins.Target = fmt.Sprintf("0x%x", t)
				}
			} else if m, ok := inst.Args[0].(x86asm.Mem); ok && ins.Kind == "call" {
				var slot uint64
				if m.Base == x86asm.RIP {
					slot = uint64(int64(pc) + int64(inst.Len) + m.Disp)
				} else if m.Base == 0 && m.Index == 0 {
					slot = uint64(m.Disp)
				}
				if nme, ok := im.names[slot]; ok {
					ins.Target = nme
				}
			}
		case "arm64":
			if i+4 > len(code) {
				i = len(code)
				continue
			}
			n = 4
			inst, err := arm64asm.Decode(code[i : i+4])
			if err != nil {
				ins.Text = fmt.Sprintf(".word 0x%08x", uint32(code[i])|uint32(code[i+1])<<8|uint32(code[i+2])<<16|uint32(code[i+3])<<24)
				break
			}
			ins.Text = strings.ToLower(arm64asm.GNUSyntax(inst))
			switch inst.Op {
			case arm64asm.BL, arm64asm.BLR:
				ins.Kind = "call"
			case arm64asm.RET:
				ins.Kind = "ret"
			case arm64asm.B, arm64asm.BR, arm64asm.CBZ, arm64asm.CBNZ, arm64asm.TBZ, arm64asm.TBNZ:
				ins.Kind = "jump"
			}
			for _, a := range inst.Args {
				if rel, ok := a.(arm64asm.PCRel); ok {
					t := uint64(int64(pc) + int64(rel))
					if nme, _ := im.symName(t); nme != "" && ins.Kind != "" {
						ins.Target = nme
					} else {
						ins.Target = fmt.Sprintf("0x%x", t)
					}
				}
			}
		case "arm":
			if i+4 > len(code) {
				i = len(code)
				continue
			}
			n = 4
			inst, err := armasm.Decode(code[i:i+4], armasm.ModeARM)
			if err != nil {
				ins.Text = ".word ?"
				break
			}
			ins.Text = strings.ToLower(armasm.GNUSyntax(inst))
			if strings.HasPrefix(ins.Text, "bl ") || strings.HasPrefix(ins.Text, "blx") {
				ins.Kind = "call"
			} else if strings.HasPrefix(ins.Text, "b") && !strings.HasPrefix(ins.Text, "bic") {
				ins.Kind = "jump"
			}
		default:
			return nil, fmt.Errorf("no disassembler for %s", im.arch)
		}
		ins.Bytes = hex.EncodeToString(code[i : i+n])
		if ins.Kind == "call" && ins.Target != "" && !seenCall[ins.Target] && !strings.HasPrefix(ins.Target, "0x") {
			seenCall[ins.Target] = true
			d.Calls = append(d.Calls, ins.Target)
		}
		d.Instructions = append(d.Instructions, ins)
		i += n
		pc += uint64(n)
	}
	d.Truncated = i < len(code) && len(d.Instructions) >= count
	if im.arch == "arm" {
		d.Calls = append(d.Calls, "(ARM mode only: Thumb code decodes incorrectly)")
	}
	return d, nil
}

// HexDump returns a classic hex dump of length bytes at offset.
func HexDump(data []byte, offset, length int) string {
	if offset < 0 {
		offset = 0
	}
	if length <= 0 || length > 64<<10 {
		length = 1024
	}
	if offset > len(data) {
		offset = len(data)
	}
	end := offset + length
	if end > len(data) {
		end = len(data)
	}
	var b strings.Builder
	for row := offset &^ 15; row < end; row += 16 {
		fmt.Fprintf(&b, "%08x  ", row)
		var ascii strings.Builder
		for col := 0; col < 16; col++ {
			p := row + col
			if p < offset || p >= end {
				b.WriteString("   ")
				ascii.WriteByte(' ')
			} else {
				fmt.Fprintf(&b, "%02x ", data[p])
				if printable(data[p]) && data[p] != '\t' {
					ascii.WriteByte(data[p])
				} else {
					ascii.WriteByte('.')
				}
			}
			if col == 7 {
				b.WriteByte(' ')
			}
		}
		b.WriteString(" |" + ascii.String() + "|\n")
	}
	return b.String()
}
