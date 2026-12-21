package backups

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"time"
)

// SyncSettings is how often every synced volume is copied and how many copies are kept. One
// setting for all of them: a volume on sync is "the continuous tier", and a different rhythm
// per volume is not something the page offers.
//
// SOURCE OF TRUTH. Each volume's ReplicationSource is a file in the cluster repository
// (pods/volsync/sync/<namespace>-<claim>/replication-source.yaml). Changing the settings is a
// pull request that rewrites those files; the agent reads the active settings back from the
// cluster's ReplicationSources, so the page shows what is merged, not what is proposed.
type SyncSettings struct {
	// IntervalMinutes is one of syncIntervals.
	IntervalMinutes int `json:"intervalMinutes"`
	// Hourly, Daily and Weekly are how many copies of each kind restic keeps.
	Hourly int `json:"hourly"`
	Daily  int `json:"daily"`
	Weekly int `json:"weekly"`
}

// syncIntervals are the copy intervals offered, each with the cron time that means it.
// Only these, so a cron time read back from the cluster maps to exactly one interval.
var syncIntervals = map[int]string{
	5:    "*/5 * * * *",
	15:   "*/15 * * * *",
	30:   "*/30 * * * *",
	60:   "0 * * * *",
	360:  "0 */6 * * *",
	1440: "0 3 * * *",
}

// DefaultSyncSettings is what a volume gets when nothing else has been chosen.
func DefaultSyncSettings() SyncSettings {
	return SyncSettings{IntervalMinutes: 15, Hourly: 6, Daily: 7, Weekly: 4}
}

func (s SyncSettings) check() error {
	if _, ok := syncIntervals[s.IntervalMinutes]; !ok {
		return errors.New("choose one of the listed copy intervals")
	}
	for _, kept := range []int{s.Hourly, s.Daily, s.Weekly} {
		if kept < 0 || kept > 60 {
			return errors.New("each number of copies to keep must be from 0 to 60")
		}
	}
	if s.Hourly+s.Daily+s.Weekly == 0 {
		return errors.New("keep at least one copy")
	}
	return nil
}

// parseSyncSettings reads the settings back from `kubectl get replicationsources -A -o json`.
// The first ReplicationSource with a recognised schedule wins (they are all written together);
// nil means there is none or its schedule is not one this page offers.
func parseSyncSettings(data []byte) *SyncSettings {
	var list struct {
		Items []struct {
			Spec struct {
				Trigger struct {
					Schedule string `json:"schedule"`
				} `json:"trigger"`
				Restic struct {
					Retain struct {
						Hourly int `json:"hourly"`
						Daily  int `json:"daily"`
						Weekly int `json:"weekly"`
					} `json:"retain"`
				} `json:"restic"`
			} `json:"spec"`
		} `json:"items"`
	}
	if json.Unmarshal(data, &list) != nil {
		return nil
	}
	for _, item := range list.Items {
		for minutes, cron := range syncIntervals {
			if cron == item.Spec.Trigger.Schedule {
				retain := item.Spec.Restic.Retain
				return &SyncSettings{IntervalMinutes: minutes, Hourly: retain.Hourly, Daily: retain.Daily, Weekly: retain.Weekly}
			}
		}
	}
	return nil
}

// SyncSettingsAPI serves PUT /api/v1/backups/sync-settings.
type SyncSettingsAPI struct {
	Get         Getter
	Propose     Proposer
	Audit       func(entry any) error
	RequireUser func(http.Handler) http.Handler
	Who         func(*http.Request) string
}

// Register adds the route behind the sign-in guard.
func (a *SyncSettingsAPI) Register(mux *http.ServeMux) {
	var handler http.Handler = http.HandlerFunc(a.serve)
	if a.RequireUser != nil {
		handler = a.RequireUser(handler)
	}
	mux.Handle("PUT /api/v1/backups/sync-settings", handler)
}

func (a *SyncSettingsAPI) serve(w http.ResponseWriter, r *http.Request) {
	var settings SyncSettings
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&settings); err != nil {
		reply(w, http.StatusBadRequest, map[string]any{"error": "unreadable request"})
		return
	}
	if err := settings.check(); err != nil {
		reply(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	state, err := Collect(r.Context(), a.Get, time.Now())
	if err != nil {
		reply(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	var files map[string]string
	var claims []string
	for _, volume := range state.Volumes {
		// Only a volume whose copy is really running has its file in the repository to replace.
		if volume.Sync && volume.Mode != "both" && dns1123.MatchString(volume.Namespace) && dns1123.MatchString(volume.Claim) {
			if files == nil {
				files = map[string]string{}
			}
			files[directory(volume.Namespace, volume.Claim)+"/replication-source.yaml"] = replicationSource(volume.Claim, settings)
			claims = append(claims, volume.Namespace+"/"+volume.Claim)
		}
	}
	if len(files) == 0 {
		reply(w, http.StatusConflict, map[string]any{"error": "No volume is on sync yet, so there is nothing to change. Put a volume on sync first and merge its pull request."})
		return
	}
	sort.Strings(claims)
	if a.Audit == nil || a.Propose == nil {
		reply(w, http.StatusServiceUnavailable, map[string]any{"error": "Changes are refused because there is no record to write them to."})
		return
	}
	who := ""
	if a.Who != nil {
		who = a.Who(r)
	}
	if err := a.Audit(map[string]any{"time": time.Now().UTC(), "action": "sync-settings", "settings": settings, "volumes": claims, "by": who}); err != nil {
		reply(w, http.StatusServiceUnavailable, map[string]any{"error": "Changes are refused because the record cannot be written."})
		return
	}
	body := fmt.Sprintf("Copies every synced volume every %d minutes and keeps %d hourly, %d daily and %d weekly copies.\n\nVolumes: %v. Each picks the change up when this is merged.\n", settings.IntervalMinutes, settings.Hourly, settings.Daily, settings.Weekly, claims)
	proposal, _, err := a.Propose(r.Context(), Changes{Prefix: "adaetum/sync-settings", Title: "Change the sync settings", Body: body, Update: files})
	if err != nil {
		reply(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	reply(w, http.StatusOK, map[string]string{"proposalUrl": proposal})
}
