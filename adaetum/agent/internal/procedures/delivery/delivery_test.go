package delivery

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Adaetum/Adaetum/agent/internal/procedures/bootstate"
	"github.com/Adaetum/Adaetum/agent/internal/runs"
)

type memory map[string][]byte

func (m memory) Read(p string) ([]byte, error) {
	if data, ok := m[p]; ok {
		return data, nil
	}
	return nil, fs.ErrNotExist
}
func (m memory) Stat(string) (fs.FileInfo, error)                       { return nil, fs.ErrNotExist }
func (m memory) MkdirAll(string, fs.FileMode) error                     { return nil }
func (m memory) WriteAtomic(p string, data []byte, _ fs.FileMode) error { m[p] = data; return nil }
func (m memory) Remove(p string) error                                  { delete(m, p); return nil }

type running string

func (r running) RunningStep(context.Context) (string, error) { return string(r), nil }

type entry struct {
	name, body, link string
	kind             byte
	mode             int64
}

func pack(entries ...entry) []byte {
	var out bytes.Buffer
	zipped := gzip.NewWriter(&out)
	archive := tar.NewWriter(zipped)
	for _, e := range entries {
		if e.kind == 0 {
			e.kind = tar.TypeReg
		}
		if e.mode == 0 {
			e.mode = 0o644
		}
		_ = archive.WriteHeader(&tar.Header{Name: e.name, Typeflag: e.kind, Linkname: e.link, Mode: e.mode, Size: int64(len(e.body))})
		_, _ = archive.Write([]byte(e.body))
	}
	_ = archive.Close()
	_ = zipped.Close()
	return out.Bytes()
}

func usable(extra ...entry) []entry {
	var out []entry
	for _, name := range needed {
		out = append(out, entry{name: name, body: "x"})
	}
	return append(out, extra...)
}

func sum(data []byte) string {
	s := sha256.Sum256(data)
	return hex.EncodeToString(s[:])
}

func tree(t *testing.T, dir string) string {
	t.Helper()
	var names []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, _ error) error {
		if d != nil && !d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			names = append(names, rel)
		}
		return nil
	})
	return strings.Join(names, " ")
}

func TestABundleReplacesTheContentAndKeepsTheDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ansible-runner")
	first := pack(usable(entry{name: "pods/old.yaml", body: "old"}, entry{name: "pods/both.yaml", body: "1"})...)
	if err := install(bytes.NewReader(first), dir, sum(first)); err != nil {
		t.Fatal(err)
	}
	before, _ := os.Stat(dir)
	stale := filepath.Join(filepath.Dir(dir), ".bundle-interrupted")
	_ = os.Mkdir(stale, 0o700)
	second := pack(usable(entry{name: "pods/both.yaml", body: "2"}, entry{name: scripts + "x.py", mode: 0o755})...)
	if err := install(bytes.NewReader(second), dir, sum(second)); err != nil {
		t.Fatal(err)
	}
	after, _ := os.Stat(dir)
	if !os.SameFile(before, after) {
		t.Error("the directory itself was replaced; a pod that mounts it would see the deleted one")
	}
	if data, _ := os.ReadFile(dir + "/pods/both.yaml"); string(data) != "2" {
		t.Errorf("content is %q", data)
	}
	if got := tree(t, dir); strings.Contains(got, "old.yaml") {
		t.Errorf("a removed file is still there: %s", got)
	}
	for name, mode := range map[string]fs.FileMode{needed[0]: 0o755, needed[1]: 0o755, scripts + "x.py": 0o755, "pods/both.yaml": 0o644} {
		if info, err := os.Stat(filepath.Join(dir, name)); err != nil || info.Mode().Perm() != mode {
			t.Errorf("%s: %v %v", name, info.Mode(), err)
		}
	}
	if left, _ := os.ReadDir(filepath.Dir(dir)); len(left) != 1 {
		t.Errorf("work files were left behind: %v", left)
	}
}

func TestABadBundleChangesNothing(t *testing.T) {
	good := pack(usable()...)
	for name, c := range map[string]struct {
		data []byte
		sum  string
	}{
		"wrong checksum": {good, strings.Repeat("0", 64)},
		"not an archive": {[]byte("<html>"), sum([]byte("<html>"))},
		"truncated":      {good[:len(good)/2], sum(good[:len(good)/2])},
		"escapes":        {pack(usable(entry{name: "../evil", body: "x"})...), ""},
		"absolute":       {pack(usable(entry{name: "/etc/evil", body: "x"})...), ""},
		"symlink":        {pack(usable(entry{name: "a", kind: tar.TypeSymlink, link: "/etc"}, entry{name: "a/evil", body: "x"})...), ""},
		"hard link":      {pack(usable(entry{name: "a", kind: tar.TypeLink, link: "/etc/passwd"})...), ""},
		"older bundle":   {pack(entry{name: needed[0], body: "x"}), ""},
	} {
		root := t.TempDir()
		dir := filepath.Join(root, "ansible-runner")
		if err := install(bytes.NewReader(good), dir, sum(good)); err != nil {
			t.Fatal(err)
		}
		before := tree(t, root)
		if c.sum == "" {
			c.sum = sum(c.data)
		}
		if err := install(bytes.NewReader(c.data), dir, c.sum); err == nil {
			t.Errorf("%s was installed", name)
		}
		if after := tree(t, root); after != before {
			t.Errorf("%s changed the machine:\n%s\n%s", name, before, after)
		}
	}
}

