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
