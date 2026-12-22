package ctrl

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	. "github.com/mickael-kerjean/filestash/server/common"
)

// setConfigValue stores a value in the form tree without Set, so the test writes nothing to
// the config file on disk.
func setConfigValue(t *testing.T, key string, value interface{}) {
	t.Helper()
	_ = Config.Get(key).String() // creates the key
	path := strings.Split(key, ".")
	forms := &Config.Form
	for depth, name := range path[:len(path)-1] {
		found := false
		for i := range *forms {
			if (*forms)[i].Title != name {
				continue
			}
			if depth == len(path)-2 {
				for j := range (*forms)[i].Elmnts {
					if (*forms)[i].Elmnts[j].Name == path[len(path)-1] {
						(*forms)[i].Elmnts[j].Value = value
						return
					}
				}
			}
			forms = &(*forms)[i].Form
			found = true
			break
		}
		if !found {
			break
		}
	}
	t.Fatalf("config key %s not found", key)
}

// useAuthMiddleware configures an authentication middleware that opens the connections
// labelled in relatedBackends (comma-separated).
func useAuthMiddleware(t *testing.T, relatedBackends string) {
	t.Helper()
	setConfigValue(t, "middleware.identity_provider.type", "passthrough")
	setConfigValue(t, "middleware.attribute_mapping.related_backend", relatedBackends)
}

func postSession(t *testing.T, body map[string]interface{}) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/session", strings.NewReader(`{}`))
	SessionAuthenticate(&App{Body: body}, rec, req)
	return rec
}

func isNotAllowed(rec *httptest.ResponseRecorder) bool {
	return rec.Code == http.StatusForbidden && strings.Contains(rec.Body.String(), "Not Allowed")
}

// The fake backends stand for sftp and webdav: they open without any network access, so a
// test that passes the checks of SessionAuthenticate gets a session and one that does not
// gets 403 Not Allowed.
func registerFakeBackends() {
	InitSecretDerivate("0123456789abcdef") // sessions are encrypted with it
	Backend.Register("sftp", catBackend{})
	Backend.Register("webdav", catBackend{})
}

// Regression test for the open SSH/SFTP relay: with an authentication middleware configured,
// POST /api/session still took host and port from the body and went on to create the backend.
func TestSessionAuthenticateRefusesTypeOpenedByTheMiddleware(t *testing.T) {
	Config = NewConfiguration()
	registerFakeBackends()
	useAuthMiddleware(t, "SFTP")
	Config.Conn = []map[string]interface{}{{"label": "SFTP", "type": "sftp", "hostname": "sftp.example"}}
	rec := postSession(t, map[string]interface{}{
		"type": "sftp", "hostname": "sftp.example", "username": "u", "password": "p",
	})
	if !isNotAllowed(rec) {
		t.Fatalf("response = %d %s, want 403 Not Allowed", rec.Code, rec.Body.String())
	}
	if len(rec.Result().Cookies()) != 0 {
		t.Fatal("a session cookie was set on a refused login")
	}
}

