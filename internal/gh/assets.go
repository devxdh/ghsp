package gh

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/devxdh/ghsp/internal/store"
)

var (
	imgSrcRe      = regexp.MustCompile(`(?i)<img[^>]+src=["']([^"']+)["']`)
	assetHrefRe   = regexp.MustCompile(`(?i)<a[^>]+href=["'](https://github\.com/user-attachments/[^"']+)["']`)
	mdImageURLRe  = regexp.MustCompile(`!\[[^\]]*\]\((https?://[^)\s]+)\)`)
	safeExtRe     = regexp.MustCompile(`^\.[a-zA-Z0-9]{1,8}$`)
	maxAssetBytes = int64(25 << 20) // 25 MiB safety cap per asset
)

// ExtractMediaURLs finds HTTPS image/attachment URLs from rendered bodyHTML (preferred)
// and raw markdown body as a fallback. Non-HTTPS URLs are ignored.
func ExtractMediaURLs(bodyHTML, bodyMarkdown string) []string {
	seen := make(map[string]struct{})
	var urls []string
	add := func(u string) {
		u = strings.TrimSpace(u)
		if u == "" || !strings.HasPrefix(strings.ToLower(u), "https://") {
			return
		}
		if _, ok := seen[u]; ok {
			return
		}
		seen[u] = struct{}{}
		urls = append(urls, u)
	}

	for _, m := range imgSrcRe.FindAllStringSubmatch(bodyHTML, -1) {
		add(m[1])
	}
	for _, m := range assetHrefRe.FindAllStringSubmatch(bodyHTML, -1) {
		add(m[1])
	}
	for _, m := range mdImageURLRe.FindAllStringSubmatch(bodyMarkdown, -1) {
		add(m[1])
	}
	return urls
}

// DownloadAssets fetches unique HTTPS media URLs into itemDir/assets/ with SSRF protection.
// It attaches the GitHub token only for github.com hosts and strips Authorization on redirects.
func DownloadAssets(itemDir, token string, urls []string) []store.Asset {
	if len(urls) == 0 {
		return nil
	}

	client := newSafeHTTPClient(20 * time.Second)
	seen := make(map[string]struct{})
	var assets []store.Asset
	for _, rawURL := range urls {
		if _, ok := seen[rawURL]; ok {
			continue
		}
		seen[rawURL] = struct{}{}
		assets = append(assets, downloadOne(client, itemDir, token, rawURL))
	}
	return assets
}

// newSafeHTTPClient creates an HTTP client that blocks private/loopback/link-local IPs
// and enforces HTTPS-only redirects without leaking Authorization headers cross-origin.
func newSafeHTTPClient(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, err
			}
			for _, ip := range ips {
				if isBlockedIP(ip.IP) {
					return nil, fmt.Errorf("blocked connection to private/loopback IP %s", ip.IP.String())
				}
			}
			// Connect to the first validated IP directly to prevent DNS rebinding.
			return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
		},
	}

	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("too many redirects")
			}
			if !strings.EqualFold(req.URL.Scheme, "https") {
				return fmt.Errorf("refusing non-HTTPS redirect to %s", req.URL.Scheme)
			}
			if !strings.EqualFold(req.URL.Hostname(), "github.com") {
				req.Header.Del("Authorization")
			}
			return nil
		},
	}
}

func isBlockedIP(ip net.IP) bool {
	return ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsUnspecified()
}

func downloadOne(client *http.Client, itemDir, token, rawURL string) store.Asset {
	asset := store.Asset{OriginalURL: rawURL}
	u, err := url.Parse(rawURL)
	if err != nil || !strings.EqualFold(u.Scheme, "https") {
		asset.Error = "only HTTPS URLs are allowed"
		return asset
	}

	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		asset.Error = err.Error()
		return asset
	}
	if strings.EqualFold(u.Hostname(), "github.com") && token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("User-Agent", "ghsp/1.0")

	resp, err := client.Do(req)
	if err != nil {
		asset.Error = err.Error()
		return asset
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		asset.Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
		return asset
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAssetBytes))
	if err != nil {
		asset.Error = err.Error()
		return asset
	}

	ct := resp.Header.Get("Content-Type")
	ext := guessExt(rawURL, ct)
	sum := sha256.Sum256([]byte(rawURL))
	relPath := path.Join("assets", hex.EncodeToString(sum[:8])+ext)

	if err := store.SaveFile(itemDir, relPath, data); err != nil {
		asset.Error = err.Error()
		return asset
	}

	asset.LocalPath = relPath
	asset.ContentType = ct
	asset.SizeBytes = int64(len(data))
	return asset
}

func guessExt(rawURL, contentType string) string {
	if contentType != "" {
		if exts, err := mime.ExtensionsByType(strings.Split(contentType, ";")[0]); err == nil && len(exts) > 0 {
			for _, e := range exts {
				if e == ".png" || e == ".jpg" || e == ".jpeg" || e == ".gif" || e == ".webp" || e == ".svg" || e == ".pdf" {
					return e
				}
			}
			if safeExtRe.MatchString(exts[0]) {
				return exts[0]
			}
		}
	}
	if u, err := url.Parse(rawURL); err == nil {
		if ext := path.Ext(u.Path); safeExtRe.MatchString(ext) {
			return strings.ToLower(ext)
		}
	}
	return ".bin"
}
