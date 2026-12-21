package ctrl

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	. "github.com/mickael-kerjean/filestash/server/common"
)

// useAuthMiddleware stores middleware.identity_provider.type in the form tree without Set, so
// the test writes nothing to the config file on disk.
func useAuthMiddleware(t *testing.T, kind string) {
	t.Helper()
	_ = Config.Get("middleware.identity_provider.type").String() // creates the key
	for i := range Config.Form {
		if Config.Form[i].Title != "middleware" {
			continue
		}
		for j := range Config.Form[i].Form {
			if Config.Form[i].Form[j].Title != "identity_provider" {
				continue
			}
			for k := range Config.Form[i].Form[j].Elmnts {
				if Config.Form[i].Form[j].Elmnts[k].Name == "type" {
					Config.Form[i].Form[j].Elmnts[k].Value = kind
					return
				}
			}
		}
	}
	t.Fatal("config key middleware.identity_provider.type not found")
}

// Regression test for the open SSH/SFTP relay: with an authentication middleware configured,
// POST /api/session still took host and port from the body and connected there.
func TestSessionAuthenticateIsRefusedWhenAnAuthMiddlewareIsConfigured(t *testing.T) {
	Config = NewConfiguration()
	useAuthMiddleware(t, "passthrough")
	// the connection list of the portal: one SFTP entry with no fixed host
	Config.Conn = []map[string]interface{}{{"label": "SFTP", "type": "sftp"}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/session", strings.NewReader(`{}`))
	ctx := &App{Body: map[string]interface{}{
		"type":     "sftp",
		"hostname": "attacker.invalid",
		"port":     "2222",
		"username": "u",
		"password": "p",
	}}
	SessionAuthenticate(ctx, rec, req)

	if rec.Code == http.StatusOK {
		t.Fatalf("direct session accepted with an auth middleware configured: %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "Not Allowed") {
		t.Fatalf("response = %d %s, want Not Allowed", rec.Code, rec.Body.String())
	}
	if len(rec.Result().Cookies()) != 0 {
		t.Fatal("a session cookie was set on a refused login")
	}
}