// Connections that the middleware does not open keep the login form.
func TestSessionAuthenticateKeepsOtherConnectionsWithAMiddleware(t *testing.T) {
	Config = NewConfiguration()
	registerFakeBackends()
	useAuthMiddleware(t, "SFTP")
	Config.Conn = []map[string]interface{}{
		{"label": "SFTP", "type": "sftp"},
		{"label": "Files", "type": "webdav", "url": "https://dav.example/"},
	}
	rec := postSession(t, map[string]interface{}{
		"type": "webdav", "url": "https://dav.example/", "username": "u", "password": "p",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("response = %d %s, want a session", rec.Code, rec.Body.String())
	}
}

// Regression test: without a middleware, and with no hostname fixed by the administrator,
// the posted host was used as the SFTP destination.
func TestSessionAuthenticateRefusesClientChosenSftpHost(t *testing.T) {
	Config = NewConfiguration()
	registerFakeBackends()
	t.Setenv(sftpAllowedHostsEnv, "")
	Config.Conn = []map[string]interface{}{{"label": "SFTP", "type": "sftp"}}
	for _, body := range []map[string]interface{}{
		{"type": "sftp", "hostname": "attacker.invalid", "port": "2222", "username": "u", "password": "p"},
		{"type": "sftp", "port": "2222", "username": "u", "password": "p"},
	} {
		if rec := postSession(t, body); !isNotAllowed(rec) {
			t.Fatalf("%v: response = %d %s, want 403 Not Allowed", body, rec.Code, rec.Body.String())
		}
	}
}

func TestSessionAuthenticateAcceptsHostFixedByTheAdministrator(t *testing.T) {
	Config = NewConfiguration()
	registerFakeBackends()
	t.Setenv(sftpAllowedHostsEnv, "")
	Config.Conn = []map[string]interface{}{{"label": "SFTP", "type": "sftp", "hostname": "sftp.example"}}
	rec := postSession(t, map[string]interface{}{
		"type": "sftp", "hostname": "sftp.example", "username": "u", "password": "p",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("response = %d %s, want a session", rec.Code, rec.Body.String())
	}
}

// Regression test: one connection with a fixed hostname made any posted host acceptable, and
// a second connection without a hostname then let model.NewBackend accept it.
func TestSessionAuthenticateRefusesOtherHostNextToAFixedOne(t *testing.T) {
	Config = NewConfiguration()
	registerFakeBackends()
	t.Setenv(sftpAllowedHostsEnv, "")
	Config.Conn = []map[string]interface{}{
		{"label": "SFTP", "type": "sftp", "hostname": "sftp.example"},
		{"label": "Other", "type": "sftp"},
	}
	rec := postSession(t, map[string]interface{}{
		"type": "sftp", "hostname": "attacker.invalid", "username": "u", "password": "p",
	})
	if !isNotAllowed(rec) {
		t.Fatalf("response = %d %s, want 403 Not Allowed", rec.Code, rec.Body.String())
	}
}

func TestSessionAuthenticateChecksThePortOfAFixedHost(t *testing.T) {
	Config = NewConfiguration()
	registerFakeBackends()
	t.Setenv(sftpAllowedHostsEnv, "")
	cases := []struct {
		connPort interface{}
		posted   string
		want     bool
	}{
		{nil, "", true},
		{nil, "22", true},
		{nil, "2222", false},
		{float64(2022), "2022", true},
		{"2022", "2022", true},
		{float64(2022), "22", false},
	}
	for _, c := range cases {
		conn := map[string]interface{}{"label": "SFTP", "type": "sftp", "hostname": "SFTP.example"}
		if c.connPort != nil {
			conn["port"] = c.connPort
		}
		Config.Conn = []map[string]interface{}{conn}
		got := clientDestinationAllowed(map[string]string{"type": "sftp", "hostname": "sftp.example", "port": c.posted})
		if got != c.want {
			t.Errorf("connection port %v, posted %q: allowed = %v, want %v", c.connPort, c.posted, got, c.want)
		}
	}
}

func TestSessionAuthenticateAcceptsSftpWhenTheDestinationIsPinned(t *testing.T) {
	Config = NewConfiguration()
	registerFakeBackends()
	t.Setenv(sftpAllowedHostsEnv, "sftp.example")
	Config.Conn = []map[string]interface{}{{"label": "SFTP", "type": "sftp"}}
	rec := postSession(t, map[string]interface{}{
		"type": "sftp", "hostname": "sftp.example", "username": "u", "password": "p",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("response = %d %s, want a session (Sftp.Init checks the pin)", rec.Code, rec.Body.String())
	}
}

// Regression test: with Chromecast saved as enabled, the session endpoint handed the session
// token to page script.
func TestSessionGetDoesNotReturnTheToken(t *testing.T) {
	Config = NewConfiguration()
	setConfigValue(t, "features.protection.enable_chromecast", true)
	rec := httptest.NewRecorder()
	ctx := &App{
		Backend:       catBackend{},
		Session:       map[string]string{"path": "/home/hotel/"},
		Authorization: "secret-session-token",
	}
	SessionGet(ctx, rec, httptest.NewRequest(http.MethodGet, "/api/session", nil))
	if strings.Contains(rec.Body.String(), "secret-session-token") {
		t.Fatalf("session token in the response: %s", rec.Body.String())
	}
	var body struct {
		Result struct {
			IsAuth bool `json:"is_authenticated"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || !body.Result.IsAuth {
		t.Fatalf("response = %s, want an authenticated session", rec.Body.String())
	}
}
