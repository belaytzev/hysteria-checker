package subscription

import (
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/belaytzev/hysteria-checker/models"
	"github.com/belaytzev/hysteria-checker/parser"
)

// isDirectLink returns true if the URL is a direct Hysteria share link.
func isDirectLink(url string) bool {
	return strings.HasPrefix(url, "hysteria://") ||
		strings.HasPrefix(url, "hysteria2://") ||
		strings.HasPrefix(url, "hy2://")
}

// FetchSubscription fetches a subscription URL and returns parsed proxy configs.
// If the URL is a direct share link, it parses it directly.
// For subscription URLs, it fetches the content, tries base64 decoding, then parses each line.
func FetchSubscription(url string, timeout time.Duration) ([]models.ProxyConfig, error) {
	if isDirectLink(url) {
		cfg, err := parser.ParseLink(url)
		if err != nil {
			return nil, fmt.Errorf("parsing direct link: %w", err)
		}
		return []models.ProxyConfig{*cfg}, nil
	}

	client := &http.Client{Timeout: timeout}
	resp, err := client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("fetching subscription from %s: %w", redactURL(url), err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("subscription returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return nil, fmt.Errorf("reading subscription body: %w", err)
	}

	content := decodeContent(string(body))

	configs, err := parser.ParseLinks(content)
	if err != nil {
		return configs, fmt.Errorf("parsing subscription content: %w", err)
	}

	return configs, nil
}

// decodeContent tries to base64-decode the input. If decoding fails or the decoded
// content doesn't look like hysteria links, returns the original string.
// It strips internal whitespace before decoding, since base64 subscriptions commonly
// include line breaks every 76 characters per RFC 2045.
func decodeContent(s string) string {
	s = strings.TrimSpace(s)
	// Strip internal whitespace/newlines that are common in MIME-style base64.
	cleaned := strings.NewReplacer("\r", "", "\n", "", " ", "", "\t", "").Replace(s)
	encodings := []*base64.Encoding{
		base64.StdEncoding,
		base64.URLEncoding,
		base64.RawStdEncoding,
		base64.RawURLEncoding,
	}
	for _, enc := range encodings {
		decoded, err := enc.DecodeString(cleaned)
		if err == nil && looksLikeLinks(string(decoded)) {
			return string(decoded)
		}
	}
	return s
}

// looksLikeLinks checks if the content contains hysteria share link prefixes.
func looksLikeLinks(s string) bool {
	return strings.Contains(s, "hysteria://") ||
		strings.Contains(s, "hysteria2://") ||
		strings.Contains(s, "hy2://")
}

// FetchAll fetches multiple subscription URLs, aggregates results, and deduplicates by StableID.
// StableID is keyed with idSecret; an empty idSecret keeps the ID set by the parser.
func FetchAll(urls []string, timeout time.Duration, idSecret string) ([]models.ProxyConfig, error) {
	seen := make(map[string]struct{})
	var result []models.ProxyConfig
	var errs []string

	for _, url := range urls {
		url = strings.TrimSpace(url)
		if url == "" {
			continue
		}

		configs, err := FetchSubscription(url, timeout)
		if err != nil {
			errs = append(errs, err.Error())
		}

		for _, cfg := range configs {
			cfg.GenerateStableID(idSecret)
			if _, exists := seen[cfg.StableID]; !exists {
				seen[cfg.StableID] = struct{}{}
				result = append(result, cfg)
			}
		}
	}

	if len(errs) > 0 {
		return result, fmt.Errorf("subscription errors: %s", strings.Join(errs, "; "))
	}

	return result, nil
}

// redactURL returns the URL with query parameters replaced by "REDACTED".
func redactURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "<invalid-url>"
	}
	u.User = nil
	if u.RawQuery != "" {
		u.RawQuery = "REDACTED"
	}
	return u.String()
}
