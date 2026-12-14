package patcher

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

var freeTieLiteral = []byte("free-tie")

// FreeTierAnalysis describes the free-tier region-check branch analysis for one binary slice.
type FreeTierAnalysis struct {
	Format       BinaryFormat `json:"format"`
	Arch         BinaryArch   `json:"arch"`
	Status       string       `json:"status"` // "unpatched", "patched", "pattern_missing", "ambiguous", "corrupted_allowed_tiers"
	FnName       string       `json:"fn_name,omitempty"`
	BranchOffset int          `json:"branch_offset"`
	BeforeBytes  []byte       `json:"before_bytes,omitempty"`
	AfterBytes   []byte       `json:"after_bytes,omitempty"`
}

// AnalyzeFreeTierBinary performs read-only .gopclntab + instruction-pattern analysis on a Go binary.
func AnalyzeFreeTierBinary(data []byte) ([]FreeTierAnalysis, error) {
	slices, err := inspectBinarySlices(data, regionFuncSuffixes)
	if err != nil {
		return nil, err
	}

	var results []FreeTierAnalysis
	for _, s := range slices {
		res, err := analyzeFreeTierSlice(data, s)
		if err != nil {
			return nil, err
		}
		results = append(results, res)
	}
	return results, nil
}

// PatchFreeTierBytes applies the free-tier region-check bypass to all slices of a binary in memory.
// Returns (newData, analyses, changed, err). Fail-closed on ambiguous or corrupted matches.
func PatchFreeTierBytes(data []byte) ([]byte, []FreeTierAnalysis, bool, error) {
	analyses, err := AnalyzeFreeTierBinary(data)
	if err != nil {
		return nil, nil, false, err
	}

	out := make([]byte, len(data))
	copy(out, data)
	changed := false

	for _, a := range analyses {
		switch a.Status {
		case "patched":
			continue
		case "unpatched":
			if a.BranchOffset < 0 || a.BranchOffset+len(a.AfterBytes) > len(out) {
				return nil, analyses, false, fmt.Errorf("branch offset 0x%x out of bounds", a.BranchOffset)
			}
			copy(out[a.BranchOffset:a.BranchOffset+len(a.AfterBytes)], a.AfterBytes)
			if a.Format == FormatPE32 {
				out = fixupPEChecksum(out)
			}
			changed = true
		default:
			return nil, analyses, false, fmt.Errorf("free-tier gate %s (%s/%s)", a.Status, a.Format, a.Arch)
		}
	}

	return out, analyses, changed, nil
}

func analyzeFreeTierSlice(buf []byte, s BinarySlice) (FreeTierAnalysis, error) {
	var hits []FreeTierAnalysis
	for _, suf := range regionFuncSuffixes {
		fn, ok := s.Funcs[suf]
		if !ok {
			continue
		}
		var res FreeTierAnalysis
		switch s.Arch {
		case ArchAMD64:
			res = analyzeX64FreeTierInRange(buf, s.Format, fn)
		case ArchARM64:
			res = analyzeARM64FreeTierInRange(buf, s.Format, fn)
		default:
			return FreeTierAnalysis{}, fmt.Errorf("unsupported arch: %s", s.Arch)
		}
		if res.Status == "ambiguous" || res.Status == "corrupted_allowed_tiers" {
			return res, nil
		}
		if res.Status == "unpatched" || res.Status == "patched" {
			hits = append(hits, res)
		}
	}

	if len(hits) == 1 {
		return hits[0], nil
	}
	if len(hits) > 1 {
		return FreeTierAnalysis{
			Format: s.Format,
			Arch:   s.Arch,
			Status: "ambiguous",
		}, nil
	}

	// Fallback: 1.5.28+ selected-tier convergence gate in authclient.checkFreeTierEligibility.
	if fn, ok := s.Funcs["authclient.checkFreeTierEligibility"]; ok {
		switch s.Arch {
		case ArchAMD64:
			return analyzeX64SelectedTierGate(buf, s.Format, fn), nil
		case ArchARM64:
			return analyzeARM64SelectedTierGate(buf, s.Format, fn), nil
		default:
			return FreeTierAnalysis{}, fmt.Errorf("unsupported arch: %s", s.Arch)
		}
	}

	return FreeTierAnalysis{
		Format: s.Format,
		Arch:   s.Arch,
		Status: "pattern_missing",
	}, nil
}

// --- x86-64 Adaptive Analyzer ---

type x64Branch struct {
	length  int
	state   string
	target  int
	patched []byte
}

