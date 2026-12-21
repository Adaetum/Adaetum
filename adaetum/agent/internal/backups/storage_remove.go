package backups

import (
	"errors"
	"net/http"
	"time"
)

// Removing a tier's storage. The agent can create storage credentials but never overwrite them,
// so "change storage" is "remove it, then choose again" (the same page does both).
//
// WHAT REMOVAL IS, AND IS NOT.
//   - It only ever happens when nothing uses the storage: no volume on a schedule or on sync, and
//     no default rule that would put a new volume on one. Otherwise a volume would silently stop
//     being protected.
//   - The OpenBao secret is SOFT-deleted: the data stays there and an operator can restore it
//     (bao kv undelete). The agent's policy cannot destroy it. For sync that matters: the secret
//     holds the restic password, and without it the copies already in the bucket cannot be read.
//   - Nothing is deleted at the provider. The bucket and every copy in it stay where they are.
//   - Scheduled backups take two steps, because the Longhorn target is declared in the repository:
//     first a pull request returns the target to Longhorn's unconfigured default and removes the
//     schedules (merge it); once the cluster no longer has a target, a second request removes the
//     credentials. Removing them first would leave a declared target that cannot sign in.

// RemoveAPI serves DELETE /api/v1/backups/storage/{tier}.
type RemoveAPI struct {
	Get     Getter
	Vault   Vault
	Propose Proposer
	// DefaultMode returns the default rule's mode ("off" or "schedule:<name>").
	DefaultMode func() string
	Audit       func(entry any) error
	RequireUser func(http.Handler) http.Handler
	Who         func(*http.Request) string
}

// Register adds the route behind the sign-in guard.
func (a *RemoveAPI) Register(mux *http.ServeMux) {
	var handler http.Handler = http.HandlerFunc(a.serve)
	if a.RequireUser != nil {
		handler = a.RequireUser(handler)
	}
	mux.Handle("DELETE /api/v1/backups/storage/{tier}", handler)
}

// scheduledRemovalChanges returns the target to Longhorn's unconfigured default and removes the
// schedules and the credentials' External Secret. The Application stays so the BackupTarget
// Longhorn itself created is not pruned.
func scheduledRemovalChanges() Changes {
	return Changes{
		Prefix: "adaetum/backups-off",
		Title:  "Turn off scheduled backups",
		Body: "Removes the backup target and the schedules, so Longhorn stops backing up.\n\n" +
			"- Copies already in the bucket are not touched, and nothing is deleted at the provider.\n" +
			"- After this is merged, remove the storage again on the Backups page to forget the credentials in OpenBao.\n",
		Update: map[string]string{
			"pods/longhorn-system/backups/backup-target.yaml": "apiVersion: longhorn.io/v1beta2\nkind: BackupTarget\nmetadata:\n  name: default\n  namespace: longhorn-system\nspec:\n  backupTargetURL: \"\"\n  credentialSecret: \"\"\n  pollInterval: 300s\n",
			"pods/longhorn-system/backups/kustomization.yaml": "resources:\n  - backup-target.yaml\n",
		},
		Remove: []string{"pods/longhorn-system/backups/external-secret.yaml", schedulesFile},
	}
}

func (a *RemoveAPI) serve(w http.ResponseWriter, r *http.Request) {
	tier := r.PathValue("tier")
	if tier != TierScheduled && tier != TierSync {
		reply(w, http.StatusBadRequest, map[string]any{"error": "choose scheduled backups or sync"})
		return
	}
	if a.Get == nil || a.Vault == nil || a.Audit == nil || a.Propose == nil {
		reply(w, http.StatusServiceUnavailable, map[string]any{"error": "Changes are refused because there is no record to write them to."})
		return
	}
	fields, _, found, err := a.Vault.ReadFields(r.Context(), vaultPath(tier))
	if err != nil {
		reply(w, http.StatusBadGateway, map[string]any{"error": "could not check OpenBao: " + err.Error()})
		return
	}
	if !found {
		reply(w, http.StatusNotFound, map[string]any{"error": "No storage is set for this."})
		return
	}
	state, err := Collect(r.Context(), a.Get, time.Now())
	if err != nil {
		reply(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	if reason := inUse(state, tier, a.DefaultMode); reason != "" {
		reply(w, http.StatusConflict, map[string]any{"error": reason})
		return
	}
	// Recorded before anything changes. The record names the bucket, never a key.
	bucket, _ := fields["BUCKET"].(string)
	who := ""
	if a.Who != nil {
		who = a.Who(r)
	}
	step := "removed"
	if tier == TierScheduled && state.Target.Configured {
		step = "merge"
	}
	if err := a.Audit(map[string]any{"time": time.Now().UTC(), "action": "remove-storage", "tier": tier, "bucket": bucket, "step": step, "by": who}); err != nil {
		reply(w, http.StatusServiceUnavailable, map[string]any{"error": "Changes are refused because the record cannot be written."})
		return
	}
	if step == "merge" {
		proposal, _, err := a.Propose(r.Context(), scheduledRemovalChanges())
		if err != nil {
			reply(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
			return
		}
		reply(w, http.StatusOK, map[string]any{"step": step, "proposalUrl": proposal})
		return
	}
	if err := a.Vault.DeleteFields(r.Context(), vaultPath(tier)); err != nil {
		reply(w, http.StatusBadGateway, map[string]any{"error": errors.New("the credentials could not be removed: " + err.Error()).Error()})
		return
	}
	reply(w, http.StatusOK, map[string]any{"step": step})
}

// inUse says why a tier's storage cannot be removed now, or "" when nothing uses it.
func inUse(state State, tier string, defaultMode func() string) string {
	if tier == TierSync {
		for _, volume := range state.Volumes {
			if volume.Sync {
				return "Volumes are still on sync. Move them to another mode first."
			}
		}
		return ""
	}
	for _, volume := range state.Volumes {
		if volume.Schedule != "" {
			return "Volumes are still on a schedule. Move them to another mode first."
		}
	}
	if defaultMode != nil && defaultMode() != "off" {
		return "New volumes are still set to join a schedule. Turn the default rule off first."
	}
	return ""
}
