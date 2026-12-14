package patcher

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"
)

func TestAnalyzeX64FreeTierContinueCaptureLayout(t *testing.T) {
	// Synthetic x86-64 function matching the agy >= 1.5.28 / 2.40.0 continue-capture layout:
	// loopTop (0x00): jb/je exit -> cmp r9, 9 -> jne trampoline -> "free-tie" -> cmp [ptr+8], 'r' -> je loopTop
	fn := make([]byte, 0x100)
	// loopTop at 0x00: cmp rax, rbx; jb 0x60 (loop exit to >= trampolineEnd)
	fn[0x00] = 0x48
	fn[0x01] = 0x39
	fn[0x02] = 0xd8
	fn[0x03] = 0x72
	fn[0x04] = 0x5b // target = 0x05 + 0x5b = 0x60

	// 0x10: cmp r9, 9; jne 0x48 (trampoline)
	fn[0x10] = 0x49
	fn[0x11] = 0x83
	fn[0x12] = 0xf9
	fn[0x13] = 0x09
	fn[0x14] = 0x75
	fn[0x15] = 0x32 // target = 0x16 + 0x32 = 0x48

	// 0x16: mov r9, "free-tie"
	fn[0x16] = 0x49
	fn[0x17] = 0xb9
	copy(fn[0x18:0x20], []byte("free-tie"))

	// 0x24: intermediate jne to trampoline (0x48)
	fn[0x24] = 0x75
	fn[0x25] = 0x22 // 0x26 + 0x22 = 0x48

	// 0x30: cmp byte ptr [rax+8], 'r'; je loopTop (0x00)
	fn[0x30] = 0x80
	fn[0x31] = 0x78
	fn[0x32] = 0x08
	fn[0x33] = 0x72 // 'r'
	fn[0x34] = 0x74 // je
	fn[0x35] = 0xca // 0x36 - 0x36 = 0x00

	// 0x48: trampoline: nop; jmp loopTop (0x00)
	fn[0x48] = 0x90
	fn[0x49] = 0xeb
	fn[0x4a] = 0xb5 // 0x4b - 0x4b = 0x00

	res := analyzeX64FreeTierInRange(fn, FormatELF64, FuncRange{
		Name:  "google3/.../authclient.checkFreeTierEligibility",
		Start: 0,
		End:   len(fn),
	})
	if res.Status != "unpatched" {
		t.Fatalf("expected unpatched, got %q", res.Status)
	}
	if res.BranchOffset != 0x14 {
		t.Fatalf("expected branchOffset 0x14, got 0x%x", res.BranchOffset)
	}
	if !bytes.Equal(res.BeforeBytes, []byte{0x75, 0x32}) {
		t.Fatalf("unexpected before bytes: %x", res.BeforeBytes)
	}
	if !bytes.Equal(res.AfterBytes, []byte{0xeb, 0x32}) {
		t.Fatalf("unexpected after bytes: %x", res.AfterBytes)
	}

	// Apply patch and re-verify
	copy(fn[res.BranchOffset:res.BranchOffset+len(res.AfterBytes)], res.AfterBytes)
	res2 := analyzeX64FreeTierInRange(fn, FormatELF64, FuncRange{
		Name:  "google3/.../authclient.checkFreeTierEligibility",
		Start: 0,
		End:   len(fn),
	})
	if res2.Status != "patched" {
		t.Fatalf("expected patched, got %q", res2.Status)
	}
}

