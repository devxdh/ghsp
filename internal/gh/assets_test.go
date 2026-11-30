package gh

import (
	"net"
	"testing"
)

func TestExtractMediaURLsHTTPSOnly(t *testing.T) {
	html := `<img src="https://github.com/user-attachments/assets/abc"><img src="http://127.0.0.1:8080/evil.png">`
	urls := ExtractMediaURLs(html, "![alt](http://169.254.169.254/meta)")
	if len(urls) != 1 || urls[0] != "https://github.com/user-attachments/assets/abc" {
		t.Fatalf("expected only HTTPS URL, got %+v", urls)
	}
}

func TestIsBlockedIP(t *testing.T) {
	blocked := []string{"127.0.0.1", "10.0.0.5", "192.168.1.1", "169.254.169.254", "::1", "0.0.0.0"}
	for _, s := range blocked {
		ip := net.ParseIP(s)
		if ip == nil || !isBlockedIP(ip) {
			t.Fatalf("expected %s to be blocked", s)
		}
	}
	if ip := net.ParseIP("140.82.121.4"); isBlockedIP(ip) {
		t.Fatalf("expected public IP 140.82.121.4 to be allowed")
	}
}