func source(t *testing.T, files memory, handler http.HandlerFunc) Source {
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	files[bootstate.SettingsFile] = []byte("BOOTSTRAP_RUNTIME_ENV_URL='" + server.URL + "/p?token=hunter2'\nBOOTSTRAP_SHARED_TOKEN=hunter2\n")
	return Source{Files: files, Steps: running(""), Client: NewClient(), Dir: t.TempDir()}
}

func kind(err error) runs.FailureKind {
	var failure *runs.Failure
	if errors.As(err, &failure) {
		return failure.Kind
	}
	return ""
}

func TestWhatThePayloadsAnswersMean(t *testing.T) {
	for name, c := range map[string]struct {
		code int
		body string
		want runs.FailureKind
	}{
		"refused":     {403, "", runs.FailBroken},
		"missing":     {404, "", runs.FailBroken},
		"down":        {503, "", runs.FailTransient},
		"a web page":  {200, "<html>hunter2</html>", runs.FailBroken},
		"empty":       {200, "\n", runs.FailBroken},
		"a redirect":  {302, "", runs.FailTransient},
		"a good one":  {200, "A=1\n", ""},
		"a large one": {200, "A=" + strings.Repeat("x", maxPayload), runs.FailBroken},
	} {
		s := source(t, memory{}, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/p" {
				t.Errorf("%s: a redirect was followed", name)
			}
			w.Header().Set("Location", "/elsewhere")
			w.WriteHeader(c.code)
			fmt.Fprint(w, c.body)
		})
		_, err := s.published(context.Background())
		if kind(err) != c.want || (err != nil) != (c.want != "") {
			t.Errorf("%s: %v", name, err)
		}
		if err != nil && strings.Contains(err.Error(), "hunter2") {
			t.Errorf("%s: the message carries a secret: %v", name, err)
		}
	}
	s := source(t, memory{}, nil)
	s.Files.(memory)[bootstate.SettingsFile] = []byte("BOOTSTRAP_RUNTIME_ENV_URL='http://127.0.0.1:1/p?token=hunter2'\n")
	if _, err := s.published(context.Background()); kind(err) != runs.FailTransient || strings.Contains(err.Error(), "hunter2") {
		t.Errorf("an unreachable address gave %v", err)
	}
	s.Files.(memory)[bootstate.SettingsFile] = []byte("BOOTSTRAP_RUNTIME_ENV_URL='http://example.com/p'\n")
	if _, err := s.published(context.Background()); kind(err) != runs.FailBroken {
		t.Errorf("the token would have been sent in clear: %v", err)
	}
}

func TestChangedOnlyWhenSomethingNewIsPublished(t *testing.T) {
	files := memory{}
	s := source(t, files, func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "A=1\n") })
	for _, c := range []struct {
		local string
		want  bool
	}{{"", true}, {"A=1\n", false}, {"A=0\n", true}} {
		delete(files, bootstate.PayloadFile)
		if c.local != "" {
			files[bootstate.PayloadFile] = []byte(c.local)
		}
		if got, err := s.Changed(context.Background()); got != c.want || err != nil {
			t.Errorf("local %q: %v %v", c.local, got, err)
		}
	}
	// A machine whose settings were removed has nothing to ask.
	delete(files, bootstate.SettingsFile)
	if got, err := s.Changed(context.Background()); got || err != nil {
		t.Errorf("got %v %v", got, err)
	}
}

func TestNothingIsReplacedUnderARunningStep(t *testing.T) {
	files := memory{}
	s := source(t, files, func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "A=2\n") })
	s.Steps = running("phase60")
	files[bootstate.PayloadFile] = []byte("BOOTSTRAP_BUNDLE_URL=https://x\nBOOTSTRAP_BUNDLE_SHA256=" + strings.Repeat("a", 64) + "\n")
	for _, p := range []*runs.Procedure{Payload(s), Bundle(s)} {
		if status, err := p.Steps[0].Check(context.Background(), runs.Env{}); status != runs.Satisfied || err != nil {
			t.Errorf("%s: %v %v", p.Name, status, err)
		}
	}
	files[bootstate.PayloadFile] = []byte("A=1\n") // names no bundle
	if _, err := Bundle(s).Steps[0].Check(context.Background(), runs.Env{}); kind(err) != runs.FailBroken {
		t.Errorf("a bundle without a checksum gave %v", err)
	}
}
