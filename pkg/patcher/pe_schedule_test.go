package patcher

import (
	"encoding/binary"
	"strings"
	"testing"
)

func TestFixupPEChecksumAndStripAuthenticode(t *testing.T) {
	buf := make([]byte, 512)
	buf[0], buf[1] = 'M', 'Z'
	binary.LittleEndian.PutUint32(buf[0x3c:0x40], 0x80) // PE header at 0x80
	peOff := 0x80
	copy(buf[peOff:peOff+4], []byte{'P', 'E', 0, 0})
	optOff := peOff + 24
	binary.LittleEndian.PutUint16(buf[optOff:optOff+2], 0x20b) // PE32+

	// Set stale CheckSum and Authenticode DataDirectory[4]
	binary.LittleEndian.PutUint32(buf[optOff+64:optOff+68], 0xdeadbeef)
	binary.LittleEndian.PutUint32(buf[optOff+144:optOff+148], 0x1000)
	binary.LittleEndian.PutUint32(buf[optOff+148:optOff+152], 0x200)

	out := fixupPEChecksum(buf)
	if got := binary.LittleEndian.Uint32(out[optOff+144 : optOff+148]); got != 0 {
		t.Fatalf("expected Authenticode RVA zeroed, got 0x%x", got)
	}
	if got := binary.LittleEndian.Uint32(out[optOff+148 : optOff+152]); got != 0 {
		t.Fatalf("expected Authenticode size zeroed, got 0x%x", got)
	}
	csum := binary.LittleEndian.Uint32(out[optOff+64 : optOff+68])
	if csum == 0 || csum == 0xdeadbeef {
		t.Fatalf("expected recalculated PE checksum, got 0x%x", csum)
	}
}

func TestRenderSystemdUnits(t *testing.T) {
	svc, pth := renderSystemdUnits("/usr/local/bin/antigravity-cleaner", []string{"/opt/agy/language_server"})
	if !strings.Contains(svc, "ExecStart=/usr/local/bin/antigravity-cleaner patch manager") {
		t.Fatalf("unexpected service unit:\n%s", svc)
	}
	if !strings.Contains(pth, "PathChanged=/opt/agy/language_server") {
		t.Fatalf("unexpected path unit:\n%s", pth)
	}
}