func TestAnalyzeARM64FreeTierClassicLayout(t *testing.T) {
	// Synthetic ARM64 function with classic layout:
	// 0x00: b.ne 0x50 (loop exit > tailEnd)
	// 0x10: cmp w1, #9; b.ne 0x00
	// 0x18: b.ne 0x00 (interBne)
	// 0x20: cmp w2, #'r'; b.ne 0x00 (tailEnd = 0x28)
	fn := make([]byte, 0x80)
	put := func(off int, w uint32) {
		binary.LittleEndian.PutUint32(fn[off:off+4], w)
	}
	imm19 := func(v int32) uint32 { return uint32(v) & 0x7ffff }
	// 0x00: b.eq +0x50 (exit to 0x50 > tailEnd 0x28) -> imm19 = 0x50/4 = 20
	put(0x00, 0x54000000|(imm19(20)<<5))
	// 0x10: cmp w1, #9 (0x7100243f)
	put(0x10, 0x7100243f)
	// 0x14: b.ne 0x00 -> imm19 = -5 (0x7fffb)
	put(0x14, 0x54000001|(imm19(-5)<<5))
	// 0x18: b.ne 0x00 -> imm19 = -6
	put(0x18, 0x54000001|(imm19(-6)<<5))
	// 0x20: cmp w2, #'r' (0x7101c85f)
	put(0x20, 0x7101c85f)
	// 0x24: b.ne 0x00 -> imm19 = -9
	put(0x24, 0x54000001|(imm19(-9)<<5))

	res := analyzeARM64FreeTierInRange(fn, FormatMachO, FuncRange{
		Name:  "google3/.../authclient.checkFreeTierEligibility",
		Start: 0,
		End:   len(fn),
	})
	if res.Status != "unpatched" {
		t.Fatalf("expected unpatched, got %q", res.Status)
	}
	if res.BranchOffset != 0x14 {
		t.Fatalf("expected branchOffset 0x14, got 0x%x", res.BranchOffset)
	}

	copy(fn[res.BranchOffset:res.BranchOffset+len(res.AfterBytes)], res.AfterBytes)
	res2 := analyzeARM64FreeTierInRange(fn, FormatMachO, FuncRange{
		Name:  "google3/.../authclient.checkFreeTierEligibility",
		Start: 0,
		End:   len(fn),
	})
	if res2.Status != "patched" {
		t.Fatalf("expected patched, got %q", res2.Status)
	}
}

func TestAnalyzeReal240Binary(t *testing.T) {
	const testBin = "/home/hokar/Applications/Antigravity-broken/resources/bin/language_server.bin"
	data, err := os.ReadFile(testBin)
	if err != nil {
		t.Skipf("real 2.40.0 binary not present: %v", err)
	}
	analyses, err := AnalyzeFreeTierBinary(data)
	if err != nil {
		t.Fatalf("AnalyzeFreeTierBinary failed: %v", err)
	}
	if len(analyses) != 1 {
		t.Fatalf("expected 1 slice, got %d", len(analyses))
	}
	a := analyses[0]
	if a.Status != "unpatched" && a.Status != "patched" {
		t.Fatalf("unexpected status on 2.40.0 binary: %+v", a)
	}
	if a.BranchOffset != 0x8038b84 {
		t.Fatalf("expected branchOffset 0x8038b84, got 0x%x", a.BranchOffset)
	}
}

