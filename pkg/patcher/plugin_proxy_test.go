package patcher

import (
	"encoding/binary"
	"testing"
)

func TestLoopbackDialStubLayout(t *testing.T) {
	const caveVA = uint64(0x773aaa4)
	const isBlockedVA = uint64(0x7737700)

	stub, err := LoopbackDialStub(caveVA, isBlockedVA)
	if err != nil {
		t.Fatalf("LoopbackDialStub failed: %v", err)
	}
	if len(stub) != loopbackDialStubLen {
		t.Fatalf("expected stub len %d, got %d", loopbackDialStubLen, len(stub))
	}

	// Verify jne orig targets exact offset 23 (0xe9 jmp isBlockedIP)
	if stub[3] != 0x75 || 5+int(stub[4]) != 23 {
		t.Fatalf("first jne target mismatch: 5+%d != 23", stub[4])
	}
	if stub[18] != 0x75 || 20+int(stub[19]) != 23 {
		t.Fatalf("second jne target mismatch: 20+%d != 23", stub[19])
	}
	// Verify movabs r8 encodes ::ffff:127.0.0.1 (any port allowed)
	gotIP := binary.LittleEndian.Uint64(stub[7:15])
	if gotIP != loopbackV4Mapped {
		t.Fatalf("expected loopbackV4Mapped 0x%x, got 0x%x", loopbackV4Mapped, gotIP)
	}
	// Verify allow path: xor eax, eax; ret
	if stub[20] != 0x31 || stub[21] != 0xc0 || stub[22] != 0xc3 {
		t.Fatalf("unexpected allow epilogue: %x", stub[20:23])
	}
	// Verify tail jmp targets isBlockedIP
	if stub[23] != 0xe9 {
		t.Fatalf("expected jmp opcode 0xe9 at offset 23, got 0x%x", stub[23])
	}
	rel := int32(binary.LittleEndian.Uint32(stub[24:28]))
	dest := uint64(int64(caveVA) + 23 + 5 + int64(rel))
	if dest != isBlockedVA {
		t.Fatalf("expected tail jmp dest 0x%x, got 0x%x", isBlockedVA, dest)
	}
}

func TestFindTextCodeCave(t *testing.T) {
	buf := make([]byte, 128)
	for i := 50; i < 80; i++ {
		buf[i] = 0xcc
	}
	if got := findTextCodeCave(buf, 0, len(buf), loopbackDialStubLen); got != 50 {
		t.Fatalf("expected cave at 50, got %d", got)
	}
	if got := findTextCodeCave(buf, 0, len(buf), 31); got != -1 {
		t.Fatalf("expected -1 when cave too small, got %d", got)
	}
}

func TestPatchSafeDialLoopbackFailClosedOnLegacy(t *testing.T) {
	legacy := []byte("not-a-go-binary-without-safedialcontrol")
	patched, already, _, err := PatchSafeDialLoopbackInBytes(legacy)
	if err != nil {
		t.Fatalf("expected nil err on legacy binary, got %v", err)
	}
	if patched || already {
		t.Fatalf("expected no-op on legacy binary, got patched=%v already=%v", patched, already)
	}
}
