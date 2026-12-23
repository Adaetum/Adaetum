package releases

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

const originalKustomization = `apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
resources:
  - deployment.yaml
images:
  - name: adaetum-agent
    newName: ghcr.io/adaetum/adaetum-agent
    newTag: old
  - name: adaetum-auth
    newName: ghcr.io/adaetum/adaetum-auth
    newTag: old
  - name: adaetum-embed
    newName: ghcr.io/adaetum/adaetum-embed
    newTag: old
  - name: unrelated
    newTag: keep
`

func TestPinImagesOnlyChangesKnownEntries(t *testing.T) {
	result, err := PinImages([]byte(originalKustomization), fixture("1.2.3"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Images []struct {
			Name    string `yaml:"name"`
			NewName string `yaml:"newName"`
			NewTag  string `yaml:"newTag"`
			Digest  string `yaml:"digest"`
		} `yaml:"images"`
	}
	if err := yaml.Unmarshal(result, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Images) != 4 || doc.Images[0].Digest != "sha256:"+strings.Repeat("b", 64) || doc.Images[0].NewTag != "adaetum-v1.2.3" || doc.Images[3].Name != "unrelated" || doc.Images[3].NewTag != "keep" {
		t.Fatalf("unexpected image rewrite: %s", result)
	}
	if _, err := PinImages(result, fixture("1.2.3")); err == nil {
		t.Fatal("already pinned release was accepted")
	}
	if _, err := PinImages([]byte(strings.Replace(originalKustomization, "name: adaetum-auth", "name: adaetum-agent", 1)), fixture("1.2.3")); err == nil {
		t.Fatal("duplicate image was accepted")
	}
}
func TestGitOpsCreatesASeparateReviewBranchAndPullRequest(t *testing.T) {
	var server *httptest.Server
	var sawCommit, sawPR bool
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "token test-token" {
			t.Error("missing token")
		}
		switch {
		case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/contents/"+gitopsFile):
			fmt.Fprintf(w, `{"sha":"abc","encoding":"base64","content":%q}`, base64.StdEncoding.EncodeToString([]byte(originalKustomization)))
		case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/contents/adaetum/host-agent-release.json"):
			fmt.Fprint(w, `{"sha":"host-sha"}`)
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/contents"):
			var body struct {
				Branch    string `json:"branch"`
				NewBranch string `json:"new_branch"`
				Files     []struct{ Path, Operation, Content, SHA string }
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			decoded, _ := base64.StdEncoding.DecodeString(body.Files[0].Content)
			if len(body.Files) == 2 {
				data, err := base64.StdEncoding.DecodeString(body.Files[1].Content)
				var lock struct {
					Version string            `json:"version"`
					SHA256  map[string]string `json:"sha256"`
					Screen  map[string]string `json:"screen_sha256"`
				}
				if err != nil || json.Unmarshal(data, &lock) != nil || lock.Version != "1.2.3" || lock.SHA256["amd64"] != strings.Repeat("c", 64) || lock.SHA256["arm64"] != strings.Repeat("c", 64) || lock.Screen["amd64"] != strings.Repeat("d", 64) || lock.Screen["arm64"] != strings.Repeat("e", 64) {
					t.Errorf("invalid host release pin: %s", data)
				}
			}
			if len(body.Files) != 2 || body.Files[1].Path != "adaetum/host-agent-release.json" || body.Files[1].SHA != "host-sha" {
				t.Errorf("missing host release pin: %+v", body.Files)
			}
			if body.Branch != "main" || !strings.HasPrefix(body.NewBranch, "adaetum/update-v1.2.3-") || body.Files[0].Path != gitopsFile || body.Files[0].SHA != "abc" || !strings.Contains(string(decoded), "digest: sha256:") {
				t.Errorf("unexpected change: %+v", body)
			}
			sawCommit = true
			w.WriteHeader(http.StatusCreated)
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/pulls"):
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["base"] != "main" || !strings.HasPrefix(body["head"], "adaetum/update-v1.2.3-") {
				t.Errorf("unexpected pull: %v", body)
			}
			sawPR = true
			w.WriteHeader(http.StatusCreated)
			fmt.Fprint(w, `{"number":1}`)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	token := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(token, []byte("test-token"), 0600); err != nil {
		t.Fatal(err)
	}
	g := GitOps{BaseURL: server.URL, Owner: "owner", Repository: "repo", Branch: "main", TokenFile: token, HTTP: server.Client()}
	release := fixture("1.2.3")
	release.Binaries["adaetum-screen-linux-amd64"] = Binary{URL: "https://github.com/Adaetum/Adaetum/releases/download/adaetum-v1.2.3/adaetum-screen-linux-amd64", SHA256: strings.Repeat("d", 64)}
	release.Binaries["adaetum-screen-linux-arm64"] = Binary{URL: "https://github.com/Adaetum/Adaetum/releases/download/adaetum-v1.2.3/adaetum-screen-linux-arm64", SHA256: strings.Repeat("e", 64)}
	proposal, err := g.CreateProposal(context.Background(), release)
	if err != nil {
		t.Fatal(err)
	}
	if !sawCommit || !sawPR || !strings.HasSuffix(proposal.URL, "/pulls/1") {
		t.Fatalf("proposal=%+v commit=%v pull=%v", proposal, sawCommit, sawPR)
	}
}

func TestOnlyOldPreviewPullRequestsAreClosedAndTheClosureIsRecordedFirst(t *testing.T) {
	now := time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)
	var calls, recorded []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		switch {
		case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/pulls"):
			fmt.Fprintf(w, `[
			 {"number":1,"created_at":%q,"head":{"ref":"adaetum/preview-plex-0123456789ab"}},
			 {"number":2,"created_at":%q,"head":{"ref":"adaetum/preview-plex-ba9876543210"}},
			 {"number":3,"created_at":%q,"head":{"ref":"adaetum/update-v1-aaaaaaaaaaaa"}}]`,
				now.Add(-30*time.Hour).Format(time.RFC3339), now.Add(-2*time.Hour).Format(time.RFC3339), now.Add(-90*time.Hour).Format(time.RFC3339))
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer server.Close()
	token := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(token, []byte("t"), 0600); err != nil {
		t.Fatal(err)
	}
	g := GitOps{BaseURL: server.URL, Owner: "o", Repository: "r", Branch: "main", TokenFile: token, HTTP: server.Client()}
	closed, err := g.ClosePullsOlderThan(context.Background(), "adaetum/preview-", 24*time.Hour, now, func(entry any) error {
		recorded = append(recorded, fmt.Sprint(len(calls)))
		return nil
	})
	if err != nil || len(closed) != 1 || closed[0] != 1 {
		t.Fatalf("closed %v err %v", closed, err)
	}
	// Recorded when only the listing call had been made, i.e. before the pull request was closed.
	if len(recorded) != 1 || recorded[0] != "1" {
		t.Errorf("recorded %v", recorded)
	}
	if strings.Join(calls, "|") != "GET /api/v1/repos/o/r/pulls|PATCH /api/v1/repos/o/r/pulls/1|DELETE /api/v1/repos/o/r/branches/adaetum/preview-plex-0123456789ab" {
		t.Errorf("calls %v", calls)
	}
	// A refused record closes nothing.
	calls = nil
	if closed, err := g.ClosePullsOlderThan(context.Background(), "adaetum/preview-", 24*time.Hour, now, func(any) error { return errors.New("no") }); err == nil || len(closed) != 0 || len(calls) != 1 {
		t.Errorf("closed %v err %v calls %v", closed, err, calls)
	}
}
