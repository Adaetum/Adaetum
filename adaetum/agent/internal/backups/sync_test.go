package backups

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func syncChanger(vault *fakeVault, got *Changes) *SyncChanger {
	return &SyncChanger{Vault: vault, Propose: func(_ context.Context, changes Changes) (string, string, error) {
		*got = changes
		return "https://pr", "b", nil
	}}
}

func TestSyncProposesEverythingTheFirstTimeAndUsesTheStoredProvider(t *testing.T) {
	for provider, want := range map[string]string{"s3": "AWS_ACCESS_KEY_ID", "azure": "AZURE_ACCOUNT_KEY"} {
		vault := newVault()
		vault.data[SyncVaultPath] = map[string]any{"PROVIDER": provider, "AWS_REGION": "auto"}
		var got Changes
		if _, err := syncChanger(vault, &got).Change(context.Background(), SyncChange{Namespace: "media", Claim: "library", Enable: true, FirstUse: true}); err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{"pods/volsync/volsync.app.yaml", "pods/volsync/media-library.app.yaml", "pods/volsync/sync/media-library/replication-source.yaml", "pods/volsync/sync/media-library/restic-secret.yaml"} {
			if got.Create[path] == "" {
				t.Errorf("%s: missing %s", provider, path)
			}
		}
		secret := got.Create["pods/volsync/sync/media-library/restic-secret.yaml"]
		if !strings.Contains(secret, want) || !strings.Contains(secret, "volsync/media/library") || strings.Contains(secret, "RESTIC_PASSWORD: \"s") {
			t.Errorf("%s: %s", provider, secret)
		}
	}
}

func TestSyncNeedsItsStorageChosenFirst(t *testing.T) {
	var got Changes
	if _, err := syncChanger(newVault(), &got).Change(context.Background(), SyncChange{Namespace: "media", Claim: "library", Enable: true}); err != ErrSyncStorage || got.Prefix != "" {
		t.Fatalf("got %v", err)
	}
}

func TestLeavingSyncRemovesFilesAndTheOperatorWhenLast(t *testing.T) {
	var got Changes
	if _, err := syncChanger(newVault(), &got).Change(context.Background(), SyncChange{Namespace: "media", Claim: "library", LastUse: true}); err != nil {
		t.Fatal(err)
	}
	if len(got.Remove) != 5 {
		t.Errorf("removed %v", got.Remove)
	}
}

