package inspect

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestRefreshReadsTheClusterAgainAndKeepsTheLastReportWhole(t *testing.T) {
	answers := map[string]string{
		"/api/v1/nodes": nodesJSON, "/api/v1/pods": podsJSON, "/api/v1/persistentvolumeclaims": pvcsJSON,
		// The API server names the kind of a list once, not at every item.
		"/apis/apps/v1/deployments":  `{"kind":"DeploymentList","items":[{"metadata":{"namespace":"web","name":"shop"},"spec":{"replicas":2},"status":{"readyReplicas":1}}]}`,
		"/apis/apps/v1/statefulsets": `{"kind":"StatefulSetList","items":[]}`,
		"/apis/apps/v1/daemonsets":   `{"kind":"DaemonSetList","items":[{"metadata":{"namespace":"web","name":"log"},"status":{"desiredNumberScheduled":3,"numberReady":3}}]}`,
	}
	i := fakeInspector(func(_ context.Context, name string, args ...string) (string, error) {
		switch name {
		case "nproc":
			return "4\n", nil
		case "df":
			return dfSample, nil
		case "systemctl":
			return "", nil
		}
		path, _, _ := strings.Cut(args[len(args)-1], "?")
		if answer, ok := answers[path]; ok {
			return answer, nil
		}
		return "", errors.New("not found")
	})
	old := []Node{{Name: "cp-1"}}
	last := Report{Host: Host{OSName: "Rocky", FailedUnits: []string{"old.service"}},
		RKE2: RKE2{Version: "v1", Services: map[string]string{"rke2-server": "active"}, Nodes: old}}
	i.Now = func() time.Time { return time.Unix(500, 0) }

	got, err := i.Refresh(context.Background(), last)
	if err != nil {
		t.Fatal(err)
	}
	want := []Workload{{Kind: "Deployment", Namespace: "web", Name: "shop", Desired: 2, Ready: 1}, {Kind: "DaemonSet", Namespace: "web", Name: "log", Desired: 3, Ready: 3}}
	if fmt.Sprint(got.RKE2.Workloads) != fmt.Sprint(want) {
		t.Errorf("workloads %+v", got.RKE2.Workloads)
	}
	if len(got.RKE2.Nodes) != 2 || len(got.RKE2.Pods) == 0 || len(got.RKE2.Volumes) == 0 || len(got.Host.FailedUnits) != 0 ||
		got.Metrics == nil || got.Host.OSName != "Rocky" || got.RKE2.Version != "v1" || !got.CollectedAt.Equal(time.Unix(500, 0)) {
		t.Errorf("refreshed %+v", got)
	}

	delete(answers, "/api/v1/pods")
	if got, err = i.Refresh(context.Background(), last); err == nil || !reflect.DeepEqual(got, last) || !reflect.DeepEqual(old, []Node{{Name: "cp-1"}}) {
		t.Errorf("one failed answer gave %+v, %v; want the last report untouched", got, err)
	}

	// A machine without the control plane has no cluster to ask, which is not a failure.
	answers, last.RKE2 = nil, RKE2{}
	if got, err = i.Refresh(context.Background(), last); err != nil || got.Metrics == nil {
		t.Errorf("%+v, %v", got, err)
	}
}

func TestLoadIsTheShareInUseOverTheLastSeconds(t *testing.T) {
	now, stat := time.Unix(0, 0), ""
	meter := &LoadMeter{Now: func() time.Time { return now }, ReadFile: func(path string) ([]byte, error) {
		if path == "/proc/meminfo" {
			return []byte("MemTotal: 1000 kB\nMemAvailable: 250 kB\n"), nil
		}
		return []byte(stat), nil
	}}
	busy, idle := 0, 0
	second := func(used int) (Load, bool) {
		now = now.Add(time.Second)
		busy, idle = busy+used, idle+100-used
		// Waiting for a disk is not work, and guest time is already part of user.
		stat = fmt.Sprintf("cpu  %d 0 0 %d 7 0 0 0 999 0\ncpu0 1 2 3\n", busy, idle)
		return meter.Read()
	}
	if _, ok := second(50); ok {
		t.Error("one reading cannot tell a share")
	}
	for range 20 {
		second(0)
	}
	var got Load
	for range 5 {
		got, _ = second(80)
	}
	if got.Processor != 0.8 || got.MemoryUsed != 750*1024 || got.MemTotal != 1000*1024 {
		t.Errorf("%+v", got)
	}
	if len(meter.samples) > 6 {
		t.Errorf("%d samples kept", len(meter.samples))
	}
	stat = "nonsense"
	if _, ok := meter.Read(); ok {
		t.Error("read a load from nonsense")
	}
}
