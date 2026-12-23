// Package previews opens the pull request that lets a change to one app be tried before
// it is merged.
//
// HOW A PREVIEW HAPPENS. Nothing here deploys anything. This package only opens an
// ordinary reviewable pull request whose branch is named adaetum/preview-<app>-<id>.
// When the cluster has previews turned on (platform.yaml spec.previews.enabled), Argo CD's
// pull request generator (pods/argocd/previews) sees that branch and deploys the app from
// it into its own namespace; closing or merging the pull request removes it. With previews
// off the pull request is simply a pull request.
//
// SOURCE OF TRUTH. The branch naming and the safety limits (no cluster-wide resources, only
// preview-* namespaces) live in pods/argocd/previews and are checked by
// .validator/validate-previews.py. The agent never merges, and the same GitOps credential
// that proposes updates is the only one it uses.
package previews

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Changes is what the pull request will contain.
type Changes struct {
	Prefix, Title, Body string
	Create, Update      map[string]string
	Remove              []string
}

// Request is what a person or the assistant sends.
type Request struct {
	// App is the app's name, as in pods/<dir>/<app>.app.yaml.
	App string `json:"app"`
	// Dir is the folder under pods/ that holds the app.
	Dir string `json:"dir"`
	// Reason says what the change is for; it becomes the pull request description.
	Reason string `json:"reason"`
	// Create adds new files, Update replaces files that exist, Remove deletes files. Paths are
	// repository paths and must lie under pods/<dir>/.
	Create map[string]string `json:"create,omitempty"`
	Update map[string]string `json:"update,omitempty"`
	Remove []string          `json:"remove,omitempty"`
}