func TestAVolumeOnBothModesIsReadAsBothUntilTheCopyExists(t *testing.T) {
	c := library(map[string]string{dailyLabel: "enabled"})
	c.noSync, c.synced = false, map[string]bool{"media/library": true}
	state, err := Collect(context.Background(), c.get, mustTime("2026-11-17T00:10:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	if v := state.Volumes[0]; v.Mode != "both" || v.State != "protected" || v.Schedule != "daily" {
		t.Errorf("%+v", v)
	}
	c.noSync, c.synced = true, nil
	state, _ = Collect(context.Background(), c.get, mustTime("2026-11-17T00:10:00Z"))
	if state.Volumes[0].Mode != "scheduled" || state.SyncInstalled {
		t.Errorf("%+v", state.Volumes[0])
	}
}

func TestSyncSettingsAreWrittenAndReadBack(t *testing.T) {
	settings := SyncSettings{IntervalMinutes: 60, Hourly: 2, Daily: 3, Weekly: 1}
	file := replicationSource("library", settings)
	for _, want := range []string{"sourcePVC: library", `schedule: "0 * * * *"`, "retain: {hourly: 2, daily: 3, weekly: 1}"} {
		if !strings.Contains(file, want) {
			t.Errorf("missing %q in %s", want, file)
		}
	}
	// What the cluster reports for that file maps back to the same settings.
	data := `{"items":[{"spec":{"trigger":{"schedule":"0 * * * *"},"restic":{"retain":{"hourly":2,"daily":3,"weekly":1}}}}]}`
	if got := parseSyncSettings([]byte(data)); got == nil || *got != settings {
		t.Errorf("read back %v", got)
	}
	if parseSyncSettings([]byte(`{"items":[{"spec":{"trigger":{"schedule":"7 7 * * *"}}}]}`)) != nil {
		t.Error("an unlisted schedule was read as settings")
	}
	for name, bad := range map[string]SyncSettings{"interval": {IntervalMinutes: 7, Daily: 1}, "none kept": {IntervalMinutes: 15}, "too many": {IntervalMinutes: 15, Daily: 99}} {
		if bad.check() == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	// A new volume starts with the settings in use, or the defaults when none are.
	var got Changes
	if _, err := syncChanger(func() *fakeVault { v := newVault(); v.data[SyncVaultPath] = map[string]any{"PROVIDER": "s3"}; return v }(), &got).Change(context.Background(), SyncChange{Namespace: "media", Claim: "library", Enable: true, Settings: settings}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.Create["pods/volsync/sync/media-library/replication-source.yaml"], "hourly: 2") {
		t.Error("a new volume did not start with the settings in use")
	}
	if !strings.Contains(replicationSource("x", settingsOrDefault(SyncSettings{})), "*/15 * * * *") {
		t.Error("the defaults were not used")
	}
}

func TestSyncSettingsAreProposedForEverySyncedVolumeAfterTheRecord(t *testing.T) {
	put := func(c cluster, body string) (*httptest.ResponseRecorder, []string, Changes) {
		var order []string
		var got Changes
		api := &SyncSettingsAPI{Get: c.get,
			Audit: func(any) error { order = append(order, "audit"); return nil },
			Propose: func(_ context.Context, changes Changes) (string, string, error) {
				order = append(order, "propose")
				got = changes
				return "https://pr", "b", nil
			}}
		mux := http.NewServeMux()
		api.Register(mux)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/v1/backups/sync-settings", strings.NewReader(body)))
		return rec, order, got
	}
	synced := library(nil)
	synced.noSync, synced.synced = false, map[string]bool{"media/library": true}
	rec, order, got := put(synced, `{"intervalMinutes":30,"hourly":1,"daily":2,"weekly":3}`)
	if rec.Code != http.StatusOK || len(order) != 2 || order[0] != "audit" || !strings.Contains(got.Update["pods/volsync/sync/media-library/replication-source.yaml"], "weekly: 3") {
		t.Fatalf("code %d order %v changes %+v", rec.Code, order, got)
	}
	if rec, order, _ := put(synced, `{"intervalMinutes":7,"daily":2}`); rec.Code != http.StatusBadRequest || len(order) != 0 {
		t.Errorf("a bad interval: code %d order %v", rec.Code, order)
	}
	if rec, order, _ := put(library(nil), `{"intervalMinutes":30,"daily":2}`); rec.Code != http.StatusConflict || len(order) != 0 {
		t.Errorf("no synced volume: code %d order %v", rec.Code, order)
	}
}

func TestALongerSyncIntervalWidensWhenASyncIsCalledBehind(t *testing.T) {
	if syncStaleAfter(nil) != SyncStaleAfter || syncStaleAfter(&SyncSettings{IntervalMinutes: 15}) != SyncStaleAfter {
		t.Error("the default interval changed the threshold")
	}
	if got := syncStaleAfter(&SyncSettings{IntervalMinutes: 1440}); got != 72*time.Hour {
		t.Errorf("a daily copy is behind after %v", got)
	}
}

func TestRemovingStorageNeedsItUnusedRecordsFirstAndOnlySoftDeletes(t *testing.T) {
	remove := func(c cluster, vault *fakeVault, tier, defaultMode string) (int, []string, Changes) {
		var order []string
		var got Changes
		api := &RemoveAPI{Get: c.get, Vault: vault, DefaultMode: func() string { return defaultMode },
			Audit: func(any) error { order = append(order, "audit"); return nil },
			Propose: func(_ context.Context, changes Changes) (string, string, error) {
				order = append(order, "propose")
				got = changes
				return "https://pr", "b", nil
			}}
		mux := http.NewServeMux()
		api.Register(mux)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/v1/backups/storage/"+tier, nil))
		return rec.Code, order, got
	}
	stored := func() *fakeVault {
		v := newVault()
		v.data[SyncVaultPath] = map[string]any{"PROVIDER": "s3", "BUCKET": "b"}
		v.data[VaultPath] = map[string]any{"PROVIDER": "s3", "BUCKET": "b"}
		return v
	}
	// Sync with a volume still on it: refused, and nothing recorded or removed.
	synced := library(nil)
	synced.noSync, synced.synced = false, map[string]bool{"media/library": true}
	vault := stored()
	if code, order, _ := remove(synced, vault, TierSync, "off"); code != http.StatusConflict || len(order) != 0 || len(vault.deleted) != 0 {
		t.Errorf("sync in use: code %d order %v deleted %v", code, order, vault.deleted)
	}
	// Sync with nothing on it: recorded, then the secret is soft-deleted.
	unused := library(nil)
	unused.noSync = true
	vault = stored()
	if code, order, _ := remove(unused, vault, TierSync, "off"); code != http.StatusOK || len(order) != 1 || len(vault.deleted) != 1 || vault.deleted[0] != SyncVaultPath {
		t.Errorf("sync unused: code %d order %v deleted %v", code, order, vault.deleted)
	}
	// A default rule that would use a schedule blocks scheduled removal.
	vault = stored()
	if code, _, _ := remove(unused, vault, TierScheduled, "schedule:daily"); code != http.StatusConflict || len(vault.deleted) != 0 {
		t.Errorf("default rule: code %d deleted %v", code, vault.deleted)
	}
	// Nothing stored: nothing to remove.
	if code, _, _ := remove(unused, newVault(), TierSync, "off"); code != http.StatusNotFound {
		t.Errorf("not stored: code %d", code)
	}
	if code, _, _ := remove(unused, stored(), "other", "off"); code != http.StatusBadRequest {
		t.Errorf("bad tier: code %d", code)
	}
	// The change that turns scheduled backups off keeps the BackupTarget (Longhorn made it) and
	// removes what the turn-on change created.
	changes := scheduledRemovalChanges()
	on, _ := scheduledChanges(map[string]any{"PROVIDER": "s3", "BUCKET": "b", "AWS_REGION": "x"})
	for _, path := range changes.Remove {
		if _, ok := on.Create[path]; !ok {
			t.Errorf("%s was never created by turning backups on", path)
		}
	}
	if _, ok := changes.Update["pods/longhorn-system/backups/backup-target.yaml"]; !ok || !strings.Contains(changes.Update["pods/longhorn-system/backups/backup-target.yaml"], `backupTargetURL: ""`) {
		t.Error("the target must be returned to empty, not deleted")
	}
}
