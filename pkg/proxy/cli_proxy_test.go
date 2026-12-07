package proxy

import (
	"strings"
	"testing"
)

func TestUpsertAndRemoveMarkedBlock(t *testing.T) {
	initial := "export PATH=\"$HOME/.local/bin:$PATH\"\n"

	updated, changed := upsertMarkedBlock(initial, agyShellBlockStart, agyShellBlockEnd, unixAgyShellBlock)
	if !changed {
		t.Fatal("expected initial upsert to report changed=true")
	}
	if !strings.Contains(updated, "AGC_AUTO_FALLBACK=1 agc cli") {
		t.Fatalf("expected agy wrapper in updated content, got:\n%s", updated)
	}

	// Idempotent second call
	updated2, changed2 := upsertMarkedBlock(updated, agyShellBlockStart, agyShellBlockEnd, unixAgyShellBlock)
	if changed2 || updated2 != updated {
		t.Fatalf("expected idempotent second upsert, changed=%v", changed2)
	}

	// Clean removal restores original content
	restored, removed := removeMarkedBlock(updated, agyShellBlockStart, agyShellBlockEnd)
	if !removed {
		t.Fatal("expected removeMarkedBlock to report removed=true")
	}
	if restored != initial {
		t.Fatalf("expected restored content %q, got %q", initial, restored)
	}
}
