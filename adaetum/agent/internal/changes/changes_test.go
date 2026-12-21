package changes

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNormalizesSourcesAndDoesNotExposeAnsibleValues(t *testing.T) {
	d := t.TempDir()
	sec := filepath.Join(d, "security")
	ans := filepath.Join(d, "ansible")
	_ = os.WriteFile(sec, []byte(`{"time":"2026-01-02T03:04:05Z","lever":"ansible","enabled":true,"by":"a@example.com","via":"web","reason":"secret text"}`+"\n"), 0600)
	_ = os.WriteFile(ans, []byte(`{"time":"2026-01-02T03:05:05Z","event":"finish","id":"a1","playbook":"upgrade.yml","limit":["node1"],"check":false,"vars":{"password":"NEVER SHOW","version":"1"},"by":"a@example.com","status":"succeeded","exitCode":0}`+"\n"), 0600)
	r := Read(Options{SecurityPath: sec, AnsiblePath: ans, Runs: []json.RawMessage{json.RawMessage(`{"at":"2026-01-02T03:06:05Z","kind":"run.finished","runId":"r1","procedure":"deploy","state":"succeeded"}`)}}, Filter{From: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC), To: time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC)})
	if len(r.Items) != 3 || r.Items[0].Source != "runs" {
		t.Fatalf("%+v", r.Items)
	}
	b, _ := json.Marshal(r)
	if strings.Contains(string(b), "NEVER SHOW") || strings.Contains(string(b), "secret text") {
		t.Fatal(string(b))
	}
	if got := r.Items[1].Detail["varKeys"]; len(got.([]string)) != 2 {
		t.Fatalf("%v", got)
	}
}
func TestMissingMalformedCappedFiltersAndLimit(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a")
	payload := strings.Repeat(" ", int(MaxFileBytes)+10) + `{"time":"2026-02-02T00:00:00Z","event":"start","playbook":"wanted","by":"A@EXAMPLE.COM","vars":{}}` + "\n{broken}\n"
	_ = os.WriteFile(p, []byte(payload), 0600)
	r := Read(Options{SecurityPath: "", AnsiblePath: p}, Filter{From: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), To: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), Who: "example.com", Target: "want", Limit: 1})
	if r.Sources[0].Available || !r.Sources[1].Capped || r.Sources[1].Skipped != 1 || len(r.Items) != 1 {
		t.Fatalf("%+v", r)
	}
}
func TestCSVFormulaEscaping(t *testing.T) {
	b := CSV([]Item{{Time: time.Now(), Who: "=cmd", Action: "+x", Target: "-x", Result: "@x", Source: "runs"}})
	if !strings.Contains(string(b), `'=cmd`) || !strings.Contains(string(b), `'+x`) || !strings.Contains(string(b), `'-x`) || !strings.Contains(string(b), `'@x`) {
		t.Fatal(string(b))
	}
}

func TestCSVExportIncludesCoverageAfterStableEventColumns(t *testing.T) {
	from := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	to := from.Add(24 * time.Hour)
	got := string(CSVExport(Result{
		Items:   []Item{{Time: from, Who: "=bad", Action: "run", Source: "runs"}},
		Sources: []SourceStatus{{Source: "security", Available: false}, {Source: "ansible", Available: true, Capped: true, Skipped: 2}},
		From:    from, To: to, Truncated: true,
	}))
	if !strings.Contains(got, "'=bad,run,,,runs") || !strings.HasPrefix(got, "time,who,action,target,result,source,detail") {
		t.Fatalf("event columns or formula escaping changed: %s", got)
	}
	for _, want := range []string{"\n\ncoverage,source,availability,file limit,line limit,skipped,selected range", "coverage,security,unavailable", "coverage,ansible,available,2 MiB tail used,2 MiB per line,2,", "result limit reached"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %s", want, got)
		}
	}
}

func TestDurableAuditSourcesUseAllowlistedFields(t *testing.T) {
	d := t.TempDir()
	paths := []string{
		filepath.Join(d, "releases"), filepath.Join(d, "volumes"),
		filepath.Join(d, "notifications"), filepath.Join(d, "backups"),
		filepath.Join(d, "previews"),
	}
	lines := [][]string{
		{`{"time":"2026-02-02T00:00:01Z","event":"release_proposal_created","version":"v1","by":"owner","manifest_hash":"TOPSECRET"}`, `{broken}`},
		{`{"time":"2026-02-02T00:00:02Z","action":"volume-backup","volume":"vol-a","mode":"enabled","by":"owner","secret":"TOPSECRET"}`, `{broken}`},
		{`{"time":"2026-02-02T00:00:03Z","setting":"alert-destination","action":"updated","destination":"https://user:pass@hook.invalid/TOPSECRET","by":"owner"}`, `{broken}`},
		{`{"time":"2026-02-02T00:00:04Z","action":"schedules","tier":"daily","schedules":["TOPSECRET"],"by":"owner"}`, `{broken}`},
		{`{"time":"2026-02-02T00:00:05Z","action":"preview-proposal","app":"demo","files":{"secret.yaml":"TOPSECRET"},"by":"owner"}`, `{broken}`},
	}
	for i, path := range paths {
		_ = os.WriteFile(path, []byte(strings.Join(lines[i], "\n")+"\n"), 0600)
	}
	r := Read(Options{ReleasePath: paths[0], VolumePath: paths[1], NotificationPath: paths[2], BackupPath: paths[3], PreviewPath: paths[4]}, Filter{
		From: time.Date(2026, 2, 2, 0, 0, 0, 0, time.UTC), To: time.Date(2026, 2, 3, 0, 0, 0, 0, time.UTC),
		Sources: map[string]bool{"releases": true, "backup-volumes": true, "notifications": true, "backups": true, "previews": true},
	})
	if len(r.Items) != 5 {
		t.Fatalf("%+v", r)
	}
	for _, s := range r.Sources {
		if s.Available && s.Source != "runs" && s.Source != "security" && s.Source != "ansible" && s.Skipped != 1 {
			t.Fatalf("%+v", s)
		}
	}
	b, _ := json.Marshal(r)
	if strings.Contains(string(b), "TOPSECRET") || strings.Contains(string(b), "hook.invalid") || strings.Contains(string(b), "user:pass") {
		t.Fatal(string(b))
	}
}