func decodeX64JneOrJmp(buf []byte, off, fnEnd int) (x64Branch, bool) {
	if off+2 > fnEnd {
		return x64Branch{}, false
	}
	b0, b1 := buf[off], buf[off+1]
	if b0 == 0x0f && b1 == 0x85 && off+6 <= fnEnd {
		rel32 := int(int32(binary.LittleEndian.Uint32(buf[off+2 : off+6])))
		patched := make([]byte, 6)
		patched[0] = 0x90
		patched[1] = 0xe9
		binary.LittleEndian.PutUint32(patched[2:6], uint32(int32(rel32)))
		return x64Branch{length: 6, state: "unpatched", target: off + 6 + rel32, patched: patched}, true
	}
	if b0 == 0x90 && b1 == 0xe9 && off+6 <= fnEnd {
		rel32 := int(int32(binary.LittleEndian.Uint32(buf[off+2 : off+6])))
		return x64Branch{length: 6, state: "patched", target: off + 6 + rel32, patched: append([]byte(nil), buf[off:off+6]...)}, true
	}
	if b0 == 0xe9 && off+6 <= fnEnd && buf[off+5] == 0x90 {
		rel32 := int(int32(binary.LittleEndian.Uint32(buf[off+1 : off+5])))
		return x64Branch{length: 6, state: "patched", target: off + 5 + rel32, patched: append([]byte(nil), buf[off:off+6]...)}, true
	}
	if b0 == 0x75 {
		rel8 := int(int8(buf[off+1]))
		return x64Branch{length: 2, state: "unpatched", target: off + 2 + rel8, patched: []byte{0xeb, buf[off+1]}}, true
	}
	if b0 == 0xeb {
		rel8 := int(int8(buf[off+1]))
		return x64Branch{length: 2, state: "patched", target: off + 2 + rel8, patched: append([]byte(nil), buf[off:off+2]...)}, true
	}
	return x64Branch{}, false
}

func x64ModrmLen(buf []byte, off, end int) int {
	if off >= end {
		return -1
	}
	modrm := buf[off]
	mod := (modrm >> 6) & 3
	rm := modrm & 7
	if mod == 3 {
		return 1
	}
	l := 1
	base := rm
	if rm == 4 {
		if off+1 >= end {
			return -1
		}
		base = buf[off+1] & 7
		l++
	}
	switch mod {
	case 0:
		if base == 5 {
			l += 4
		}
	case 1:
		l++
	case 2:
		l += 4
	}
	if off+l > end {
		return -1
	}
	return l
}

