package proxy

import (
	"errors"
	"strings"
	"testing"
)

func TestResolveProxyEnvURLs_CustomAndDisabled(t *testing.T) {
	t.Setenv("AGC_PROXY", "")
	t.Setenv("AGC_NO_PROXY", "")

	httpProxy, allProxy, err := ResolveProxyEnvURLs("socks5://127.0.0.1:59997")
	if err != nil {
		t.Fatalf("unexpected error for custom socks5 proxy: %v", err)
	}
	if httpProxy != "socks5://127.0.0.1:59997" || allProxy != "socks5h://127.0.0.1:59997" {
		t.Errorf("got httpProxy=%q allProxy=%q", httpProxy, allProxy)
	}

	if _, _, err := ResolveProxyEnvURLs("none"); !errors.Is(err, ErrProxyDisabled) {
		t.Fatalf("expected ErrProxyDisabled for 'none', got %v", err)
	}

	SetProxyDisabled(true)
	if _, _, err := ResolveProxyEnvURLs(""); !errors.Is(err, ErrProxyDisabled) {
		t.Fatalf("expected ErrProxyDisabled when AGC_NO_PROXY=1, got %v", err)
	}
}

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
