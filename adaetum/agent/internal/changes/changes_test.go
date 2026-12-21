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