func isX64EarlyReturnNil(buf []byte, pos, fnEnd int) bool {
	if pos < 0 || pos >= fnEnd {
		return false
	}
	cur := pos
	hasZeroEax := false
	jumps := 0
	for steps := 0; cur >= 0 && cur < fnEnd && steps < 16; steps++ {
		p := cur
		if buf[p] == 0x66 && p+1 < fnEnd {
			p++
		}
		var rex byte
		if buf[p] >= 0x40 && buf[p] <= 0x4f {
			rex = buf[p]
			p++
			if p >= fnEnd {
				return false
			}
		}
		op := buf[p]
		if op == 0xc3 && rex == 0 {
			return hasZeroEax
		}
		if op == 0x90 || op == 0xc9 || (op >= 0x58 && op <= 0x5f) {
			cur = p + 1
			continue
		}
		if op == 0x0f && p+1 < fnEnd && buf[p+1] == 0x1f {
			ml := x64ModrmLen(buf, p+2, fnEnd)
			if ml < 0 {
				return false
			}
			cur = p + 2 + ml
			continue
		}
		if op == 0xe8 {
			return false
		}
		if op == 0xeb && rex == 0 && p+2 <= fnEnd && jumps < 2 {
			target := p + 2 + int(int8(buf[p+1]))
			if target < 0 || target >= fnEnd {
				return false
			}
			jumps++
			cur = target
			continue
		}
		if op == 0xe9 && rex == 0 && p+5 <= fnEnd && jumps < 2 {
			target := p + 5 + int(int32(binary.LittleEndian.Uint32(buf[p+1:p+5])))
			if target < 0 || target >= fnEnd {
				return false
			}
			jumps++
			cur = target
			continue
		}
		if (op == 0x31 || op == 0x33) && p+1 < fnEnd {
			m := buf[p+1]
			ml := x64ModrmLen(buf, p+1, fnEnd)
			if ml < 0 {
				return false
			}
			if ((m >> 6) & 3) == 3 {
				reg := ((m >> 3) & 7)
				if rex&4 != 0 {
					reg |= 8
				}
				rm := m & 7
				if rex&1 != 0 {
					rm |= 8
				}
				if reg == 0 && rm == 0 {
					hasZeroEax = true
				}
			}
			cur = p + 1 + ml
			continue
		}
		if op >= 0xb8 && op <= 0xbf {
			immLen := 4
			if rex&8 != 0 {
				immLen = 8
			}
			if p+1+immLen > fnEnd {
				return false
			}
			reg := op - 0xb8
			if rex&1 != 0 {
				reg |= 8
			}
			if reg == 0 {
				allZero := true
				for k := 0; k < immLen; k++ {
					if buf[p+1+k] != 0 {
						allZero = false
						break
					}
				}
				hasZeroEax = allZero
			}
			cur = p + 1 + immLen
			continue
		}
		if op == 0xc7 && p+1 < fnEnd && ((buf[p+1]>>3)&7) == 0 {
			m := buf[p+1]
			ml := x64ModrmLen(buf, p+1, fnEnd)
			if ml < 0 || p+1+ml+4 > fnEnd {
				return false
			}
			rm := m & 7
			if rex&1 != 0 {
				rm |= 8
			}
			if ((m>>6)&3) == 3 && rm == 0 {
				hasZeroEax = binary.LittleEndian.Uint32(buf[p+1+ml:p+1+ml+4]) == 0
			}
			cur = p + 1 + ml + 4
			continue
		}
		if op == 0x83 {
			ml := x64ModrmLen(buf, p+1, fnEnd)
			if ml < 0 || p+1+ml+1 > fnEnd {
				return false
			}
			cur = p + 1 + ml + 1
			continue
		}
		if op == 0x81 {
			ml := x64ModrmLen(buf, p+1, fnEnd)
			if ml < 0 || p+1+ml+4 > fnEnd {
				return false
			}
			cur = p + 1 + ml + 4
			continue
		}
		if op == 0x89 || op == 0x8b || op == 0x8d {
			ml := x64ModrmLen(buf, p+1, fnEnd)
			if ml < 0 {
				return false
			}
			cur = p + 1 + ml
			continue
		}
		return false
	}
	return false
}

func skipX64Nops(buf []byte, off, limit int) int {
	cur := off
	for cur < limit {
		if buf[cur] == 0x90 {
			cur++
			continue
		}
		if buf[cur] == 0x66 && cur+1 < limit && buf[cur+1] == 0x90 {
			cur += 2
			continue
		}
		pNop := cur
		if buf[pNop] == 0x66 && pNop+1 < limit {
			pNop++
		}
		if buf[pNop] == 0x0f && pNop+1 < limit && buf[pNop+1] == 0x1f {
			ml := x64ModrmLen(buf, pNop+2, limit)
			if ml > 0 {
				cur = pNop + 2 + ml
				continue
			}
		}
		break
	}
	return cur
}

func findX64MismatchTrampolineEnd(buf []byte, startOff, expectedLoopTop, fnEnd int) int {
	cur := startOff
	limit := fnEnd
	if startOff+0x20 < limit {
		limit = startOff + 0x20
	}
	for steps := 0; cur >= startOff && cur < limit && steps < 8; steps++ {
		ptr := cur
		if buf[ptr] == 0x66 && ptr+1 < limit {
			ptr++
		}
		var rex byte
		if buf[ptr] >= 0x40 && buf[ptr] <= 0x4f {
			rex = buf[ptr]
			ptr++
			if ptr >= limit {
				return -1
			}
		}
		op := buf[ptr]
		if op == 0x90 {
			cur = ptr + 1
			continue
		}
		if op == 0x0f && ptr+1 < limit && buf[ptr+1] == 0x1f {
			ml := x64ModrmLen(buf, ptr+2, limit)
			if ml < 0 {
				return -1
			}
			cur = ptr + 2 + ml
			continue
		}
		if op == 0xeb && rex == 0 && ptr+2 <= fnEnd {
			dst := ptr + 2 + int(int8(buf[ptr+1]))
			if dst == expectedLoopTop {
				return ptr + 2
			}
			return -1
		}
		if op == 0xe9 && rex == 0 && ptr+5 <= fnEnd {
			dst := ptr + 5 + int(int32(binary.LittleEndian.Uint32(buf[ptr+1:ptr+5])))
			if dst == expectedLoopTop {
				return ptr + 5
			}
			return -1
		}
		if op == 0x89 || op == 0x8b || op == 0x8d || op == 0x31 || op == 0x33 {
			ml := x64ModrmLen(buf, ptr+1, limit)
			if ml < 0 {
				return -1
			}
			cur = ptr + 1 + ml
			continue
		}
		if op >= 0xb8 && op <= 0xbf {
			immLen := 4
			if rex&8 != 0 {
				immLen = 8
			}
			if ptr+1+immLen > limit {
				return -1
			}
			cur = ptr + 1 + immLen
			continue
		}
		if op == 0xc7 && ptr+1 < limit && ((buf[ptr+1]>>3)&7) == 0 {
			ml := x64ModrmLen(buf, ptr+1, limit)
			if ml < 0 || ptr+1+ml+4 > limit {
				return -1
			}
			cur = ptr + 1 + ml + 4
			continue
		}
		return -1
	}
	return -1
}

