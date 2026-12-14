package patcher

import (
	"bytes"
	"debug/elf"
	"debug/macho"
	"debug/pe"
	"encoding/binary"
	"fmt"
	"strings"
)

// Target Go function suffixes for the free-tier / region eligibility gate.
var regionFuncSuffixes = []string{
	"authclient.checkFreeTierEligibility",
	"authclient.ValidateAndOnboardAccount",
}

// BinaryArch identifies the CPU architecture of a binary or Mach-O slice.
type BinaryArch string

const (
	ArchAMD64 BinaryArch = "amd64"
	ArchARM64 BinaryArch = "arm64"
)

// BinaryFormat identifies the executable container format.
type BinaryFormat string

const (
	FormatELF64 BinaryFormat = "ELF64"
	FormatPE32  BinaryFormat = "PE32+"
	FormatMachO BinaryFormat = "Mach-O"
)

// FuncRange holds the file-offset bounds of a Go function inside a binary.
type FuncRange struct {
	Name  string
	Start int
	End   int
}

// BinarySlice represents one architecture slice (or the whole file for ELF/PE)
// along with its resolved Go .gopclntab target functions.
type BinarySlice struct {
	Format      BinaryFormat
	Arch        BinaryArch
	SliceOffset int
	SliceSize   int
	TextOffset  int
	TextVA      uint64
	Funcs       map[string]FuncRange
}

type sectionMapping struct {
	name string
	off  int
	size int
	va   uint64
}

type textMapping struct {
	format   BinaryFormat
	arch     BinaryArch
	offset   int
	size     int
	textOff  int
	textVA   uint64
	sections []sectionMapping
}

// inspectBinarySlices parses ELF64, PE32+, or Mach-O (including Universal2 Fat binaries)
// and resolves the file-offset ranges of target Go functions via .gopclntab.
func inspectBinarySlices(data []byte, suffixes []string) ([]BinarySlice, error) {
	if len(data) < 64 {
		return nil, fmt.Errorf("file too small (%d bytes)", len(data))
	}

	mappings, err := resolveContainerSlices(data)
	if err != nil {
		return nil, err
	}

	var slices []BinarySlice
	for _, m := range mappings {
		sliceEnd := m.offset + m.size
		if m.offset < 0 || sliceEnd > len(data) || m.offset >= sliceEnd {
			continue
		}
		sliceBuf := data[m.offset:sliceEnd]
		// For slices, textOff relative to sliceBuf is m.textOff - m.offset.
		relTextOff := m.textOff - m.offset
		funcs := scanGopclntabInSlice(sliceBuf, relTextOff, m.textVA, m.sections, suffixes)

		absFuncs := make(map[string]FuncRange, len(funcs))
		for k, fn := range funcs {
			absFuncs[k] = FuncRange{
				Name:  fn.Name,
				Start: m.offset + fn.Start,
				End:   m.offset + fn.End,
			}
		}

		slices = append(slices, BinarySlice{
			Format:      m.format,
			Arch:        m.arch,
			SliceOffset: m.offset,
			SliceSize:   m.size,
			TextOffset:  m.textOff,
			TextVA:      m.textVA,
			Funcs:       absFuncs,
		})
	}

	if len(slices) == 0 {
		return nil, fmt.Errorf("no supported 64-bit slices found")
	}
	return slices, nil
}

