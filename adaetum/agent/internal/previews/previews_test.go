package previews

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func good() Request {
	return Request{App: "plex", Dir: "media", Reason: "Try the new image.", Update: map[string]string{"pods/media/plex/deployment.yaml": "kind: Deployment\n"}}
}

func TestValidateAcceptsAGoodRequest(t *testing.T) {
	changes, err := good().Validate()
	if err != nil {
		t.Fatal(err)
	}
	if changes.Prefix != "adaetum/preview-plex" {
		t.Errorf("prefix %q", changes.Prefix)
	}
	// The cluster's branch filter and the app-name extraction must accept what the agent builds
	// (the other half of this contract is checked by .validator/validate-previews.py).
	branch := changes.Prefix + "-0123456789ab"
	if !regexp.MustCompile(`^adaetum/preview-.+$`).MatchString(branch) {
		t.Errorf("branch %q is not accepted by the cluster filter", branch)
	}
	if got := regexp.MustCompile(`^adaetum/preview-(.+)-[0-9a-f]{12}$`).ReplaceAllString(branch, "${1}"); got != "plex" {
		t.Errorf("app name recovered as %q", got)
	}
}

func TestValidateRejectsUnsafeRequests(t *testing.T) {
	for name, change := range map[string]func(*Request){
		"upper-case app":    func(r *Request) { r.App = "Plex" },
		"app with a slash":  func(r *Request) { r.App = "a/b" },
		"bad folder":        func(r *Request) { r.Dir = "../x" },
		"no reason":         func(r *Request) { r.Reason = "  " },
		"no files":          func(r *Request) { r.Update = nil },
		"path in other app": func(r *Request) { r.Update = map[string]string{"pods/other/x.yaml": "x"} },
		"path escapes":      func(r *Request) { r.Update = map[string]string{"pods/media/../argocd/x.yaml": "x"} },
		"outside pods":      func(r *Request) { r.Update = map[string]string{"platform.yaml": "x"} },
		"same path twice":   func(r *Request) { r.Remove = []string{"pods/media/plex/deployment.yaml"} },
		"too large": func(r *Request) {
			r.Update = map[string]string{"pods/media/x.yaml": strings.Repeat("x", maxFileBytes+1)}
		},
	} {
		request := good()
		change(&request)
		if _, err := request.Validate(); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func post(api *API, body string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	api.Register(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/previews", strings.NewReader(body)))
	return rec
}

const goodBody = `{"app":"plex","dir":"media","reason":"Try it.","update":{"pods/media/plex/deployment.yaml":"x"}}`

func TestTheChangeIsRecordedBeforeThePullRequestIsOpened(t *testing.T) {
	var order []string
	api := &API{
		Open: func(context.Context) (int, error) { return 0, nil }, Max: 2,
		Audit: func(any) error { order = append(order, "audit"); return nil },
		Propose: func(context.Context, Changes) (string, string, int, error) {
			order = append(order, "propose")
			return "https://x/pulls/1", "adaetum/preview-plex-0123456789ab", 7, nil
		},
	}
	rec := post(api, goodBody)
	if rec.Code != http.StatusOK || len(order) != 2 || order[0] != "audit" {
		t.Fatalf("code %d order %v body %s", rec.Code, order, rec.Body)
	}
}

func TestNothingIsOpenedWithoutARecord(t *testing.T) {
	opened := false
	api := &API{
		Open: func(context.Context) (int, error) { return 0, nil }, Max: 2,
		Audit:   func(any) error { return http.ErrAbortHandler },
		Propose: func(context.Context, Changes) (string, string, int, error) { opened = true; return "", "", 0, nil },
	}
	if rec := post(api, goodBody); rec.Code != http.StatusServiceUnavailable || opened {
		t.Fatalf("code %d opened %v", rec.Code, opened)
	}
}

func TestABadRequestOpensNothing(t *testing.T) {
	api := &API{Open: func(context.Context) (int, error) { return 0, nil }, Max: 2, Audit: func(any) error { return nil }, Propose: func(context.Context, Changes) (string, string, int, error) { t.Fatal("opened"); return "", "", 0, nil }}
	if rec := post(api, `{"app":"Plex"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("code %d", rec.Code)
	}
}

func TestThePreviewCapIsEnforcedAndFailsClosed(t *testing.T) {
	opened := false
	propose := func(context.Context, Changes) (string, string, int, error) { opened = true; return "u", "b", 1, nil }
	audit := func(any) error { return nil }
	for name, test := range map[string]struct {
		open func(context.Context) (int, error)
		code int
	}{
		"below the cap": {func(context.Context) (int, error) { return 1, nil }, http.StatusOK},
		"at the cap":    {func(context.Context) (int, error) { return 2, nil }, http.StatusConflict},
		"cannot count":  {func(context.Context) (int, error) { return 0, errors.New("down") }, http.StatusBadGateway},
	} {
		opened = false
		rec := post(&API{Open: test.open, Max: 2, Audit: audit, Propose: propose}, goodBody)
		if rec.Code != test.code || opened != (test.code == http.StatusOK) {
			t.Errorf("%s: code %d opened %v", name, rec.Code, opened)
		}
	}
	if rec := post(&API{Max: 2, Audit: audit, Propose: propose}, goodBody); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("no counter: code %d", rec.Code)
	}
}

func TestTheAddressIsGivenOnlyForAnAppWithAFrontDoor(t *testing.T) {
	if !HasFrontDoor([]byte("name: plex\npreview_service: plex\npreview_port: 32400\n")) {
		t.Error("a declared front door was not seen")
	}
	for name, file := range map[string]string{"none": "name: plex\n", "no port": "preview_service: plex\n", "not yaml": ":\n- ["} {
		if HasFrontDoor([]byte(file)) {
			t.Errorf("%s: want no front door", name)
		}
	}
	// Must match the host the route chart is given (preview-<number>-<app>).
	if got := Address(7, "plex", "example.ts.net", false); got != "https://preview-7-plex.example.ts.net" {
		t.Errorf("address %q", got)
	}
	if got := Address(7, "plex", "example.ts.net", true); got != "http://preview-7-plex.example.ts.net" {
		t.Errorf("without HTTPS certificates: %s", got)
	}
	if Address(0, "plex", "example.ts.net", false) != "" || Address(7, "plex", "", false) != "" {
		t.Error("an address was made without a number or a tailnet")
	}
	propose := func(context.Context, Changes) (string, string, int, error) { return "https://x/pulls/7", "b", 7, nil }
	reply := func(file string) string {
		api := &API{Open: func(context.Context) (int, error) { return 0, nil }, Max: 2, Audit: func(any) error { return nil }, Propose: propose, TailnetDomain: "example.ts.net",
			AppFile: func(context.Context, Request) ([]byte, error) { return []byte(file), nil }}
		return post(api, goodBody).Body.String()
	}
	if body := reply("preview_service: plex\npreview_port: 80\n"); !strings.Contains(body, "https://preview-7-plex.example.ts.net") {
		t.Errorf("no address: %s", body)
	}
	if body := reply("name: plex\n"); strings.Contains(body, "preview_address") || !strings.Contains(body, "no preview address") {
		t.Errorf("address for an app with no front door: %s", body)
	}
}