type x64Candidate struct {
	jOff          int
	jLen          int
	state         string
	patched       []byte
	hasMatchBody  bool
	isAllowedExit bool
}

func analyzeX64FreeTierInRange(buf []byte, format BinaryFormat, fn FuncRange) FreeTierAnalysis {
	fnStart, fnEnd := fn.Start, fn.End
	var candidates []x64Candidate
	seenJOff := make(map[int]bool)

	for p := fnStart; p < fnEnd-24; p++ {
		cmpLen := 0
		if (buf[p] == 0x48 || buf[p] == 0x49) && buf[p+1] == 0x83 && (buf[p+2]&0xf8) == 0xf8 && buf[p+3] == 0x09 {
			cmpLen = 4
		} else if buf[p] == 0x83 && (buf[p+1]&0xf8) == 0xf8 && buf[p+2] == 0x09 &&
			!(p > fnStart && (buf[p-1] == 0x48 || buf[p-1] == 0x49)) {
			cmpLen = 3
		} else {
			continue
		}

		jOff := p + cmpLen
		if seenJOff[jOff] {
			continue
		}
		br, ok := decodeX64JneOrJmp(buf, jOff, fnEnd)
		if !ok {
			continue
		}

		afterBr := jOff + br.length
		searchEnd := afterBr + 24
		if searchEnd > fnEnd {
			searchEnd = fnEnd
		}
		relFree := bytes.Index(buf[afterBr:searchEnd], freeTieLiteral)
		if relFree < 0 || relFree > 16 {
			continue
		}
		freeIdx := afterBr + relFree

		tailEnd := -1
		loopTop := -1
		tailIsJe := false
		tailCmpPos := -1
		tailScanEnd := freeIdx + 0x30
		if fnEnd-6 < tailScanEnd {
			tailScanEnd = fnEnd - 6
		}
		for q := freeIdx + 8; q < tailScanEnd; q++ {
			nextQ := -1
			if buf[q] == 0x80 && (buf[q+1]&0xf8) == 0x78 && buf[q+2] == 0x08 && buf[q+3] == 0x72 {
				nextQ = q + 4
			} else if buf[q] == 0x80 && buf[q+1] == 0x7c && buf[q+3] == 0x08 && buf[q+4] == 0x72 {
				nextQ = q + 5
			}
			if nextQ < 0 || nextQ+2 > fnEnd {
				continue
			}
			lim := nextQ + 16
			if fnEnd < lim {
				lim = fnEnd
			}
			brQ := skipX64Nops(buf, nextQ, lim)
			if brQ+2 > fnEnd {
				continue
			}
			tTarget := -1
			tEnd := -1
			isJe := false
			if buf[brQ] == 0x0f && buf[brQ+1] == 0x85 && brQ+6 <= fnEnd {
				tTarget = brQ + 6 + int(int32(binary.LittleEndian.Uint32(buf[brQ+2:brQ+6])))
				tEnd = brQ + 6
			} else if buf[brQ] == 0x75 {
				tTarget = brQ + 2 + int(int8(buf[brQ+1]))
				tEnd = brQ + 2
			} else if buf[brQ] == 0x0f && buf[brQ+1] == 0x84 && brQ+6 <= fnEnd {
				tTarget = brQ + 6 + int(int32(binary.LittleEndian.Uint32(buf[brQ+2:brQ+6])))
				tEnd = brQ + 6
				isJe = true
			} else if buf[brQ] == 0x74 {
				tTarget = brQ + 2 + int(int8(buf[brQ+1]))
				tEnd = brQ + 2
				isJe = true
			}
			if tTarget >= fnStart && tTarget < p {
				loopTop = tTarget
				tailEnd = tEnd
				tailIsJe = isJe
				tailCmpPos = q
				break
			}
		}
		if tailEnd < 0 || loopTop < 0 {
			continue
		}

		isAllowedExit := false
		hasMatchBody := false

		if tailIsJe {
			trampLim := tailEnd + 0x20
			if fnEnd < trampLim {
				trampLim = fnEnd
			}
			if br.target < tailEnd || br.target >= trampLim {
				continue
			}
			hasInterJne := false
			for m := freeIdx + 8; m < tailCmpPos; m++ {
				if buf[m] == 0x75 && m+2 <= tailCmpPos && m+2+int(int8(buf[m+1])) == br.target {
					hasInterJne = true
					break
				}
				if buf[m] == 0x0f && buf[m+1] == 0x85 && m+6 <= tailCmpPos &&
					m+6+int(int32(binary.LittleEndian.Uint32(buf[m+2:m+6]))) == br.target {
					hasInterJne = true
					break
				}
			}
			if !hasInterJne {
				continue
			}
			trampolineEnd := findX64MismatchTrampolineEnd(buf, br.target, loopTop, fnEnd)
			if trampolineEnd < 0 {
				continue
			}
			loopScanEnd := loopTop + 0x48
			if p < loopScanEnd {
				loopScanEnd = p
			}
			hasExit := false
			for r := loopTop; r < loopScanEnd-2; r++ {
				dest := -1
				if buf[r] == 0x0f && buf[r+1] >= 0x80 && buf[r+1] <= 0x8f && r+6 <= fnEnd {
					dest = r + 6 + int(int32(binary.LittleEndian.Uint32(buf[r+2:r+6])))
				} else if buf[r] >= 0x70 && buf[r] <= 0x7f {
					dest = r + 2 + int(int8(buf[r+1]))
				}
				if dest >= trampolineEnd && dest < fnEnd {
					hasExit = true
					break
				}
			}
			if !hasExit || isX64EarlyReturnNil(buf, br.target, fnEnd) {
				continue
			}
			hasMatchBody = true
		} else {
			loopScanEnd := loopTop + 0x48
			if p < loopScanEnd {
				loopScanEnd = p
			}
			var exitDests []int
			for r := loopTop; r < loopScanEnd-2; r++ {
				dest := -1
				if buf[r] == 0x0f && buf[r+1] >= 0x80 && buf[r+1] <= 0x8f && r+6 <= fnEnd {
					dest = r + 6 + int(int32(binary.LittleEndian.Uint32(buf[r+2:r+6])))
				} else if buf[r] >= 0x70 && buf[r] <= 0x7f {
					dest = r + 2 + int(int8(buf[r+1]))
				}
				if dest >= tailEnd && dest < fnEnd {
					exitDests = append(exitDests, dest)
				}
			}
			if len(exitDests) == 0 {
				continue
			}
			immBreak := -1
			if tailEnd+2 <= fnEnd && buf[tailEnd] == 0xeb {
				immBreak = tailEnd + 2 + int(int8(buf[tailEnd+1]))
			} else if tailEnd+5 <= fnEnd && buf[tailEnd] == 0xe9 {
				immBreak = tailEnd + 5 + int(int32(binary.LittleEndian.Uint32(buf[tailEnd+1:tailEnd+5])))
			}
			isBreakOnly := false
			if immBreak >= 0 {
				for _, d := range exitDests {
					if d == immBreak {
						isBreakOnly = true
						break
					}
				}
			}
			checkPos := tailEnd
			if immBreak >= 0 {
				checkPos = immBreak
			}
			isEarlyRet := !isBreakOnly && isX64EarlyReturnNil(buf, checkPos, fnEnd)
			isAllowedExit = isBreakOnly || isEarlyRet
			if !isAllowedExit && br.target == loopTop {
				for _, d := range exitDests {
					if d > tailEnd+0x10 {
						hasMatchBody = true
						break
					}
				}
			}
		}

		seenJOff[jOff] = true
		candidates = append(candidates, x64Candidate{
			jOff:          jOff,
			jLen:          br.length,
			state:         br.state,
			patched:       br.patched,
			hasMatchBody:  hasMatchBody,
			isAllowedExit: isAllowedExit,
		})
	}

	return finalizeFreeTierCandidates(buf, format, ArchAMD64, fn.Name, candidates)
}