// buildSyntheticELF64WithModuledata builds a minimal ELF64 binary with .text, .rodata (.gopclntab
// with pcHeader.textStart == 0), and .data (runtime.firstmoduledata) for testing Go 1.26+ resolution.
func buildSyntheticELF64WithModuledata(t *testing.T, machine uint16, fnBody []byte) ([]byte, int) {
	t.Helper()

	const (
		textOff   = 0x1000
		textVA    = uint64(0x401000)
		textSize  = 0x200
		mdTextVA  = uint64(0x401040) // non-zero offset from textVA to verify firstmoduledata.text is used
		fnEntry   = uint32(0x10)
		rodataOff = 0x1200
		rodataVA  = uint64(0x402000)
		rodataSz  = 0x200
		dataOff   = 0x1400
		dataVA    = uint64(0x403000)
		dataSz    = 0x100
		shstrOff  = 0x1500
	)

	shstr := "\x00.text\x00.rodata\x00.data\x00.shstrtab\x00"
	shoff := shstrOff + ((len(shstr) + 15) &^ 15)
	totalSize := shoff + 5*64
	buf := make([]byte, totalSize)

	// ELF64 header
	copy(buf[0:4], []byte{0x7f, 'E', 'L', 'F'})
	buf[4] = 2 // ELFCLASS64
	buf[5] = 1 // ELFDATA2LSB
	buf[6] = 1 // EV_CURRENT
	binary.LittleEndian.PutUint16(buf[16:18], 2) // ET_EXEC
	binary.LittleEndian.PutUint16(buf[18:20], machine)
	binary.LittleEndian.PutUint32(buf[20:24], 1)
	binary.LittleEndian.PutUint64(buf[40:48], uint64(shoff))
	binary.LittleEndian.PutUint16(buf[52:54], 64)
	binary.LittleEndian.PutUint16(buf[58:60], 64)
	binary.LittleEndian.PutUint16(buf[60:62], 5)
	binary.LittleEndian.PutUint16(buf[62:64], 4)

	// Place function body at mdTextVA + fnEntry
	fnFileOff := textOff + int(mdTextVA-textVA) + int(fnEntry)
	copy(buf[fnFileOff:fnFileOff+len(fnBody)], fnBody)

	// .gopclntab pcHeader at rodataOff (textStart == 0)
	const fnOff = uint64(0x80)
	const pclnOff = uint64(0x100)
	binary.LittleEndian.PutUint32(buf[rodataOff:rodataOff+4], 0xfffffff1)
	buf[rodataOff+6] = 1 // minLC
	buf[rodataOff+7] = 8 // ptrSize
	binary.LittleEndian.PutUint64(buf[rodataOff+8:rodataOff+16], 1)  // nfunc
	binary.LittleEndian.PutUint64(buf[rodataOff+24:rodataOff+32], 0) // textStart == 0
	binary.LittleEndian.PutUint64(buf[rodataOff+32:rodataOff+40], fnOff)
	binary.LittleEndian.PutUint64(buf[rodataOff+64:rodataOff+72], pclnOff)

	copy(buf[rodataOff+int(fnOff):], "google3/authclient.checkFreeTierEligibility\x00")

	functab := rodataOff + int(pclnOff)
	binary.LittleEndian.PutUint32(buf[functab:functab+4], fnEntry)
	binary.LittleEndian.PutUint32(buf[functab+4:functab+8], 0x10) // funcOff relative to functab
	binary.LittleEndian.PutUint32(buf[functab+8:functab+12], fnEntry+uint32(len(fnBody)))
	// _func struct at functab+0x10
	binary.LittleEndian.PutUint32(buf[functab+0x10:functab+0x14], fnEntry)
	binary.LittleEndian.PutUint32(buf[functab+0x14:functab+0x18], 0) // nameOff

	// runtime.firstmoduledata at dataOff
	binary.LittleEndian.PutUint64(buf[dataOff:dataOff+8], rodataVA)           // pcHeader
	binary.LittleEndian.PutUint64(buf[dataOff+8:dataOff+16], rodataVA+fnOff)  // funcnametab.ptr
	binary.LittleEndian.PutUint64(buf[dataOff+176:dataOff+184], mdTextVA)     // text
	binary.LittleEndian.PutUint64(buf[dataOff+184:dataOff+192], textVA+0x200) // etext

	// .shstrtab
	copy(buf[shstrOff:], shstr)

	writeShdr := func(idx int, nameOff uint32, shType uint32, flags, addr, off, size uint64) {
		p := shoff + idx*64
		binary.LittleEndian.PutUint32(buf[p:p+4], nameOff)
		binary.LittleEndian.PutUint32(buf[p+4:p+8], shType)
		binary.LittleEndian.PutUint64(buf[p+8:p+16], flags)
		binary.LittleEndian.PutUint64(buf[p+16:p+24], addr)
		binary.LittleEndian.PutUint64(buf[p+24:p+32], off)
		binary.LittleEndian.PutUint64(buf[p+32:p+40], size)
		binary.LittleEndian.PutUint64(buf[p+48:p+56], 8)
	}
	writeShdr(1, 1, 1, 6, textVA, textOff, textSize)
	writeShdr(2, 7, 1, 2, rodataVA, rodataOff, rodataSz)
	writeShdr(3, 15, 1, 3, dataVA, dataOff, dataSz)
	writeShdr(4, 21, 3, 0, 0, shstrOff, uint64(len(shstr)))

	return buf, fnFileOff
}