var (
	// Lowercase, as Kubernetes names are; it becomes part of a namespace name.
	appName = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,38}[a-z0-9])?$`)
	dirName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
)

const (
	maxFiles      = 20
	maxFileBytes  = 200 << 10
	maxReasonSize = 2000
)

// Validate checks a request and returns the changes to propose.
func (r Request) Validate() (Changes, error) {
	if !appName.MatchString(r.App) {
		return Changes{}, errors.New("app must be the app's name in lowercase, such as plex")
	}
	if !dirName.MatchString(r.Dir) {
		return Changes{}, errors.New("dir must be the folder under pods/ that holds the app")
	}
	reason := strings.TrimSpace(r.Reason)
	if reason == "" || len(reason) > maxReasonSize {
		return Changes{}, errors.New("say what the change is for, in under 2000 characters")
	}
	if len(r.Create)+len(r.Update)+len(r.Remove) == 0 {
		return Changes{}, errors.New("a preview needs at least one file to change")
	}
	if len(r.Create)+len(r.Update)+len(r.Remove) > maxFiles {
		return Changes{}, fmt.Errorf("a preview may change at most %d files", maxFiles)
	}
	base := "pods/" + r.Dir + "/"
	seen := map[string]bool{}
	check := func(path string) error {
		if !strings.HasPrefix(path, base) || strings.Contains(path, "..") || strings.Contains(path, "//") || strings.HasSuffix(path, "/") || strings.ContainsAny(path, "\\\x00") {
			return fmt.Errorf("%q is outside %s", path, base)
		}
		if seen[path] {
			return fmt.Errorf("%q is listed twice", path)
		}
		seen[path] = true
		return nil
	}
	for _, files := range []map[string]string{r.Create, r.Update} {
		for path, content := range files {
			if err := check(path); err != nil {
				return Changes{}, err
			}
			if len(content) > maxFileBytes {
				return Changes{}, fmt.Errorf("%q is larger than %d KB", path, maxFileBytes>>10)
			}
		}
	}
	for _, path := range r.Remove {
		if err := check(path); err != nil {
			return Changes{}, err
		}
	}
	return Changes{
		// The 12-character id the agent appends after this prefix completes the name Argo CD
		// matches; see pods/argocd/previews/applicationset.yaml.tmpl.
		Prefix: "adaetum/preview-" + r.App,
		Title:  "Preview: change " + r.App,
		Body: reason + "\n\nOpened for a preview. When previews are on, this branch is deployed from " +
			"its own namespace so it can be tried first; merge or close this pull request to end it.",
		Create: r.Create, Update: r.Update, Remove: r.Remove,
	}, nil
}

// HasFrontDoor reports whether an app's .app.yaml names the service a preview should be
// reached through (preview_service and preview_port). Without it the cluster creates no
// address for the preview; see pods/argocd/previews/route.
func HasFrontDoor(appYAML []byte) bool {
	var app struct {
		Service string `yaml:"preview_service"`
		Port    int    `yaml:"preview_port"`
	}
	return yaml.Unmarshal(appYAML, &app) == nil && app.Service != "" && app.Port > 0
}

// Address is a preview's private tailnet address. The machine name must match the host the
// route chart is given (applicationset.yaml.tmpl: preview-<pull request number>-<app>).
// httpOnly is a tailnet without HTTPS certificates.
func Address(number int, app, tailnetDomain string, httpOnly bool) string {
	if number < 1 || tailnetDomain == "" {
		return ""
	}
	scheme := "https"
	if httpOnly {
		scheme = "http"
	}
	return fmt.Sprintf("%s://preview-%d-%s.%s", scheme, number, app, tailnetDomain)
}

// API serves POST /api/v1/previews.
type API struct {
	// Propose opens the pull request and returns its address, branch and number.
	Propose func(ctx context.Context, changes Changes) (url, branch string, number int, err error)
	// AppFile returns the app's .app.yaml as the change would leave it, so the reply can say
	// whether the running preview will have an address. Optional: without it no address is given.
	AppFile func(ctx context.Context, request Request) ([]byte, error)
	// TailnetDomain is the suffix of private addresses, such as example.ts.net.
	TailnetDomain string
	// HTTPOnly reports whether the tailnet has no HTTPS certificates. Optional.
	HTTPOnly func(ctx context.Context) bool
	// Open counts the preview pull requests that are open now, and Max is how many may be.
	// Opening one past Max is refused. If Open is missing or fails the request is refused too:
	// a cap that cannot be checked is not a cap. (A pull request made by hand in Gitea is
	// counted but cannot be stopped; the cluster's own limit is the per-preview quota.)
	Open        func(ctx context.Context) (int, error)
	Max         int
	Audit       func(entry any) error
	RequireUser func(http.Handler) http.Handler
	Who         func(*http.Request) string
}

// Register adds the route behind the sign-in guard.
func (a *API) Register(mux *http.ServeMux) {
	var handler http.Handler = http.HandlerFunc(a.serve)
	if a.RequireUser != nil {
		handler = a.RequireUser(handler)
	}
	mux.Handle("POST /api/v1/previews", handler)
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func (a *API) serve(w http.ResponseWriter, r *http.Request) {
	var request Request
	// Files travel in the body, so the limit is the file limit times the file count plus slack.
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&request); err != nil {
		reply(w, http.StatusBadRequest, map[string]any{"error": "Send the app, its folder under pods/, a reason and the files to change."})
		return
	}
	changes, err := request.Validate()
	if err != nil {
		reply(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if a.Audit == nil || a.Propose == nil || a.Open == nil || a.Max < 1 {
		reply(w, http.StatusServiceUnavailable, map[string]any{"error": "Previews are unavailable: the agent has no repository credential or no record to write to."})
		return
	}
	open, err := a.Open(r.Context())
	if err != nil {
		reply(w, http.StatusBadGateway, map[string]any{"error": "Could not check how many previews are open, so none was opened: " + err.Error()})
		return
	}
	if open >= a.Max {
		reply(w, http.StatusConflict, map[string]any{"error": fmt.Sprintf("%d previews are already open (the limit is %d). Merge or close one first.", open, a.Max)})
		return
	}
	who := ""
	if a.Who != nil {
		who = a.Who(r)
	}
	// Recorded before anything is created, so an opened pull request always has a record.
	files := make([]string, 0, len(request.Create)+len(request.Update)+len(request.Remove))
	for path := range request.Create {
		files = append(files, path)
	}
	for path := range request.Update {
		files = append(files, path)
	}
	files = append(files, request.Remove...)
	if err := a.Audit(map[string]any{"time": time.Now().UTC(), "action": "preview-proposal", "app": request.App, "files": files, "by": who}); err != nil {
		reply(w, http.StatusServiceUnavailable, map[string]any{"error": "The change was refused because the record cannot be written."})
		return
	}
	url, branch, number, err := a.Propose(r.Context(), changes)
	if err != nil {
		reply(w, http.StatusBadGateway, map[string]any{"error": "The repository refused the preview: " + err.Error(), "branch": branch})
		return
	}
	body := map[string]any{"url": url, "branch": branch,
		"note": "Nothing is deployed until the cluster has previews turned on (platform.yaml spec.previews.enabled). Merge or close the pull request to end the preview."}
	// The address of the running preview, only when the app declares a front door; it works
	// once the cluster has deployed the preview, which takes a minute or two.
	if a.AppFile != nil {
		if content, err := a.AppFile(r.Context(), request); err == nil && HasFrontDoor(content) {
			body["preview_address"] = Address(number, request.App, a.TailnetDomain, a.HTTPOnly != nil && a.HTTPOnly(r.Context()))
		}
	}
	if body["preview_address"] == nil || body["preview_address"] == "" {
		delete(body, "preview_address")
		body["address_note"] = "This app has no preview address: its .app.yaml does not name a front door (preview_service and preview_port)."
	}
	reply(w, http.StatusOK, body)
}