func finalizeFreeTierCandidates(buf []byte, format BinaryFormat, arch BinaryArch, fnName string, candidates []x64Candidate) FreeTierAnalysis {
	var ineligible, allowed []x64Candidate
	for _, c := range candidates {
		if c.hasMatchBody {
			ineligible = append(ineligible, c)
		} else if c.isAllowedExit {
			allowed = append(allowed, c)
		}
	}
	if len(ineligible) == 0 {
		return FreeTierAnalysis{Format: format, Arch: arch, Status: "pattern_missing", FnName: fnName}
	}
	if len(ineligible) > 1 {
		return FreeTierAnalysis{Format: format, Arch: arch, Status: "ambiguous", FnName: fnName}
	}
	for _, a := range allowed {
		if a.state != "unpatched" {
			return FreeTierAnalysis{Format: format, Arch: arch, Status: "corrupted_allowed_tiers", FnName: fnName}
		}
	}
	hit := ineligible[0]
	return FreeTierAnalysis{
		Format:       format,
		Arch:         arch,
		Status:       hit.state,
		FnName:       fnName,
		BranchOffset: hit.jOff,
		BeforeBytes:  append([]byte(nil), buf[hit.jOff:hit.jOff+hit.jLen]...),
		AfterBytes:   hit.patched,
	}
}