func resolveContainerSlices(data []byte) ([]textMapping, error) {
	// 1. ELF64
	if bytes.HasPrefix(data, []byte{0x7f, 'E', 'L', 'F'}) {
		ef, err := elf.NewFile(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("invalid ELF: %w", err)
		}
		defer ef.Close()
		if ef.Class != elf.ELFCLASS64 {
			return nil, fmt.Errorf("unsupported ELF class: %v", ef.Class)
		}
		var arch BinaryArch
		switch ef.Machine {
		case elf.EM_X86_64:
			arch = ArchAMD64
		case elf.EM_AARCH64:
			arch = ArchARM64
		default:
			return nil, fmt.Errorf("unsupported ELF machine: %v", ef.Machine)
		}
		sec := ef.Section(".text")
		if sec == nil {
			return nil, fmt.Errorf("ELF .text section not found")
		}
		var sections []sectionMapping
		for _, s := range ef.Sections {
			if s.Type == elf.SHT_NOBITS || s.Size == 0 {
				continue
			}
			sections = append(sections, sectionMapping{
				name: s.Name,
				off:  int(s.Offset),
				size: int(s.Size),
				va:   s.Addr,
			})
		}
		return []textMapping{{
			format:   FormatELF64,
			arch:     arch,
			offset:   0,
			size:     len(data),
			textOff:  int(sec.Offset),
			textVA:   sec.Addr,
			sections: sections,
		}}, nil
	}

	// 2. PE32+
	if len(data) >= 2 && data[0] == 'M' && data[1] == 'Z' {
		pf, err := pe.NewFile(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("invalid PE: %w", err)
		}
		defer pf.Close()
		var arch BinaryArch
		switch pf.Machine {
		case pe.IMAGE_FILE_MACHINE_AMD64:
			arch = ArchAMD64
		case pe.IMAGE_FILE_MACHINE_ARM64:
			arch = ArchARM64
		default:
			return nil, fmt.Errorf("unsupported PE machine: 0x%x", pf.Machine)
		}
		var imageBase uint64
		if oh64, ok := pf.OptionalHeader.(*pe.OptionalHeader64); ok {
			imageBase = oh64.ImageBase
		}
		sec := pf.Section(".text")
		if sec == nil {
			return nil, fmt.Errorf("PE .text section not found")
		}
		var sections []sectionMapping
		for _, s := range pf.Sections {
			if s.Size == 0 {
				continue
			}
			sections = append(sections, sectionMapping{
				name: s.Name,
				off:  int(s.Offset),
				size: int(s.Size),
				va:   imageBase + uint64(s.VirtualAddress),
			})
		}
		return []textMapping{{
			format:   FormatPE32,
			arch:     arch,
			offset:   0,
			size:     len(data),
			textOff:  int(sec.Offset),
			textVA:   imageBase + uint64(sec.VirtualAddress),
			sections: sections,
		}}, nil
	}

	// 3. Mach-O Fat (Universal2)
	if ff, err := macho.NewFatFile(bytes.NewReader(data)); err == nil {
		defer ff.Close()
		var out []textMapping
		for _, fa := range ff.Arches {
			arch, ok := machoCPUtoArch(fa.Cpu)
			if !ok {
				continue
			}
			sec := fa.Section("__text")
			if sec == nil {
				continue
			}
			var sections []sectionMapping
			for _, s := range fa.Sections {
				if s.Size == 0 {
					continue
				}
				sections = append(sections, sectionMapping{
					name: s.Name,
					off:  int(s.Offset),
					size: int(s.Size),
					va:   s.Addr,
				})
			}
			out = append(out, textMapping{
				format:   FormatMachO,
				arch:     arch,
				offset:   int(fa.Offset),
				size:     int(fa.Size),
				textOff:  int(fa.Offset) + int(sec.Offset),
				textVA:   sec.Addr,
				sections: sections,
			})
		}
		if len(out) == 0 {
			return nil, fmt.Errorf("no supported 64-bit Mach-O fat slices found")
		}
		return out, nil
	}

	// 4. Thin Mach-O
	if mf, err := macho.NewFile(bytes.NewReader(data)); err == nil {
		defer mf.Close()
		arch, ok := machoCPUtoArch(mf.Cpu)
		if !ok {
			return nil, fmt.Errorf("unsupported Mach-O CPU: %v", mf.Cpu)
		}
		sec := mf.Section("__text")
		if sec == nil {
			return nil, fmt.Errorf("Mach-O __text section not found")
		}
		var sections []sectionMapping
		for _, s := range mf.Sections {
			if s.Size == 0 {
				continue
			}
			sections = append(sections, sectionMapping{
				name: s.Name,
				off:  int(s.Offset),
				size: int(s.Size),
				va:   s.Addr,
			})
		}
		return []textMapping{{
			format:   FormatMachO,
			arch:     arch,
			offset:   0,
			size:     len(data),
			textOff:  int(sec.Offset),
			textVA:   sec.Addr,
			sections: sections,
		}}, nil
	}

	return nil, fmt.Errorf("unsupported binary format (not ELF64, PE32+, or Mach-O)")
}