func TestGopclntabFirstModuledataZeroTextStartAndX64SelectedTierGate(t *testing.T) {
	// x86-64 selected-tier convergence gate:
	// 0x00: test al, al
	// 0x02: je +0x10 (0x02 + 6 + 0x10 = 0x18)
	// 0x18: xor eax, eax; ret
	fn := make([]byte, 0x40)
	fn[0x00] = 0x84
	fn[0x01] = 0xc0
	fn[0x02] = 0x0f
	fn[0x03] = 0x84
	binary.LittleEndian.PutUint32(fn[0x04:0x08], 0x10)
	fn[0x18] = 0x31
	fn[0x19] = 0xc0
	fn[0x1a] = 0xc3

	elfData, fnFileOff := buildSyntheticELF64WithModuledata(t, 62 /* EM_X86_64 */, fn)

	patched, analyses, changed, err := PatchFreeTierBytes(elfData)
	if err != nil {
		t.Fatalf("PatchFreeTierBytes failed: %v", err)
	}
	if !changed || len(analyses) != 1 {
		t.Fatalf("expected changed=true and 1 analysis, got changed=%v len=%d", changed, len(analyses))
	}
	a := analyses[0]
	if a.Status != "unpatched" {
		t.Fatalf("expected unpatched, got %q", a.Status)
	}
	if a.BranchOffset != fnFileOff+0x02 {
		t.Fatalf("expected branchOffset 0x%x, got 0x%x", fnFileOff+0x02, a.BranchOffset)
	}
	if !bytes.Equal(a.BeforeBytes, []byte{0x0f, 0x84, 0x10, 0x00, 0x00, 0x00}) {
		t.Fatalf("unexpected before bytes: %x", a.BeforeBytes)
	}
	if !bytes.Equal(a.AfterBytes, []byte{0x90, 0xe9, 0x10, 0x00, 0x00, 0x00}) {
		t.Fatalf("unexpected after bytes: %x", a.AfterBytes)
	}

	// Re-analyzing patched binary must report "patched" and changed=false.
	_, analyses2, changed2, err := PatchFreeTierBytes(patched)
	if err != nil {
		t.Fatalf("second PatchFreeTierBytes failed: %v", err)
	}
	if changed2 || len(analyses2) != 1 || analyses2[0].Status != "patched" {
		t.Fatalf("expected patched and changed=false, got changed=%v analyses=%+v", changed2, analyses2)
	}
}

func TestAnalyzeARM64SelectedTierGate(t *testing.T) {
	// ARM64 selected-tier convergence gate:
	// 0x04: cbz w0, +0x14 (target 0x18)
	// 0x18: mov x0, xzr (0xaa1f03e0); ret (0xd65f03c0)
	fn := make([]byte, 0x30)
	put := func(off int, w uint32) {
		binary.LittleEndian.PutUint32(fn[off:off+4], w)
	}
	imm19 := func(v int32) uint32 { return uint32(v) & 0x7ffff }
	put(0x04, 0x34000000|(imm19(5)<<5)) // cbz w0, +20 (0x04 + 20 = 0x18)
	put(0x18, 0xaa1f03e0)                // mov x0, xzr
	put(0x1c, 0xd65f03c0)                // ret

	elfData, fnFileOff := buildSyntheticELF64WithModuledata(t, 183 /* EM_AARCH64 */, fn)

	patched, analyses, changed, err := PatchFreeTierBytes(elfData)
	if err != nil {
		t.Fatalf("PatchFreeTierBytes ARM64 failed: %v", err)
	}
	if !changed || len(analyses) != 1 || analyses[0].Status != "unpatched" {
		t.Fatalf("expected unpatched ARM64 gate, got changed=%v analyses=%+v", changed, analyses)
	}
	if analyses[0].BranchOffset != fnFileOff+0x04 {
		t.Fatalf("expected branchOffset 0x%x, got 0x%x", fnFileOff+0x04, analyses[0].BranchOffset)
	}
	wantB := uint32(0x14000000 | 5)
	gotB := binary.LittleEndian.Uint32(analyses[0].AfterBytes)
	if gotB != wantB {
		t.Fatalf("expected patched word 0x%08x, got 0x%08x", wantB, gotB)
	}

	// Re-analyzing patched binary must report "patched" and changed=false.
	_, analyses2, changed2, err := PatchFreeTierBytes(patched)
	if err != nil {
		t.Fatalf("second PatchFreeTierBytes ARM64 failed: %v", err)
	}
	if changed2 || len(analyses2) != 1 || analyses2[0].Status != "patched" {
		t.Fatalf("expected patched ARM64 gate, got changed=%v analyses=%+v", changed2, analyses2)
	}
}

func TestSelectedTierGateAmbiguousFailClosed(t *testing.T) {
	// Two je -> early return nil gates in the same function must fail closed with "ambiguous".
	fn := make([]byte, 0x40)
	fn[0x00] = 0x0f
	fn[0x01] = 0x84
	binary.LittleEndian.PutUint32(fn[0x02:0x06], 0x1a) // -> 0x20
	fn[0x08] = 0x0f
	fn[0x09] = 0x84
	binary.LittleEndian.PutUint32(fn[0x0a:0x0e], 0x12) // -> 0x20
	fn[0x20] = 0x31
	fn[0x21] = 0xc0
	fn[0x22] = 0xc3

	res := analyzeX64SelectedTierGate(fn, FormatELF64, FuncRange{
		Name:  "google3/authclient.checkFreeTierEligibility",
		Start: 0,
		End:   len(fn),
	})
	if res.Status != "ambiguous" {
		t.Fatalf("expected ambiguous, got %q", res.Status)
	}
}