// --- ARM64 Adaptive Analyzer ---

func signExtend32(val uint32, bits int) int {
	shift := 32 - bits
	return int(int32(val<<shift) >> shift)
}

func decodeArm64BneTarget(w uint32, instrOff int) (int, bool) {
	if (w & 0xff00001f) != 0x54000001 {
		return 0, false
	}
	imm19 := signExtend32((w>>5)&0x7ffff, 19)
	return instrOff + imm19*4, true
}

func decodeArm64CondBranchTarget(w uint32, instrOff int) (int, bool) {
	if (w & 0xff000010) != 0x54000000 {
		return 0, false
	}
	imm19 := signExtend32((w>>5)&0x7ffff, 19)
	return instrOff + imm19*4, true
}

func decodeArm64UncondBranchTarget(w uint32, instrOff int) (int, bool) {
	if (w & 0xfc000000) != 0x14000000 {
		return 0, false
	}
	imm26 := signExtend32(w&0x03ffffff, 26)
	return instrOff + imm26*4, true
}

func isArm64EarlyReturnNil(buf []byte, startOff, fnEnd int) bool {
	if startOff < 0 || startOff+4 > fnEnd {
		return false
	}
	pos := startOff
	if jt, ok := decodeArm64UncondBranchTarget(binary.LittleEndian.Uint32(buf[pos:pos+4]), pos); ok && jt >= 0 && jt+4 <= fnEnd {
		pos = jt
	}
	limit := pos + 0x28
	if fnEnd < limit {
		limit = fnEnd
	}
	hasZeroX0 := false
	for off := pos; off+4 <= limit; off += 4 {
		w := binary.LittleEndian.Uint32(buf[off : off+4])
		if (w&0xfc000000) == 0x94000000 || (w&0xfffffc1f) == 0xd63f0000 {
			return false
		}
		if w == 0xaa1f03e0 || w == 0x2a1f03e0 || w == 0xd2800000 || w == 0x52800000 {
			hasZeroX0 = true
		}
		if w == 0xd65f03c0 {
			return hasZeroX0
		}
	}
	return false
}