func machoCPUtoArch(cpu macho.Cpu) (BinaryArch, bool) {
	switch cpu {
	case macho.CpuAmd64:
		return ArchAMD64, true
	case macho.CpuArm64:
		return ArchARM64, true
	default:
		return "", false
	}
}

// scanGopclntabInSlice scans a binary slice for Go 1.18+ (0xFFFFFFF0) or Go 1.20+ (0xFFFFFFF1)
// .gopclntab headers and extracts [Start, End) file offsets for matching function suffixes.
func scanGopclntabInSlice(buf []byte, textOff int, textVA uint64, sections []sectionMapping, suffixes []string) map[string]FuncRange {
	magics := [][]byte{
		{0xf1, 0xff, 0xff, 0xff, 0x00, 0x00}, // Go 1.20+
		{0xf0, 0xff, 0xff, 0xff, 0x00, 0x00}, // Go 1.18+
	}

	var fallback map[string]FuncRange

	for _, magic := range magics {
		pos := 0
		for pos < len(buf) {
			idx := bytes.Index(buf[pos:], magic)
			if idx < 0 {
				break
			}
			i := pos + idx
			pos = i + 4
			if i+72 > len(buf) {
				continue
			}

			minLC := buf[i+6]
			ptrSize := buf[i+7]
			if (minLC != 1 && minLC != 2 && minLC != 4) || ptrSize != 8 {
				continue
			}

			nfunc := binary.LittleEndian.Uint64(buf[i+8 : i+16])
			headerTextStart := binary.LittleEndian.Uint64(buf[i+24 : i+32])
			fnOff := binary.LittleEndian.Uint64(buf[i+32 : i+40])
			pclnOff := binary.LittleEndian.Uint64(buf[i+64 : i+72])

			if nfunc < 1 || nfunc >= 5000000 || pclnOff == 0 || fnOff == 0 {
				continue
			}
			if pclnOff > uint64(len(buf)-i) || fnOff > uint64(len(buf)-i) {
				continue
			}
			functab := i + int(pclnOff)
			fnname := i + int(fnOff)
			if functab+int(nfunc+1)*8 > len(buf) || fnname >= len(buf) {
				continue
			}

			// Adjust textOff if resolvedTextStart points inside .text (e.g. .text.hot precedes .text).
			// For newer Go binaries (e.g. Go 1.26+), pcHeader.textStart is 0, so resolve via runtime.firstmoduledata.
			resolvedTextStart := headerTextStart
			if resolvedTextStart == 0 {
				resolvedTextStart = resolveFirstModuledataTextStart(buf, sections, i, fnOff, pclnOff)
			}
			goTextOff := textOff
			if resolvedTextStart != 0 && textVA != 0 && resolvedTextStart != textVA {
				diff := int64(resolvedTextStart) - int64(textVA)
				candidate := int64(textOff) + diff
				if candidate >= 0 && candidate < int64(len(buf)) {
					goTextOff = int(candidate)
				}
			}

			found := make(map[string]FuncRange)
			for k := 0; k < int(nfunc); k++ {
				entryOff := binary.LittleEndian.Uint32(buf[functab+k*8 : functab+k*8+4])
				funcOff := binary.LittleEndian.Uint32(buf[functab+k*8+4 : functab+k*8+8])
				fo := functab + int(funcOff)
				if fo+8 > len(buf) {
					continue
				}
				nameOff := int32(binary.LittleEndian.Uint32(buf[fo+4 : fo+8]))
				if nameOff < 0 || fnname+int(nameOff) >= len(buf) {
					continue
				}
				name := readCStringAt(buf, fnname+int(nameOff), 2048)

				for _, suf := range suffixes {
					if _, exists := found[suf]; exists {
						continue
					}
					if name == suf || strings.HasSuffix(name, "/"+suf) || strings.HasSuffix(name, "."+suf) {
						nextEntryOff := binary.LittleEndian.Uint32(buf[functab+(k+1)*8 : functab+(k+1)*8+4])
						fnStart := goTextOff + int(entryOff)
						fnEnd := goTextOff + int(nextEntryOff)
						if fnStart >= 0 && fnEnd > fnStart && fnEnd <= len(buf) {
							found[suf] = FuncRange{
								Name:  name,
								Start: fnStart,
								End:   fnEnd,
							}
						}
					}
				}
				if len(found) >= len(suffixes) {
					return found
				}
			}
			if len(found) > 0 {
				return found
			}
			if fallback == nil {
				fallback = found
			}
		}
	}

	if fallback != nil {
		return fallback
	}
	return map[string]FuncRange{}
}

