package patcher

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
)

const (
	// loopbackV4Mapped is netip.Addr representation of IPv4-mapped 127.0.0.1 (::ffff:127.0.0.1).
	loopbackV4Mapped uint64 = 0x0000ffff7f000001
	// loopbackDialStubLen is the exact byte length of the x86-64 loopback-allow stub.
	loopbackDialStubLen = 28
)

// LoopbackDialStub builds a 28-byte x86-64 trampoline stub for
// google3/devtools/ai/sandbox/proxy.safeDialControl that allows loopback 127.0.0.1
// on ANY port (supporting v2rayN, Xray, sing-box, Clash, Hiddify, NekoBox, etc.)
// while chaining all other addresses (169.254.x.x metadata, LAN private ranges, etc.)
// straight into the original isBlockedIP check.
//
// In TUN/VPN mode (no HTTP_PROXY/HTTPS_PROXY set), plugin traffic already routes
// directly through the OS tunnel without hitting 127.0.0.1.
func LoopbackDialStub(caveVA, isBlockedIPVA uint64) ([]byte, error) {
	const origOff = 23
	rel := int64(isBlockedIPVA) - int64(caveVA+origOff+5)
	if rel < math.MinInt32 || rel > math.MaxInt32 {
		return nil, fmt.Errorf("isBlockedIP target out of rel32 range from cave 0x%x", caveVA)
	}

	stub := make([]byte, loopbackDialStubLen)
	n := 0
	// 0..3: test rax, rax
	copy(stub[n:], []byte{0x48, 0x85, 0xc0})
	n += 3
	// 3..5: jne orig (skip 10 + 3 + 2 + 2 + 1 = 18 bytes -> 0x12)
	copy(stub[n:], []byte{0x75, 0x12})
	n += 2
	// 5..15: movabs r8, 0x0000ffff7f000001 (::ffff:127.0.0.1)
	copy(stub[n:], []byte{0x49, 0xb8})
	n += 2
	binary.LittleEndian.PutUint64(stub[n:], loopbackV4Mapped)
	n += 8
	// 15..18: cmp r8, rbx
	copy(stub[n:], []byte{0x49, 0x39, 0xd8})
	n += 3
	// 18..20: jne orig (skip 2 + 1 = 3 bytes -> 0x03)
	copy(stub[n:], []byte{0x75, 0x03})
	n += 2
	// 20..22: xor eax, eax (return false = not blocked)
	copy(stub[n:], []byte{0x31, 0xc0})
	n += 2
	// 22..23: ret
	stub[n] = 0xc3
	n++
	// 23..28 (origOff): jmp isBlockedIP
	stub[n] = 0xe9
	n++
	binary.LittleEndian.PutUint32(stub[n:], uint32(int32(rel)))
	n += 4

	if n != loopbackDialStubLen {
		return nil, fmt.Errorf("internal error: unexpected stub length %d", n)
	}
	return stub, nil
}

// findRel32CallInFn returns the offset within fnBytes of the first x86-64 `call rel32`
// instruction whose target virtual address equals targetVA.
func findRel32CallInFn(fnBytes []byte, fnVA, targetVA uint64) int {
	for i := 0; i+5 <= len(fnBytes); i++ {
		if fnBytes[i] != 0xe8 {
			continue
		}
		disp := int32(binary.LittleEndian.Uint32(fnBytes[i+1 : i+5]))
		dest := int64(fnVA) + int64(i) + 5 + int64(disp)
		if uint64(dest) == targetVA {
			return i
		}
	}
	return -1
}

// findTextCodeCave searches for a contiguous run of 0xcc padding bytes of at least minLen
// in [searchStart, searchEnd) within buf.
func findTextCodeCave(buf []byte, searchStart, searchEnd, minLen int) int {
	if searchStart < 0 {
		searchStart = 0
	}
	if searchEnd > len(buf) {
		searchEnd = len(buf)
	}
	run := 0
	start := 0
	for i := searchStart; i < searchEnd; i++ {
		if buf[i] == 0xcc {
			if run == 0 {
				start = i
			}
			run++
			if run >= minLen {
				return start
			}
		} else {
			run = 0
		}
	}
	return -1
}

