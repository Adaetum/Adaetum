package releases

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const gitopsFile = "pods/adaetum/agent/kustomization.yaml"

var repoPart = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
var branchName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]*$`)

type Proposal struct {
	URL    string `json:"url"`
	Branch string `json:"branch"`
	// Number is the pull request's number; previews use it in their address.
	Number int `json:"number,omitempty"`
}

// GitOps proposes an update to exactly one known file on a new branch in the
// operator's existing Gitea repository. It never merges or changes the base branch.
type GitOps struct {
	BaseURL, PublicHost, Owner, Repository, Branch, TokenFile string
	HTTP                                                      *http.Client
}

func (g GitOps) configured() error {
	if !repoPart.MatchString(g.Owner) || !repoPart.MatchString(g.Repository) || !branchName.MatchString(g.Branch) || strings.Contains(g.Branch, "..") || strings.HasSuffix(g.Branch, "/") {
		return errors.New("the GitOps repository or branch is not configured")
	}
	if g.TokenFile == "" {
		return errors.New("the GitOps update credential is not configured")
	}
	if g.PublicHost != "" && !regexp.MustCompile(`^[A-Za-z0-9.-]+$`).MatchString(g.PublicHost) {
		return errors.New("the public Gitea host is invalid")
	}
	return nil
}
func (g GitOps) call(ctx context.Context, method, path string, body any, out any) error {
	token, err := os.ReadFile(g.TokenFile)
	if err != nil {
		return errors.New("the GitOps update credential is not available")
	}
	value := strings.TrimSpace(string(token))
	if value == "" {
		return errors.New("the GitOps update credential is empty")
	}
	var payload io.Reader
	if body != nil {
		data, e := json.Marshal(body)
		if e != nil {
			return e
		}
		payload = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(g.BaseURL, "/")+path, payload)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "token "+value)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := g.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("Gitea request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Gitea %s returned HTTP %d", method, resp.StatusCode)
	}
	if out != nil {
		if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(out); err != nil {
			return fmt.Errorf("decode Gitea response: %w", err)
		}
	}
	return nil
}
func mappingGet(node *yaml.Node, key string) (*yaml.Node, int) {
	if node.Kind != yaml.MappingNode {
		return nil, -1
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1], i
		}
	}
	return nil, -1
}
func mappingSet(node *yaml.Node, key, value string) {
	old, i := mappingGet(node, key)
	if old != nil {
		old.Kind = yaml.ScalarNode
		old.Tag = "!!str"
		old.Value = value
		return
	}
	node.Content = append(node.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value})
	_ = i
}

// PinImages changes only the three known Kustomize image entries, preserving the
// rest of the operator's file and rejecting missing or duplicate entries.
func PinImages(content []byte, m Manifest) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(content, &doc); err != nil {
		return nil, fmt.Errorf("read agent kustomization: %w", err)
	}
	if len(doc.Content) != 1 {
		return nil, errors.New("agent kustomization is empty")
	}
	images, _ := mappingGet(doc.Content[0], "images")
	if images == nil || images.Kind != yaml.SequenceNode {
		return nil, errors.New("agent kustomization has no image list")
	}
	seen := map[string]bool{}
	changed := false
	for _, item := range images.Content {
		name, _ := mappingGet(item, "name")
		if name == nil {
			continue
		}
		component := strings.TrimPrefix(name.Value, "adaetum-")
		if component != "agent" && component != "auth" && component != "embed" {
			continue
		}
		if name.Value != "adaetum-"+component || seen[component] {
			return nil, errors.New("agent kustomization has duplicate image entries")
		}
		seen[component] = true
		image, ok := m.Images[component]
		if !ok {
			return nil, fmt.Errorf("release is missing the %s image", component)
		}
		target, digest, ok := strings.Cut(image, "@sha256:")
		if !ok || target != "ghcr.io/adaetum/adaetum-"+component || !hashPattern.MatchString(digest) {
			return nil, fmt.Errorf("release has an invalid %s digest", component)
		}
		oldName, _ := mappingGet(item, "newName")
		oldDigest, _ := mappingGet(item, "digest")
		oldTag, _ := mappingGet(item, "newTag")
		// The digest decides what runs. The tag is the release's own, and is there because the
		// cluster's admission policy refuses an image without one as "latest".
		tag := "adaetum-v" + m.Version
		if oldName == nil || oldName.Value != target || oldDigest == nil || oldDigest.Value != "sha256:"+digest || oldTag == nil || oldTag.Value != tag {
			changed = true
		}
		mappingSet(item, "newName", target)
		mappingSet(item, "newTag", tag)
		mappingSet(item, "digest", "sha256:"+digest)
	}
	for _, c := range []string{"agent", "auth", "embed"} {
		if !seen[c] {
			return nil, fmt.Errorf("agent kustomization is missing the %s image", c)
		}
	}
	if !changed {
		return nil, errors.New("this release is already pinned")
	}
	var output bytes.Buffer
	enc := yaml.NewEncoder(&output)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}
func (g GitOps) CreateProposal(ctx context.Context, m Manifest) (Proposal, error) {
	if err := g.configured(); err != nil {
		return Proposal{}, err
	}
	prefix := "/api/v1/repos/" + url.PathEscape(g.Owner) + "/" + url.PathEscape(g.Repository)
	var current struct {
		SHA      string `json:"sha"`
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
	}
	if err := g.call(ctx, "GET", prefix+"/contents/"+gitopsFile+"?ref="+url.QueryEscape(g.Branch), nil, &current); err != nil {
		return Proposal{}, err
	}
	if current.SHA == "" || current.Encoding != "base64" {
		return Proposal{}, errors.New("Gitea returned invalid file metadata")
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(current.Content, "\n", ""))
	if err != nil {
		return Proposal{}, errors.New("Gitea returned invalid file content")
	}
	updated, err := PinImages(decoded, m)
	if err != nil {
		return Proposal{}, err
	}
	if bytes.Equal(bytes.TrimSpace(decoded), bytes.TrimSpace(updated)) {
		return Proposal{}, errors.New("this release is already pinned")
	}
	// New media and cluster images must advance together in the reviewed change.
	if err := validate(m, m.Version, "adaetum-v"+m.Version); err != nil {
		return Proposal{}, err
	}
	const hostReleaseFile = "adaetum/host-agent-release.json"
	var hostFile struct {
		SHA string `json:"sha"`
	}
	if err := g.call(ctx, "GET", prefix+"/contents/"+hostReleaseFile+"?ref="+url.QueryEscape(g.Branch), nil, &hostFile); err != nil {
		return Proposal{}, err
	}
	if hostFile.SHA == "" {
		return Proposal{}, errors.New("Gitea returned invalid host release metadata")
	}
	hostLock := map[string]any{"version": m.Version, "sha256": map[string]string{
		"amd64": m.Binaries["adaetum-agent-linux-amd64"].SHA256,
		"arm64": m.Binaries["adaetum-agent-linux-arm64"].SHA256,
	}}
	// Releases before the display program was part of one have none; media then builds it.
	if screen, ok := m.Binaries["adaetum-screen-linux-amd64"]; ok {
		hostLock["screen_sha256"] = map[string]string{
			"amd64": screen.SHA256,
			"arm64": m.Binaries["adaetum-screen-linux-arm64"].SHA256,
		}
	}
	hostData, err := json.MarshalIndent(hostLock, "", "  ")
	if err != nil {
		return Proposal{}, err
	}
	hostData = append(hostData, '\n')
	var random [6]byte
	if _, err := rand.Read(random[:]); err != nil {
		return Proposal{}, err
	}
	branch := "adaetum/update-v" + m.Version + "-" + hex.EncodeToString(random[:])
	payload := map[string]any{"branch": g.Branch, "new_branch": branch, "message": "Update Adaetum agent to " + m.Version, "files": []any{map[string]any{"operation": "update", "path": gitopsFile, "sha": current.SHA, "content": base64.StdEncoding.EncodeToString(updated)}, map[string]any{"operation": "update", "path": hostReleaseFile, "sha": hostFile.SHA, "content": base64.StdEncoding.EncodeToString(hostData)}}}
	if err := g.call(ctx, "POST", prefix+"/contents", payload, nil); err != nil {
		return Proposal{}, err
	}
	var pull struct {
		Number int `json:"number"`
	}
	body := map[string]any{"base": g.Branch, "head": branch, "title": "Update Adaetum agent to " + m.Version, "body": "Pins the agent, auth, and embedding images and the host agent included in new installer media. Review and merge to apply the update."}
	if err := g.call(ctx, "POST", prefix+"/pulls", body, &pull); err != nil {
		return Proposal{Branch: branch}, fmt.Errorf("the update branch %s was created, but the pull request failed: %w", branch, err)
	}
	if pull.Number <= 0 {
		return Proposal{Branch: branch}, errors.New("the pull request was created but Gitea returned no pull request number")
	}
	base := strings.TrimRight(g.BaseURL, "/")
	if g.PublicHost != "" {
		if !regexp.MustCompile(`^[A-Za-z0-9.-]+$`).MatchString(g.PublicHost) {
			return Proposal{Branch: branch}, errors.New("the pull request was created but the public Gitea host is invalid")
		}
		base = "https://" + g.PublicHost
	}
	return Proposal{URL: fmt.Sprintf("%s/%s/%s/pulls/%d", base, url.PathEscape(g.Owner), url.PathEscape(g.Repository), pull.Number), Branch: branch}, nil
}

func NewGitOps(owner, repo, branch, publicHost, tokenFile string) GitOps {
	return GitOps{BaseURL: "http://gitea-http.gitea.svc.cluster.local:3000", PublicHost: publicHost, Owner: owner, Repository: repo, Branch: branch, TokenFile: tokenFile, HTTP: &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// ProposeFiles creates new files on a new branch and opens a pull request for them. See
// ProposeChanges; this is the create-only case.
func (g GitOps) ProposeFiles(ctx context.Context, branchPrefix, title, body string, files map[string]string) (Proposal, error) {
	return g.ProposeChanges(ctx, branchPrefix, title, body, files, nil, nil)
}

// ProposeChanges creates new files, replaces existing ones (update) and deletes others on a new branch and opens a pull
// request. Like CreateProposal it never merges and never touches the base branch. Every created
// path must be new (Gitea refuses the whole change otherwise), so it cannot overwrite something
// an operator has edited, and every removed path must exist. branchPrefix names the change
// ("adaetum/backups").
func (g GitOps) ProposeChanges(ctx context.Context, branchPrefix, title, body string, create, update map[string]string, remove []string) (Proposal, error) {
	if err := g.configured(); err != nil {
		return Proposal{}, err
	}
	if !branchName.MatchString(branchPrefix) || strings.Contains(branchPrefix, "..") || len(create)+len(update)+len(remove) == 0 {
		return Proposal{}, errors.New("the proposal needs a valid branch name and at least one change")
	}
	prefix := "/api/v1/repos/" + url.PathEscape(g.Owner) + "/" + url.PathEscape(g.Repository)
	changes := make([]any, 0, len(create)+len(remove))
	for path, content := range create {
		changes = append(changes, map[string]any{"operation": "create", "path": path, "content": base64.StdEncoding.EncodeToString([]byte(content))})
	}
	// An update replaces a file that must already exist; Gitea needs its current sha to do so.
	for path, content := range update {
		var current struct {
			SHA string `json:"sha"`
		}
		if err := g.call(ctx, "GET", prefix+"/contents/"+path+"?ref="+url.QueryEscape(g.Branch), nil, &current); err != nil {
			return Proposal{}, fmt.Errorf("reading %s to change it: %w", path, err)
		}
		changes = append(changes, map[string]any{"operation": "update", "path": path, "sha": current.SHA, "content": base64.StdEncoding.EncodeToString([]byte(content))})
	}
	for _, path := range remove {
		var current struct {
			SHA string `json:"sha"`
		}
		if err := g.call(ctx, "GET", prefix+"/contents/"+path+"?ref="+url.QueryEscape(g.Branch), nil, &current); err != nil {
			return Proposal{}, fmt.Errorf("reading %s to remove it: %w", path, err)
		}
		changes = append(changes, map[string]any{"operation": "delete", "path": path, "sha": current.SHA})
	}
	var random [6]byte
	if _, err := rand.Read(random[:]); err != nil {
		return Proposal{}, err
	}
	branch := branchPrefix + "-" + hex.EncodeToString(random[:])
	if err := g.call(ctx, "POST", prefix+"/contents", map[string]any{"branch": g.Branch, "new_branch": branch, "message": title, "files": changes}, nil); err != nil {
		return Proposal{}, err
	}
	var pull struct {
		Number int `json:"number"`
	}
	if err := g.call(ctx, "POST", prefix+"/pulls", map[string]any{"base": g.Branch, "head": branch, "title": title, "body": body}, &pull); err != nil {
		return Proposal{Branch: branch}, fmt.Errorf("the branch %s was created, but the pull request failed: %w", branch, err)
	}
	base := strings.TrimRight(g.BaseURL, "/")
	if g.PublicHost != "" {
		base = "https://" + g.PublicHost
	}
	return Proposal{URL: fmt.Sprintf("%s/%s/%s/pulls/%d", base, url.PathEscape(g.Owner), url.PathEscape(g.Repository), pull.Number), Branch: branch, Number: pull.Number}, nil
}

// ReadFile returns one file from the repository's base branch, for checking what a change
// would sit next to. A missing file is an error.
func (g GitOps) ReadFile(ctx context.Context, path string) ([]byte, error) {
	if err := g.configured(); err != nil {
		return nil, err
	}
	prefix := "/api/v1/repos/" + url.PathEscape(g.Owner) + "/" + url.PathEscape(g.Repository)
	var file struct {
		Content string `json:"content"`
	}
	if err := g.call(ctx, "GET", prefix+"/contents/"+path+"?ref="+url.QueryEscape(g.Branch), nil, &file); err != nil {
		return nil, err
	}
	return base64.StdEncoding.DecodeString(strings.ReplaceAll(file.Content, "\n", ""))
}

// CountOpenPulls counts open pull requests whose branch starts with branchPrefix. It reads
// at most 10 pages of 50, which is far more than any cap the previews allow; reaching the
// end of that range is reported as an error rather than a short count, so a caller that
// enforces a cap fails closed.
func (g GitOps) CountOpenPulls(ctx context.Context, branchPrefix string) (int, error) {
	if err := g.configured(); err != nil {
		return 0, err
	}
	prefix := "/api/v1/repos/" + url.PathEscape(g.Owner) + "/" + url.PathEscape(g.Repository)
	count := 0
	for page := 1; page <= 10; page++ {
		var pulls []struct {
			Head struct {
				Ref string `json:"ref"`
			} `json:"head"`
		}
		if err := g.call(ctx, "GET", fmt.Sprintf("%s/pulls?state=open&limit=50&page=%d", prefix, page), nil, &pulls); err != nil {
			return 0, err
		}
		for _, pull := range pulls {
			if strings.HasPrefix(pull.Head.Ref, branchPrefix) {
				count++
			}
		}
		if len(pulls) < 50 {
			return count, nil
		}
	}
	return 0, errors.New("there are too many open pull requests to count")
}

// ClosePullsOlderThan closes open pull requests whose branch starts with branchPrefix and
// that were opened more than maxAge before now, and deletes their branches. For previews,
// closing the pull request is what makes Argo CD remove the deployment. Each closure is
// passed to record BEFORE it happens, and if record fails nothing further is closed. It
// returns the numbers it closed. A branch that cannot be deleted is not an error: the
// preview is already gone once the pull request is closed.
func (g GitOps) ClosePullsOlderThan(ctx context.Context, branchPrefix string, maxAge time.Duration, now time.Time, record func(any) error) ([]int, error) {
	if err := g.configured(); err != nil {
		return nil, err
	}
	prefix := "/api/v1/repos/" + url.PathEscape(g.Owner) + "/" + url.PathEscape(g.Repository)
	type pull struct {
		Number  int       `json:"number"`
		Created time.Time `json:"created_at"`
		Head    struct {
			Ref string `json:"ref"`
		} `json:"head"`
	}
	var expired []pull
	for page := 1; ; page++ {
		if page > 10 {
			return nil, errors.New("there are too many open pull requests to check")
		}
		var pulls []pull
		if err := g.call(ctx, "GET", fmt.Sprintf("%s/pulls?state=open&limit=50&page=%d", prefix, page), nil, &pulls); err != nil {
			return nil, err
		}
		for _, p := range pulls {
			if strings.HasPrefix(p.Head.Ref, branchPrefix) && branchName.MatchString(p.Head.Ref) && now.Sub(p.Created) > maxAge {
				expired = append(expired, p)
			}
		}
		if len(pulls) < 50 {
			break
		}
	}
	var closed []int
	for _, p := range expired {
		if err := record(map[string]any{"action": "expire_preview", "pull": p.Number, "branch": p.Head.Ref, "opened": p.Created}); err != nil {
			return closed, err
		}
		if err := g.call(ctx, "PATCH", fmt.Sprintf("%s/pulls/%d", prefix, p.Number), map[string]string{"state": "closed"}, nil); err != nil {
			return closed, fmt.Errorf("closing pull request %d: %w", p.Number, err)
		}
		closed = append(closed, p.Number)
		_ = g.call(ctx, "DELETE", prefix+"/branches/"+p.Head.Ref, nil, nil)
	}
	return closed, nil
}
