package models

import (
	"testing"
)

func TestGenerateStableID(t *testing.T) {
	p := ProxyConfig{
		Server:  "example.com:443",
		Auth:    "password",
		Version: 2,
	}
	p.GenerateStableID("")

	if p.StableID == "" {
		t.Fatal("expected non-empty StableID")
	}
	if len(p.StableID) != 16 { // 8 bytes hex = 16 chars
		t.Errorf("expected StableID length 16, got %d", len(p.StableID))
	}

	// Same inputs should produce same ID
	p2 := ProxyConfig{
		Server:  "example.com:443",
		Auth:    "password",
		Version: 2,
	}
	p2.GenerateStableID("")
	if p.StableID != p2.StableID {
		t.Errorf("expected same StableID for same inputs, got %q and %q", p.StableID, p2.StableID)
	}

	// Different inputs should produce different ID
	p3 := ProxyConfig{
		Server:  "other.com:443",
		Auth:    "password",
		Version: 2,
	}
	p3.GenerateStableID("")
	if p.StableID == p3.StableID {
		t.Error("expected different StableID for different server")
	}

	// Same server+auth+version but different SNI should produce different ID
	p4 := ProxyConfig{
		Server:  "example.com:443",
		Auth:    "password",
		Version: 2,
		SNI:     "cdn.example.com",
	}
	p4.GenerateStableID("")
	if p.StableID == p4.StableID {
		t.Error("expected different StableID for different SNI")
	}

	// Same server+auth+version but different obfs should produce different ID
	p5 := ProxyConfig{
		Server:   "example.com:443",
		Auth:     "password",
		Version:  2,
		Obfs:     "salamander",
		ObfsParam: "secret",
	}
	p5.GenerateStableID("")
	if p.StableID == p5.StableID {
		t.Error("expected different StableID for different obfs")
	}
}

func TestGenerateStableID_Secret(t *testing.T) {
	// Reference values come from openssl, not from this code:
	// printf %s '15:example.com:443,8:password,1:2,0:,0:,0:,0:,' | openssl dgst -sha256 [-hmac test-secret]
	const plainID, keyedID = "093dc6bf7b3ae2e0", "4bafa0b5e656de33"

	id := func(server, secret string) string {
		p := ProxyConfig{Server: server, Auth: "password", Version: 2}
		p.GenerateStableID(secret)
		return p.StableID
	}

	if got := id("example.com:443", ""); got != plainID {
		t.Errorf("ID without a secret = %q, want %q: metric history breaks", got, plainID)
	}
	if got := id("example.com:443", "test-secret"); got != keyedID {
		t.Errorf("ID with a secret = %q, want %q", got, keyedID)
	}
	if got := id("example.com:443", "other-secret"); got == keyedID || got == plainID {
		t.Errorf("expected another ID for another secret, got %q", got)
	}
	if got := id("other.com:443", "test-secret"); got == keyedID {
		t.Error("expected different ID for different server with the same secret")
	}
}