func analyzeARM64FreeTierInRange(buf []byte, format BinaryFormat, fn FuncRange) FreeTierAnalysis {
	fnStart, fnEnd := fn.Start, fn.End
	var candidates []x64Candidate

	for p := fnStart; p <= fnEnd-20; p += 4 {
		w0 := binary.LittleEndian.Uint32(buf[p : p+4])
		if (w0 & 0x7ffffc1f) != 0x7100241f {
			continue
		}
		w1 := binary.LittleEndian.Uint32(buf[p+4 : p+8])
		state := ""
		target, ok := decodeArm64BneTarget(w1, p+4)
		if ok {
			state = "unpatched"
		} else if target, ok = decodeArm64UncondBranchTarget(w1, p+4); ok {
			state = "patched"
		} else {
			continue
		}

		off26 := (target - (p + 4)) / 4
		if (target-(p+4))%4 != 0 || off26 < -(1<<25) || off26 >= (1<<25) {
			continue
		}
		patchedWord := uint32(0x14000000 | (off26 & 0x03ffffff))
		patchedBytes := make([]byte, 4)
		binary.LittleEndian.PutUint32(patchedBytes, patchedWord)

		if target >= fnStart && target < p {
			tailEnd := -1
			interBne := 0
			lim := p + 0x48
			if fnEnd-8 < lim {
				lim = fnEnd - 8
			}
			for q := p + 8; q <= lim; q += 4 {
				wq0 := binary.LittleEndian.Uint32(buf[q : q+4])
				wq1 := binary.LittleEndian.Uint32(buf[q+4 : q+8])
				if (wq0 & 0x7ffffc1f) == 0x7101c81f {
					if qt, ok := decodeArm64BneTarget(wq1, q+4); ok && qt == target {
						tailEnd = q + 8
						break
					}
				}
				if qt, ok := decodeArm64BneTarget(wq0, q); ok && qt == target {
					interBne++
				}
			}
			if tailEnd < 0 || interBne < 1 {
				continue
			}

			var exitDests []int
			scanEnd := target + 0x30
			if p < scanEnd {
				scanEnd = p
			}
			for r := target; r < scanEnd; r += 4 {
				wr := binary.LittleEndian.Uint32(buf[r : r+4])
				if dest, ok := decodeArm64CondBranchTarget(wr, r); ok && dest >= tailEnd {
					exitDests = append(exitDests, dest)
				}
			}
			if len(exitDests) == 0 {
				continue
			}
			isBreakOnly := true
			for _, d := range exitDests {
				if d != tailEnd {
					isBreakOnly = false
					break
				}
			}
			isEarlyRet := !isBreakOnly && isArm64EarlyReturnNil(buf, tailEnd, fnEnd)
			isAllowed := isBreakOnly || isEarlyRet
			hasMatch := false
			if !isAllowed {
				for _, d := range exitDests {
					if d > tailEnd {
						hasMatch = true
						break
					}
				}
			}
			candidates = append(candidates, x64Candidate{
				jOff: p + 4, jLen: 4, state: state, patched: patchedBytes,
				hasMatchBody: hasMatch, isAllowedExit: isAllowed,
			})
			continue
		}

		// Continue-capture trampoline layout (agy >= 1.5.28)
		trampMax := p + 0x50
		if fnEnd < trampMax {
			trampMax = fnEnd
		}
		if target <= p+4 || target >= trampMax {
			continue
		}
		tailEnd, loopTop, interBne := -1, -1, 0
		lim := p + 0x48
		if fnEnd-8 < lim {
			lim = fnEnd - 8
		}
		for q := p + 8; q <= lim; q += 4 {
			wq0 := binary.LittleEndian.Uint32(buf[q : q+4])
			wq1 := binary.LittleEndian.Uint32(buf[q+4 : q+8])
			if (wq0&0x7ffffc1f) == 0x7101c81f && (wq1&0xff00001f) == 0x54000000 {
				beqTarget := q + 4 + signExtend32((wq1>>5)&0x7ffff, 19)*4
				if beqTarget >= fnStart && beqTarget < p {
					loopTop = beqTarget
					tailEnd = q + 8
					break
				}
			}
			if qt, ok := decodeArm64BneTarget(wq0, q); ok && qt == target {
				interBne++
			}
		}
		if tailEnd < 0 || loopTop < 0 || interBne < 1 {
			continue
		}
		tailLim := tailEnd + 0x18
		if fnEnd < tailLim {
			tailLim = fnEnd
		}
		if target < tailEnd || target >= tailLim {
			continue
		}
		trampolineEnd := -1
		tLim := target + 0x18
		if fnEnd-4 < tLim {
			tLim = fnEnd - 4
		}
		for off := target; off <= tLim; off += 4 {
			wt := binary.LittleEndian.Uint32(buf[off : off+4])
			if (wt&0xfc000000) == 0x94000000 || (wt&0xfffffc1f) == 0xd63f0000 || wt == 0xd65f03c0 {
				break
			}
			if dst, ok := decodeArm64UncondBranchTarget(wt, off); ok && dst == loopTop {
				trampolineEnd = off + 4
				break
			}
		}
		if trampolineEnd < 0 {
			continue
		}
		scanEnd := loopTop + 0x48
		if p < scanEnd {
			scanEnd = p
		}
		hasExit := false
		for r := loopTop; r < scanEnd; r += 4 {
			wr := binary.LittleEndian.Uint32(buf[r : r+4])
			if dest, ok := decodeArm64CondBranchTarget(wr, r); ok && dest >= trampolineEnd && dest < fnEnd {
				hasExit = true
				break
			}
		}
		if !hasExit {
			continue
		}
		candidates = append(candidates, x64Candidate{
			jOff: p + 4, jLen: 4, state: state, patched: patchedBytes,
			hasMatchBody: true, isAllowedExit: false,
		})
	}

	return finalizeFreeTierCandidates(buf, format, ArchARM64, fn.Name, candidates)
}

// --- 1.5.28+ Selected-Tier Convergence Gate Fallback ---

