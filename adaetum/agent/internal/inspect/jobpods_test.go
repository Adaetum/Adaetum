package inspect

import (
	"fmt"
	"testing"
	"time"
)

func TestAJobThatIsStartingOrEndedWellIsNotAProblem(t *testing.T) {
	const (
		starting = `"containerStatuses":[{"name":"c","ready":false,"state":{"waiting":{"reason":"PodInitializing"}}}]`
		ended    = `"containerStatuses":[{"name":"c","ready":false,"state":{"terminated":{"exitCode":0}}}]`
	)
	for name, test := range map[string]struct {
		owner  string
		age    time.Duration
		phase  string
		status string
		want   bool
	}{
		"just created":                  {"Job", time.Second, "Pending", `"containerStatuses":[]`, true},
		"starting":                      {"Job", 3 * time.Second, "Pending", starting, true},
		"ended, phase not yet updated":  {"Job", 10 * time.Second, "Running", ended, true},
		"a long job that has ended":     {"Job", 3 * time.Hour, "Running", ended, true},
		"stuck starting":                {"Job", 10 * time.Minute, "Pending", starting, false},
		"exited with an error":          {"Job", 5 * time.Second, "Running", `"containerStatuses":[{"name":"c","state":{"terminated":{"exitCode":1}}}]`, false},
		"cannot download its image":     {"Job", 5 * time.Second, "Pending", `"containerStatuses":[{"name":"c","state":{"waiting":{"reason":"ImagePullBackOff"}}}]`, false},
		"restarted after a crash":       {"Job", 9 * time.Second, "Running", `"containerStatuses":[{"name":"c","restartCount":1,"state":{}}]`, false},
		"an init step failed":           {"Job", 5 * time.Second, "Pending", `"initContainerStatuses":[{"name":"i","state":{"terminated":{"exitCode":2}}}],` + starting, false},
		"a failed job":                  {"Job", 5 * time.Second, "Failed", ended, false},
		"an app's own pod, not a job's": {"ReplicaSet", 3 * time.Second, "Pending", starting, false},
	} {
		pods, err := parsePods([]byte(fmt.Sprintf(`{"items":[{"metadata":{"name":"p","namespace":"argocd","creationTimestamp":%q,"ownerReferences":[{"kind":%q}]},
			"spec":{"containers":[{"name":"c"}]},"status":{"phase":%q,%s}}]}`, time.Now().Add(-test.age).UTC().Format(time.RFC3339), test.owner, test.phase, test.status)))
		if err != nil {
			t.Fatal(name, err)
		}
		if pods[0].JobUnderway != test.want {
			t.Errorf("%s: JobUnderway = %v, want %v", name, pods[0].JobUnderway, test.want)
		}
	}
}
