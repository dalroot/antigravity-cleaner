package proxy

import "testing"

func TestResolveProxyEnvURLsCustom(t *testing.T) {
	httpProxy, allProxy, err := ResolveProxyEnvURLs("socks5h://127.0.0.1:10808")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if httpProxy != "socks5://127.0.0.1:10808" {
		t.Errorf("expected socks5://127.0.0.1:10808, got %s", httpProxy)
	}
	if allProxy != "socks5h://127.0.0.1:10808" {
		t.Errorf("expected socks5h://127.0.0.1:10808, got %s", allProxy)
	}

	httpProxy2, allProxy2, err2 := ResolveProxyEnvURLs("127.0.0.1:7890")
	if err2 != nil {
		t.Fatalf("unexpected error: %v", err2)
	}
	if httpProxy2 != "http://127.0.0.1:7890" || allProxy2 != "http://127.0.0.1:7890" {
		t.Errorf("expected http://127.0.0.1:7890, got %s / %s", httpProxy2, allProxy2)
	}
}