func analyzeX64SelectedTierGate(buf []byte, format BinaryFormat, fn FuncRange) FreeTierAnalysis {
	type gateHit struct {
		off     int
		state   string
		patched []byte
	}
	var hits []gateHit
	for p := fn.Start; p <= fn.End-6; p++ {
		var target int
		var state string
		var patched []byte

		if buf[p] == 0x0f && buf[p+1] == 0x84 {
			rel32 := int(int32(binary.LittleEndian.Uint32(buf[p+2 : p+6])))
			target = p + 6 + rel32
			state = "unpatched"
			patched = []byte{0x90, 0xe9, buf[p+2], buf[p+3], buf[p+4], buf[p+5]}
		} else if buf[p] == 0x90 && buf[p+1] == 0xe9 {
			rel32 := int(int32(binary.LittleEndian.Uint32(buf[p+2 : p+6])))
			target = p + 6 + rel32
			state = "patched"
			patched = append([]byte(nil), buf[p:p+6]...)
		} else if buf[p] == 0xe9 && buf[p+5] == 0x90 {
			rel32 := int(int32(binary.LittleEndian.Uint32(buf[p+1 : p+5])))
			target = p + 5 + rel32
			state = "patched"
			patched = append([]byte(nil), buf[p:p+6]...)
		} else {
			continue
		}

		if target > p+6 && target < fn.End && isX64EarlyReturnNil(buf, target, fn.End) {
			hits = append(hits, gateHit{off: p, state: state, patched: patched})
			p += 5
		}
	}

	if len(hits) == 0 {
		return FreeTierAnalysis{Format: format, Arch: ArchAMD64, Status: "pattern_missing", FnName: fn.Name}
	}
	if len(hits) > 1 {
		return FreeTierAnalysis{Format: format, Arch: ArchAMD64, Status: "ambiguous", FnName: fn.Name}
	}
	h := hits[0]
	return FreeTierAnalysis{
		Format:       format,
		Arch:         ArchAMD64,
		Status:       h.state,
		FnName:       fn.Name,
		BranchOffset: h.off,
		BeforeBytes:  append([]byte(nil), buf[h.off:h.off+6]...),
		AfterBytes:   h.patched,
	}
}

func analyzeARM64SelectedTierGate(buf []byte, format BinaryFormat, fn FuncRange) FreeTierAnalysis {
	var cbzHits, bHits []FreeTierAnalysis
	for p := fn.Start; p <= fn.End-4; p += 4 {
		w := binary.LittleEndian.Uint32(buf[p : p+4])
		if (w & 0x7f000000) == 0x34000000 {
			imm19 := signExtend32((w>>5)&0x7ffff, 19)
			target := p + imm19*4
			if target > p && target < fn.End && isArm64EarlyReturnNil(buf, target, fn.End) {
				off26 := (target - p) / 4
				if (target-p)%4 == 0 && off26 >= -(1<<25) && off26 < (1<<25) {
					patchedWord := uint32(0x14000000 | (off26 & 0x03ffffff))
					patchedBytes := make([]byte, 4)
					binary.LittleEndian.PutUint32(patchedBytes, patchedWord)
					cbzHits = append(cbzHits, FreeTierAnalysis{
						Format:       format,
						Arch:         ArchARM64,
						Status:       "unpatched",
						FnName:       fn.Name,
						BranchOffset: p,
						BeforeBytes:  append([]byte(nil), buf[p:p+4]...),
						AfterBytes:   patchedBytes,
					})
				}
			}
			continue
		}
		if target, ok := decodeArm64UncondBranchTarget(w, p); ok {
			if target > p && target < fn.End && isArm64EarlyReturnNil(buf, target, fn.End) {
				bHits = append(bHits, FreeTierAnalysis{
					Format:       format,
					Arch:         ArchARM64,
					Status:       "patched",
					FnName:       fn.Name,
					BranchOffset: p,
					BeforeBytes:  append([]byte(nil), buf[p:p+4]...),
					AfterBytes:   append([]byte(nil), buf[p:p+4]...),
				})
			}
		}
	}

	if len(cbzHits) > 1 {
		return FreeTierAnalysis{Format: format, Arch: ArchARM64, Status: "ambiguous", FnName: fn.Name}
	}
	if len(cbzHits) == 1 {
		return cbzHits[0]
	}
	if len(bHits) > 1 {
		return FreeTierAnalysis{Format: format, Arch: ArchARM64, Status: "ambiguous", FnName: fn.Name}
	}
	if len(bHits) == 1 {
		return bHits[0]
	}
	return FreeTierAnalysis{Format: format, Arch: ArchARM64, Status: "pattern_missing", FnName: fn.Name}
}
