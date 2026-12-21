package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	. "github.com/mickael-kerjean/filestash/server/common"
)

// Regression test: a session token in the URL (?authorization=) opened the token owner's
// files, and any page among them, for whoever followed the link.
func TestExtractAuthorizationIgnoresTheURL(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/files/cat?path=%2Fx.html&authorization=token-in-url", nil)
	if got := _extractAuthorization(req); got != "" {
		t.Fatalf("token read from the URL: %q", got)
	}
}

func TestExtractAuthorizationReadsTheBearerHeader(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/files/ls?path=%2F", nil)
	req.Header.Set("Authorization", "Bearer token-in-header")
	if got := _extractAuthorization(req); got != "token-in-header" {
		t.Fatalf("token = %q, want token-in-header", got)
	}
}

func TestExtractAuthorizationJoinsSplitCookies(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/files/ls?path=%2F", nil)
	req.AddCookie(&http.Cookie{Name: CookieName(0), Value: "part1"})
	req.AddCookie(&http.Cookie{Name: CookieName(1), Value: "part2"})
	req.Header.Set("Authorization", "Bearer ignored")
	if got := _extractAuthorization(req); got != "part1part2" {
		t.Fatalf("token = %q, want part1part2", got)
	}
}
