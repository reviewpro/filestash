package ctrl

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	. "github.com/mickael-kerjean/filestash/server/common"
)

// With no admin password configured, AdminOnly refuses every admin request, so the session
// endpoint must not tell the admin console that the visitor is already an admin: it would
// open a console whose every call then fails with 403.
func TestAdminSessionGetIsNotAdminWhenPasswordIsEmpty(t *testing.T) {
	Config = NewConfiguration()
	rec := httptest.NewRecorder()
	AdminSessionGet(&App{}, rec, httptest.NewRequest(http.MethodGet, "/admin/api/session", nil))

	var body struct {
		Status string `json:"status"`
		Result bool   `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid response %q: %s", rec.Body.String(), err)
	}
	if body.Result {
		t.Fatalf("AdminSessionGet reported an admin session while auth.admin is empty: %s", rec.Body.String())
	}
}
