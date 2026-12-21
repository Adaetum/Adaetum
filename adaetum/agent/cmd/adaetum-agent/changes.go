package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Adaetum/Adaetum/agent/internal/accounts"
	"github.com/Adaetum/Adaetum/agent/internal/auditlog"
	"github.com/Adaetum/Adaetum/agent/internal/changes"
)

type changesDeps struct {
	SecurityPath, AnsiblePath                                          string
	ReleasePath, VolumePath, NotificationPath, BackupPath, PreviewPath string
	Runs                                                               func() ([]json.RawMessage, error)
	Audit                                                              func(any) error
	Now                                                                func() time.Time
	Identity                                                           func(*http.Request) (accounts.Identity, bool)
}

// registerChanges mounts the admins-and-owners-only read of existing change records.
func registerChanges(mux *http.ServeMux, guard func(http.Handler) http.Handler, deps changesDeps) {
	var h http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			http.Error(w, "use GET", http.StatusMethodNotAllowed)
			return
		}
		identity, ok := accounts.FromContext(r.Context())
		if deps.Identity != nil {
			identity, ok = deps.Identity(r)
		}
		if !ok || (!identity.Token && identity.Role != "admin" && identity.Role != "owner") {
			http.Error(w, "only admins and owners can read change history", http.StatusForbidden)
			return
		}
		now := time.Now().UTC()
		if deps.Now != nil {
			now = deps.Now().UTC()
		}
		from, to := now.Add(-24*time.Hour), now
		q := r.URL.Query()
		if s := q.Get("since"); s != "" {
			v, e := time.Parse(time.RFC3339, s)
			if e != nil {
				http.Error(w, "since must be RFC3339", 400)
				return
			}
			from = v.UTC()
		}
		if s := q.Get("until"); s != "" {
			v, e := time.Parse(time.RFC3339, s)
			if e != nil {
				http.Error(w, "until must be RFC3339", 400)
				return
			}
			to = v.UTC()
		}
		if to.Before(from) {
			http.Error(w, "until must not be before since", 400)
			return
		}
		limit := 200
		if s := q.Get("limit"); s != "" {
			v, e := strconv.Atoi(s)
			if e != nil || v < 1 || v > 1000 {
				http.Error(w, "limit must be between 1 and 1000", 400)
				return
			}
			limit = v
		}
		sources := map[string]bool{}
		for _, s := range q["source"] {
			for _, v := range strings.Split(s, ",") {
				v = strings.TrimSpace(v)
				if v != "security" && v != "ansible" && v != "runs" && v != "releases" && v != "backup-volumes" && v != "notifications" && v != "backups" && v != "previews" {
					http.Error(w, "unknown source", 400)
					return
				}
				sources[v] = true
			}
		}
		runs := []json.RawMessage(nil)
		var readErr error
		if deps.Runs != nil {
			runs, readErr = deps.Runs()
		}
		result := "ok"
		if readErr != nil {
			result = "error"
		}
		by := identity.Email
		if identity.Token {
			by = "operator"
		}
		filters := map[string]any{"since": from.Format(time.RFC3339), "until": to.Format(time.RFC3339), "source": q["source"], "who": q.Get("who"), "target": q.Get("target"), "limit": limit}
		audit := deps.Audit
		if audit == nil {
			audit = func(any) error { return fmt.Errorf("change history audit is not configured") }
		}
		if readErr != nil {
			http.Error(w, "run history unavailable", http.StatusServiceUnavailable)
			return
		}
		data := changes.Read(changes.Options{SecurityPath: deps.SecurityPath, AnsiblePath: deps.AnsiblePath, ReleasePath: deps.ReleasePath, VolumePath: deps.VolumePath, NotificationPath: deps.NotificationPath, BackupPath: deps.BackupPath, PreviewPath: deps.PreviewPath, Runs: runs}, changes.Filter{From: from, To: to, Sources: sources, Who: q.Get("who"), Target: q.Get("target"), Limit: limit})
		if err := audit(map[string]any{"time": now.Format(time.RFC3339Nano), "action": "changes-read", "by": by, "filters": filters, "result": result, "count": len(data.Items)}); err != nil {
			http.Error(w, "change history audit unavailable", http.StatusServiceUnavailable)
			return
		}
		if strings.EqualFold(q.Get("format"), "csv") {
			w.Header().Set("Content-Type", "text/csv; charset=utf-8")
			w.Header().Set("Content-Disposition", `attachment; filename="changes.csv"`)
			_, _ = w.Write(changes.CSV(data.Items))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(data)
	})
	if guard != nil {
		h = guardedHandler(guard, h)
	}
	mux.Handle("/api/v1/changes", h)
}
func guardedHandler(guard func(http.Handler) http.Handler, h http.Handler) http.Handler {
	return guard(h)
}

// changesAudit adapts the durable audit log used by the neighboring APIs.
func changesAudit(path string) (func(any) error, func()) {
	log, err := auditlog.Open(path)
	if err != nil {
		return nil, func() {}
	}
	return log.Record, func() { _ = log.Close() }
}
