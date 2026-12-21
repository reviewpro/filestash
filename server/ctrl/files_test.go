package ctrl

import (
	"net/http"
	"strings"
	"testing"
)

func catHeaders(contentType string, disableCSP bool, name string) http.Header {
	h := http.Header{}
	h.Set("Content-Type", contentType)
	setCatSecurityHeaders(h, disableCSP, name)
	return h
}

// Regression test: an HTML file was served inline on the portal's origin, so a link to it
// showed an attacker's sign-in form under the portal's domain.
func TestCatServesActiveContentAsAttachment(t *testing.T) {
	for _, ct := range []string{"text/html", "text/html; charset=utf-8", "TEXT/HTML", "application/xhtml+xml", "image/svg+xml", "text/xml", "application/xml"} {
		if got := catHeaders(ct, false, "").Get("Content-Disposition"); got != "attachment" {
			t.Errorf("%s: Content-Disposition = %q, want attachment", ct, got)
		}
	}
}

func TestCatServesPassiveContentInline(t *testing.T) {
	for _, ct := range []string{"text/plain", "image/png", "application/pdf", "video/mp4", ""} {
		if got := catHeaders(ct, false, "").Get("Content-Disposition"); got != "" {
			t.Errorf("%q: Content-Disposition = %q, want none", ct, got)
		}
	}
}

func TestCatNamedDownloadKeepsItsName(t *testing.T) {
	if got := catHeaders("text/html", false, "report.html").Get("Content-Disposition"); got != `attachment; filename="report.html"` {
		t.Fatalf("Content-Disposition = %q", got)
	}
}

// Regression test: the policy did not set form-action, so a served page could post what a
// visitor typed to any server.
func TestCatPolicyBlocksFormSubmission(t *testing.T) {
	csp := catHeaders("text/html", false, "").Get("Content-Security-Policy")
	if !strings.Contains(csp, "form-action 'none'") {
		t.Fatalf("Content-Security-Policy = %q, want form-action 'none'", csp)
	}
	if !strings.Contains(csp, "default-src 'none'") {
		t.Fatalf("Content-Security-Policy = %q, want default-src 'none'", csp)
	}
}

func TestCatActiveContentStaysAttachmentWhenCSPIsDisabled(t *testing.T) {
	h := catHeaders("text/html", true, "")
	if h.Get("Content-Security-Policy") != "" {
		t.Fatal("policy set while disable_csp is on")
	}
	if h.Get("Content-Disposition") != "attachment" {
		t.Fatal("HTML served inline while disable_csp is on")
	}
}
