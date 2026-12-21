package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Adaetum/Adaetum/agent/internal/accounts"
)

func TestChangesEndpointRolesAuditAndCSV(t *testing.T) {
	p := filepath.Join(t.TempDir(), "security")
	_ = os.WriteFile(p, []byte(`{"time":"2026-02-02T00:00:00Z","lever":"ssh","enabled":true,"by":"=bad","via":"web"}`+"\n"), 0600)
	for _, tc := range []struct {
		role  string
		token bool
		want  int
	}{{"member", false, 403}, {"admin", false, 200}, {"", true, 200}} {
		mux := http.NewServeMux()
		audits := 0
		registerChanges(mux, nil, changesDeps{SecurityPath: p, Now: func() time.Time { return time.Date(2026, 2, 2, 1, 0, 0, 0, time.UTC) }, Identity: func(*http.Request) (accounts.Identity, bool) {
			return accounts.Identity{Role: tc.role, Token: tc.token, Email: "admin@example.com"}, true
		}, Audit: func(v any) error { audits++; return nil }})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/changes?format=csv", nil))
		if rec.Code != tc.want {
			t.Fatalf("%s: %d", tc.role, rec.Code)
		}
		if tc.want == 200 && (!strings.Contains(rec.Body.String(), "'=bad") || audits != 1 || rec.Header().Get("Content-Disposition") == "") {
			t.Fatal(rec.Body.String())
		}
	}
}
func TestChangesAuditFailureIs503WithoutData(t *testing.T) {
	p := filepath.Join(t.TempDir(), "security")
	_ = os.WriteFile(p, []byte(`{"time":"2026-02-02T00:00:00Z","lever":"ssh","enabled":true}`+"\n"), 0600)
	mux := http.NewServeMux()
	registerChanges(mux, nil, changesDeps{SecurityPath: p, Identity: func(*http.Request) (accounts.Identity, bool) { return accounts.Identity{Role: "admin"}, true }, Audit: func(any) error { return errors.New("disk") }})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/changes", nil))
	if rec.Code != 503 || strings.Contains(rec.Body.String(), `"items"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}
func TestChangesJSONShapeAndFilters(t *testing.T) {
	p := filepath.Join(t.TempDir(), "ansible")
	_ = os.WriteFile(p, []byte(`{"time":"2026-02-02T00:00:00Z","event":"finish","playbook":"x","by":"operator","vars":{"token":"dont-show"}}`+"\n"), 0600)
	mux := http.NewServeMux()
	registerChanges(mux, nil, changesDeps{AnsiblePath: p, Now: func() time.Time { return time.Date(2026, 2, 2, 1, 0, 0, 0, time.UTC) }, Identity: func(*http.Request) (accounts.Identity, bool) { return accounts.Identity{Role: "owner"}, true }, Audit: func(any) error { return nil }})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/changes?target=x&who=OPERATOR", nil))
	var body struct {
		Items []struct {
			Detail map[string]any `json:"detail"`
		} `json:"items"`
	}
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &body) != nil || len(body.Items) != 1 || strings.Contains(rec.Body.String(), "dont-show") {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}

func TestChangesAcceptsEverySupportedSourceFilter(t *testing.T) {
	mux := http.NewServeMux()
	registerChanges(mux, nil, changesDeps{
		Identity: func(*http.Request) (accounts.Identity, bool) { return accounts.Identity{Role: "admin"}, true },
		Audit:    func(any) error { return nil },
	})
	for _, source := range []string{"security", "ansible", "runs", "releases", "backup-volumes", "notifications", "backups", "previews"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/changes?source="+source, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status %d, body %s", source, rec.Code, rec.Body.String())
		}
	}
}
