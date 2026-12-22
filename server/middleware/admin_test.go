package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	. "github.com/mickael-kerjean/filestash/server/common"
)

// setAdminPassword stores the admin password hash in the form tree without Set, so the test
// writes nothing to the config file on disk.
func setAdminPassword(t *testing.T, hash string) {
	t.Helper()
	for i := range Config.Form {
		if Config.Form[i].Title != "auth" {
			continue
		}
		for j := range Config.Form[i].Elmnts {
			if Config.Form[i].Elmnts[j].Name == "admin" {
				Config.Form[i].Elmnts[j].Value = hash
				return
			}
		}
	}
	t.Fatal("config key auth.admin not found")
}
func TestMissingAdminPasswordWarningIsRateLimited(t *testing.T) {
	missingAdminPasswordWarnedAt.Store(0)
	t0 := time.Unix(1700000000, 0)
	if !shouldWarnMissingAdminPassword(t0) {
		t.Fatal("first warning not written")
	}
	if shouldWarnMissingAdminPassword(t0.Add(59 * time.Second)) {
		t.Fatal("second warning written within the interval")
	}
	if !shouldWarnMissingAdminPassword(t0.Add(61 * time.Second)) {
		t.Fatal("warning not written again after the interval")
	}
}

func callAdminOnly(t *testing.T, req *http.Request) (called bool, status int) {
	t.Helper()
	rec := httptest.NewRecorder()
	handler := AdminOnly(func(ctx *App, res http.ResponseWriter, req *http.Request) {
		called = true
		res.WriteHeader(http.StatusOK)
	})
	handler(&App{}, rec, req)
	return called, rec.Code
}

// Regression test: when auth.admin read as empty, AdminOnly skipped every check and let an
// anonymous request reach the admin handlers (the private configuration, its update, logs).
func TestAdminOnlyRefusesAnonymousRequestWhenAdminPasswordIsEmpty(t *testing.T) {
	Config = NewConfiguration()
	called, status := callAdminOnly(t, httptest.NewRequest(http.MethodGet, "/admin/api/config", nil))
	if called {
		t.Fatal("admin handler reached without authentication while auth.admin is empty")
	}
	if status != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", status, http.StatusForbidden)
	}
}

func TestAdminOnlyRefusesRequestWithoutAdminCookie(t *testing.T) {
	Config = NewConfiguration()
	setAdminPassword(t, "$2a$10$adminhash")
	called, status := callAdminOnly(t, httptest.NewRequest(http.MethodGet, "/admin/api/config", nil))
	if called || status != http.StatusForbidden {
		t.Fatalf("called=%v status=%d, want refused with %d", called, status, http.StatusForbidden)
	}
}

func TestAdminOnlyAcceptsValidAdminCookie(t *testing.T) {
	Config = NewConfiguration()
	setAdminPassword(t, "$2a$10$adminhash")
	InitSecretDerivate("0123456789abcdef")
	body, err := json.Marshal(NewAdminToken())
	if err != nil {
		t.Fatal(err)
	}
	token, err := EncryptString(SECRET_KEY_DERIVATE_FOR_ADMIN, string(body))
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/admin/api/config", nil)
	req.AddCookie(&http.Cookie{Name: COOKIE_NAME_ADMIN, Value: token})
	called, status := callAdminOnly(t, req)
	if !called || status != http.StatusOK {
		t.Fatalf("called=%v status=%d, want the admin handler to run", called, status)
	}
}
