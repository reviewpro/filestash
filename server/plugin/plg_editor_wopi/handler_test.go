package plg_editor_wopi

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gorilla/mux"
	. "github.com/mickael-kerjean/filestash/server/common"
)

// The office server passes the session token as ?access_token=. Session tokens are no longer
// read from the URL, so the adapter hands it over as a bearer header and removes it from the
// query.
func TestWopiAdapterMovesAccessTokenToBearerHeader(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/wopi/files/x?access_token=tok&access_key=k", nil)
	req = mux.SetURLVars(req, map[string]string{
		"path64": "backend::" + base64.StdEncoding.EncodeToString([]byte("/home/doc.docx")),
	})
	var seen *http.Request
	wopiToCommonAPI(func(ctx *App, res http.ResponseWriter, req *http.Request) {
		seen = req
	})(&App{}, httptest.NewRecorder(), req)

	if seen == nil {
		t.Fatal("handler not called")
	}
	if got := seen.Header.Get("Authorization"); got != "Bearer tok" {
		t.Fatalf("Authorization = %q, want Bearer tok", got)
	}
	q := seen.URL.Query()
	if q.Get("access_token") != "" || q.Get("authorization") != "" || q.Get("access_key") != "" {
		t.Fatalf("token left in the query: %s", seen.URL.RawQuery)
	}
	if q.Get("path") != "/home/doc.docx" {
		t.Fatalf("path = %q", q.Get("path"))
	}
}