func readCStringAt(buf []byte, start, maxLen int) string {
	if start < 0 || start >= len(buf) {
		return ""
	}
	limit := len(buf)
	if start+maxLen < limit {
		limit = start + maxLen
	}
	end := bytes.IndexByte(buf[start:limit], 0)
	if end < 0 {
		return string(buf[start:limit])
	}
	return string(buf[start : start+end])
}

// resolveFirstModuledataTextStart locates runtime.firstmoduledata in data sections when
// pcHeader.textStart == 0 and returns its moduledata.text virtual address.
func resolveFirstModuledataTextStart(buf []byte, sections []sectionMapping, pcHeaderOff int, fnOff, pclnOff uint64) uint64 {
	var pcHeaderVA uint64
	for _, s := range sections {
		if pcHeaderOff >= s.off && pcHeaderOff < s.off+s.size {
			pcHeaderVA = s.va + uint64(pcHeaderOff-s.off)
			break
		}
	}
	if pcHeaderVA == 0 {
		return 0
	}

	// Scan primary data sections first, then fallback read-only/noptr data sections.
	priorities := [][]string{
		{".data", "__data"},
		{".noptrdata", "__noptrdata", ".data.rel.ro", "__const", ".rdata"},
	}
	for _, names := range priorities {
		for _, s := range sections {
			matched := false
			for _, n := range names {
				if s.name == n {
					matched = true
					break
				}
			}
			if !matched || s.off < 0 || s.size < 192 {
				continue
			}
			secEnd := s.off + s.size
			if secEnd > len(buf) {
				secEnd = len(buf)
			}
			for off := s.off; off+192 <= secEnd; off += 8 {
				if binary.LittleEndian.Uint64(buf[off:off+8]) != pcHeaderVA {
					continue
				}
				funcnamePtr := binary.LittleEndian.Uint64(buf[off+8 : off+16])
				pclnPtr := binary.LittleEndian.Uint64(buf[off+104 : off+112])
				ftabPtr := binary.LittleEndian.Uint64(buf[off+128 : off+136])
				if funcnamePtr != pcHeaderVA+fnOff && pclnPtr != pcHeaderVA+pclnOff && ftabPtr != pcHeaderVA+pclnOff {
					continue
				}
				text := binary.LittleEndian.Uint64(buf[off+176 : off+184])
				etext := binary.LittleEndian.Uint64(buf[off+184 : off+192])
				if text != 0 && etext > text {
					return text
				}
			}
		}
	}
	return 0
}
