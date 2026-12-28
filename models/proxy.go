package models

import (
	"crypto/hmac"
	"crypto/sha256"
	"fmt"
)

// ProxyConfig holds the parsed configuration for a single Hysteria proxy server.
type ProxyConfig struct {
	Version   int    // 1 or 2
	Name      string // from URI fragment (#remarks)
	Server    string // host:port
	Auth      string
	SNI       string
	Insecure  bool
	Obfs      string // obfuscation type (xplus for v1, salamander for v2)
	ObfsParam string // obfuscation password
	UpMbps    int    // v1 required, v2 optional
	DownMbps  int    // v1 required, v2 optional
	ALPN      string // v1 only
	Protocol  string // v1 only (udp, wechat-video, faketcp)
	PinSHA256 string // v2 only
	StableID  string // deterministic hash for metrics labels
}

// GenerateStableID computes a deterministic hash from key proxy fields
// (Server, Auth, Version, SNI, Obfs, ObfsParam, Protocol)
// for use as a stable metric label and deduplication key.
// Two configs that differ in any of these fields are considered distinct proxies.
// The hash is HMAC-SHA256 keyed with secret, or plain SHA256 if secret is empty.
// Without a secret, a brute force over addresses can find Server from the ID
// when the other fields are empty or known.
func (p *ProxyConfig) GenerateStableID(secret string) {
	// Use length-prefixed fields to avoid delimiter collisions when field values
	// contain the separator character.
	fields := []string{p.Server, p.Auth, fmt.Sprintf("%d", p.Version), p.SNI, p.Obfs, p.ObfsParam, p.Protocol}
	var data string
	for _, f := range fields {
		data += fmt.Sprintf("%d:%s,", len(f), f)
	}
	h := sha256.New()
	if secret != "" {
		h = hmac.New(sha256.New, []byte(secret))
	}
	h.Write([]byte(data))
	p.StableID = fmt.Sprintf("%x", h.Sum(nil)[:8])
}
