// Package changes reads existing durable records into a small, read-only timeline.
package changes

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

const MaxFileBytes int64 = 2 << 20

type Item struct {
	Time   time.Time      `json:"time"`
	Who    string         `json:"who"`
	Action string         `json:"action"`
	Target string         `json:"target"`
	Result string         `json:"result"`
	Source string         `json:"source"`
	Detail map[string]any `json:"detail"`
}
type SourceStatus struct {
	Source    string `json:"source"`
	Available bool   `json:"available"`
	Capped    bool   `json:"capped"`
	Skipped   int    `json:"skipped"`
}
type Result struct {
	Items     []Item         `json:"items"`
	Sources   []SourceStatus `json:"sources"`
	From      time.Time      `json:"from"`
	To        time.Time      `json:"to"`
	Truncated bool           `json:"truncated"`
}
type Options struct {
	SecurityPath, AnsiblePath                                          string
	ReleasePath, VolumePath, NotificationPath, BackupPath, PreviewPath string
	Runs                                                               []json.RawMessage
}
type Filter struct {
	From, To    time.Time
	Sources     map[string]bool
	Who, Target string
	Limit       int
}

// Read normalizes the established record shapes. Mapping is deliberately
// closed here: no free-form reason, inputs, or variable values enter the timeline.
func Read(o Options, f Filter) Result {
	out := Result{Items: []Item{}, From: f.From.UTC(), To: f.To.UTC()}
	for _, src := range []struct{ name, path string }{
		{"security", o.SecurityPath}, {"ansible", o.AnsiblePath},
		{"releases", o.ReleasePath}, {"backup-volumes", o.VolumePath},
		{"notifications", o.NotificationPath}, {"backups", o.BackupPath},
		{"previews", o.PreviewPath},
	} {
		status := SourceStatus{Source: src.name}
		data, err := os.ReadFile(src.path)
		if err == nil {
			status.Available = true
			if int64(len(data)) > MaxFileBytes {
				data = data[len(data)-int(MaxFileBytes):]
				status.Capped = true
			}
			scanLines(data, func(line []byte) {
				item, ok := normalize(src.name, line)
				if !ok {
					status.Skipped++
					return
				}
				out.Items = append(out.Items, item)
			})
		}
		out.Sources = append(out.Sources, status)
	}
	rs := SourceStatus{Source: "runs", Available: o.Runs != nil}
	for _, raw := range o.Runs {
		item, ok := normalize("runs", raw)
		if !ok {
			rs.Skipped++
			continue
		}
		out.Items = append(out.Items, item)
	}
	out.Sources = append(out.Sources, rs)
	filtered := out.Items[:0]
	for _, i := range out.Items {
		if i.Time.Before(f.From) || i.Time.After(f.To) || (len(f.Sources) > 0 && !f.Sources[i.Source]) || !contains(i.Who, f.Who) || !contains(i.Target, f.Target) {
			continue
		}
		filtered = append(filtered, i)
	}
	out.Items = filtered
	sort.SliceStable(out.Items, func(i, j int) bool { return out.Items[i].Time.After(out.Items[j].Time) })
	if f.Limit > 0 && len(out.Items) > f.Limit {
		out.Items = out.Items[:f.Limit]
		out.Truncated = true
	}
	return out
}
func scanLines(b []byte, fn func([]byte)) {
	s := bufio.NewScanner(bytes.NewReader(b))
	s.Buffer(make([]byte, 4096), int(MaxFileBytes+1))
	for s.Scan() {
		fn(append([]byte(nil), s.Bytes()...))
	}
}
func normalize(source string, b []byte) (Item, bool) {
	var m map[string]any
	if json.Unmarshal(b, &m) != nil {
		return Item{}, false
	}
	get := func(k string) string { v, _ := m[k].(string); return v }
	parse := func(k string) time.Time { s := get(k); t, _ := time.Parse(time.RFC3339Nano, s); return t.UTC() }
	var i Item
	switch source {
	case "security":
		i = Item{Time: parse("time"), Who: get("by"), Action: "security lever changed", Target: get("lever"), Result: "disabled", Source: source, Detail: map[string]any{}}
		i.Detail["enabled"] = m["enabled"]
		if v := get("via"); v != "" {
			i.Detail["via"] = v
		}
		if v, ok := m["until"]; ok {
			i.Detail["expiry"] = v
		}
		if m["enabled"] == true {
			i.Result = "enabled"
		}
	case "ansible":
		i = Item{Time: parse("time"), Who: get("by"), Action: "Ansible " + get("event"), Target: get("playbook"), Result: get("status"), Source: source, Detail: map[string]any{"id": get("id"), "limit": m["limit"], "check": m["check"], "varKeys": keys(m["vars"])}}
		if i.Result == "" {
			if get("event") == "start" {
				i.Result = "started"
			} else {
				i.Result = "finished"
			}
		}
		if m["exitCode"] != nil {
			i.Detail["exitCode"] = m["exitCode"]
		}
	case "runs":
		i = Item{Time: parse("at"), Who: get("startedBy"), Action: get("kind"), Target: get("procedure"), Result: first(get("state"), get("outcome"), get("code")), Source: source, Detail: map[string]any{"runId": get("runId")}}
		if v := get("step"); v != "" {
			i.Detail["step"] = v
		}
		if v := get("kind"); v == "run.started" || v == "run.resumed" {
			i.Who = get("startedBy")
		}
	case "releases":
		i = Item{Time: parse("time"), Who: get("by"), Action: get("event"), Target: first(get("version"), get("channel")), Result: releaseResult(get("event")), Source: source, Detail: map[string]any{}}
	case "backup-volumes":
		i = Item{Time: parse("time"), Who: get("by"), Action: get("action"), Target: get("volume"), Result: get("mode"), Source: source, Detail: map[string]any{}}
	case "notifications":
		// Destination can contain an Apprise URL, so only retain the setting name.
		i = Item{Time: parse("time"), Who: get("by"), Action: get("action"), Target: get("setting"), Result: "recorded", Source: source, Detail: map[string]any{}}
	case "backups":
		// Backup audit payloads contain mutable settings and storage coordinates;
		// keep only the operation name rather than any supplied values.
		i = Item{Time: parse("time"), Who: get("by"), Action: get("action"), Target: first(get("tier"), get("setting")), Result: "recorded", Source: source, Detail: map[string]any{}}
	case "previews":
		// The files field contains full rendered file contents.
		i = Item{Time: parse("time"), Who: get("by"), Action: get("action"), Target: get("app"), Result: "recorded", Source: source, Detail: map[string]any{}}
	default:
		return Item{}, false
	}
	if i.Time.IsZero() {
		return Item{}, false
	}
	return i, true
}
func releaseResult(event string) string {
	switch event {
	case "release_proposal_created":
		return "created"
	case "release_proposal_failed":
		return "failed"
	case "release_proposal_requested":
		return "requested"
	case "update_settings_changed":
		return "changed"
	default:
		return "recorded"
	}
}
func keys(v any) []string {
	m, _ := v.(map[string]any)
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
func first(s ...string) string {
	for _, v := range s {
		if v != "" {
			return v
		}
	}
	return ""
}
func contains(s, sub string) bool {
	return sub == "" || strings.Contains(strings.ToLower(s), strings.ToLower(sub))
}

// CSV returns a spreadsheet-safe export with a stable header.
func CSV(items []Item) []byte {
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	_ = w.Write([]string{"time", "who", "action", "target", "result", "source", "detail"})
	for _, i := range items {
		d, _ := json.Marshal(i.Detail)
		row := []string{i.Time.UTC().Format(time.RFC3339Nano), i.Who, i.Action, i.Target, i.Result, i.Source, string(d)}
		for n, s := range row {
			if len(s) > 0 && strings.ContainsRune("=+-@", rune(s[0])) {
				row[n] = "'" + s
			}
		}
		_ = w.Write(row)
	}
	w.Flush()
	return b.Bytes()
}

// CSVExport keeps the established event columns intact, then appends a
// comment-free coverage section after a blank line for spreadsheet readers.
func CSVExport(result Result) []byte {
	b := bytes.NewBuffer(CSV(result.Items))
	w := csv.NewWriter(b)
	_ = w.Write([]string{})
	_ = w.Write([]string{"coverage", "source", "availability", "file limit", "line limit", "skipped", "selected range"})
	for _, source := range result.Sources {
		availability := "available"
		if !source.Available {
			availability = "unavailable"
		}
		capNote := "not capped"
		if source.Capped {
			capNote = "2 MiB tail used"
		}
		row := []string{"coverage", source.Source, availability, capNote, "2 MiB per line", strconv.Itoa(source.Skipped), result.From.UTC().Format(time.RFC3339) + " to " + result.To.UTC().Format(time.RFC3339)}
		for n, value := range row {
			if n > 0 && len(value) > 0 && strings.ContainsRune("=+-@", rune(value[0])) {
				row[n] = "'" + value
			}
		}
		_ = w.Write(row)
	}
	if result.Truncated {
		_ = w.Write([]string{"coverage", "all sources", "limited", "result limit reached", "2 MiB per line", "0", result.From.UTC().Format(time.RFC3339) + " to " + result.To.UTC().Format(time.RFC3339)})
	}
	w.Flush()
	return b.Bytes()
}