// PatchSafeDialLoopbackInBytes applies an additive, fail-closed, port-agnostic loopback
// allowance to sandbox/proxy.safeDialControl inside an amd64 Go binary.
//
// For older binaries without safeDialControl or with unrecognized layouts, it returns
// (false, false, 0, nil) without modifying data.
func PatchSafeDialLoopbackInBytes(data []byte) (patched bool, already bool, callOff int, err error) {
	slices, sErr := inspectBinarySlices(data, []string{
		"sandbox/proxy.safeDialControl",
		"sandbox/proxy.isBlockedIP",
		"net/netip.ParseAddrPort",
	})
	if sErr != nil {
		return false, false, 0, nil
	}

	for _, s := range slices {
		if s.Arch != ArchAMD64 {
			continue
		}
		sd, okSD := s.Funcs["sandbox/proxy.safeDialControl"]
		ib, okIB := s.Funcs["sandbox/proxy.isBlockedIP"]
		pa, okPA := s.Funcs["net/netip.ParseAddrPort"]
		if !okSD || !okIB || !okPA {
			continue
		}
		if sd.Start < 0 || sd.End > len(data) || sd.End <= sd.Start {
			continue
		}

		// Compute the delta-invariant target distance between isBlockedIP and ParseAddrPort.
		// On Go 1.26+ binaries where firstmoduledata.text is slightly offset from .text
		// (e.g. +0x80 in v2.42.0), (ib.Start - pa.Start) remains exact even if raw FuncRange
		// values share a constant base shift.
		wantDelta := int64(ib.Start) - int64(pa.Start)
		winEnd := sd.End + 0x200
		if winEnd > len(data) {
			winEnd = len(data)
		}
		fnBytes := data[sd.Start:winEnd]
		fnVA := uint64(sd.Start)

		type callSite struct {
			pos  int
			dest uint64
		}
		var calls []callSite
		for i := 0; i+5 <= len(fnBytes); i++ {
			if fnBytes[i] != 0xe8 {
				continue
			}
			disp := int32(binary.LittleEndian.Uint32(fnBytes[i+1 : i+5]))
			dest := int64(fnVA) + int64(i) + 5 + int64(disp)
			if dest > 0 && dest < int64(len(data)) {
				calls = append(calls, callSite{pos: i, dest: uint64(dest)})
			}
		}

		// 1. Check unpatched: find parseCall < blockCall where (blockCall.dest - parseCall.dest) == wantDelta
		//    and blockCall is immediately followed by `test al, al` (84 c0).
		for a := 0; a < len(calls); a++ {
			for b := a + 1; b < len(calls); b++ {
				if calls[b].pos+7 > len(fnBytes) || !bytes.Equal(fnBytes[calls[b].pos+5:calls[b].pos+7], []byte{0x84, 0xc0}) {
					continue
				}
				if int64(calls[b].dest)-int64(calls[a].dest) == wantDelta {
					ibVA := calls[b].dest
					// Verify destination is a real distance near ib.Start (<= 0x2000 shift)
					shift := int64(ibVA) - int64(ib.Start)
					if shift < -0x2000 || shift > 0x2000 {
						continue
					}
					// Find a 0xcc cave within 2MB after safeDialControl
					caveOff := findTextCodeCave(data, sd.End, sd.End+0x200000, loopbackDialStubLen)
					if caveOff < 0 {
						return false, false, 0, fmt.Errorf("no %d-byte 0xcc code cave found near safeDialControl", loopbackDialStubLen)
					}
					caveVA := uint64(caveOff)
					stub, stubErr := LoopbackDialStub(caveVA, ibVA)
					if stubErr != nil {
						return false, false, 0, stubErr
					}
					callPos := calls[b].pos
					rel := int64(caveVA) - int64(fnVA+uint64(callPos)+5)
					if rel < math.MinInt32 || rel > math.MaxInt32 {
						return false, false, 0, fmt.Errorf("safeDialControl cave out of rel32 range")
					}
					copy(data[caveOff:caveOff+loopbackDialStubLen], stub)
					binary.LittleEndian.PutUint32(fnBytes[callPos+1:callPos+5], uint32(int32(rel)))
					return true, false, sd.Start + callPos, nil
				}
			}
		}

		// 2. Check already patched: any `call rel32` followed by `test al, al` targeting our exact stub.
		for _, c := range calls {
			if c.pos+7 > len(fnBytes) || !bytes.Equal(fnBytes[c.pos+5:c.pos+7], []byte{0x84, 0xc0}) {
				continue
			}
			dest := int(c.dest)
			if dest < 0 || dest+loopbackDialStubLen > len(data) {
				continue
			}
			// Must start with our exact 20-byte prefix (test rax,rax; jne; movabs r8, ::ffff:127.0.0.1; cmp r8,rbx; jne; xor eax,eax; ret; jmp)
			if bytes.Equal(data[dest:dest+5], []byte{0x48, 0x85, 0xc0, 0x75, 0x12}) &&
				bytes.Equal(data[dest+5:dest+7], []byte{0x49, 0xb8}) &&
				binary.LittleEndian.Uint64(data[dest+7:dest+15]) == loopbackV4Mapped &&
				bytes.Equal(data[dest+15:dest+24], []byte{0x49, 0x39, 0xd8, 0x75, 0x03, 0x31, 0xc0, 0xc3, 0xe9}) {
				return false, true, sd.Start + c.pos, nil
			}
		}
	}

	return false, false, 0, nil
}
