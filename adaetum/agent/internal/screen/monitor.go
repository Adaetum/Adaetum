package screen

import (
	"slices"
	"strings"
	"time"

	"github.com/Adaetum/Adaetum/agent/internal/inspect"
)

type tab struct {
	Label, Link string
	Active      bool
}

// The first is the one the display goes back to when nobody has touched it for a while.
var tabs = []tab{{Label: "Overview", Link: "/"}, {Label: "Apps", Link: "/?tab=apps"}, {Label: "Storage", Link: "/?tab=storage"}}

// monitorView is what is running and what needs attention.
type monitorView struct {
	Tabs     []tab
	Overview *overview
	Apps     *[]card
	Storage  []section
}

type overview struct {
	// Tone is red, amber, green or gray.
	Tone, Verdict, Facts string
	Items                []item
	ServersTitle         string
	Servers              []server
	NoMetrics            bool
}

type server struct {
	Name, Tone, Status string
	Meters             []meter
}

type meter struct {
	Label, Detail, Tone string
	Percent             int
}

type section struct {
	Title  string
	Meters []meter
	Stored []stored
}

type stored struct{ Name, Tone, Status, Text string }

// monitor makes the view. load is how busy the machine called hostname, this one, is right now.
func monitor(report inspect.Report, load *inspect.Load, hostname, chosen string, now time.Time) *monitorView {
	view := &monitorView{Tabs: slices.Clone(tabs)}
	active := 0
	for i, t := range tabs {
		if strings.HasSuffix(t.Link, "tab="+chosen) {
			active = i
		}
	}
	view.Tabs[active].Active = true
	switch tabs[active].Label {
	case "Apps":
		cards := appCards(report.RKE2)
		view.Apps = &cards
	case "Storage":
		view.Storage = storage(report)
	default:
		view.Overview = summary(report, load, hostname, now)
	}
	return view
}

func summary(report inspect.Report, load *inspect.Load, hostname string, now time.Time) *overview {
	nodes := report.RKE2.Nodes
	view := &overview{Items: attention(report), ServersTitle: "Servers"}
	switch {
	case len(view.Items) == 1:
		view.Verdict = "1 thing needs attention"
	case len(view.Items) > 1:
		view.Verdict = count(len(view.Items)) + " things need attention"
	case len(nodes) > 0:
		view.Tone, view.Verdict = "green", "Everything is working"
	default:
		// A server that cannot see the cluster must not say the cluster is fine.
		view.Tone, view.Verdict = "gray", "The cluster can't be seen from here"
	}
	if len(view.Items) > 0 {
		view.Tone = "amber"
		if view.Items[0].Critical { // the worst comes first
			view.Tone = "red"
		}
	}

	apps, working, ready := appCards(report.RKE2), 0, 0
	for _, a := range apps {
		if a.Healthy {
			working++
		}
	}
	for _, node := range nodes {
		if node.Ready {
			ready++
		}
		shown := serverOf(node)
		if load != nil && node.Name == hostname {
			shown.Meters = loadMeters(*load)
		}
		view.Servers = append(view.Servers, shown)
	}
	var facts []string
	if len(apps) > 0 {
		facts = append(facts, count(working)+" of "+plural(len(apps), "app")+" working")
	}
	if len(nodes) > 0 {
		facts = append(facts, count(ready)+" of "+plural(len(nodes), "server")+" ready")
	}
	// In minutes, not seconds: a page that never says the same twice would be drawn all day.
	checked := "checked just now"
	if age := now.Sub(report.CollectedAt); age >= time.Minute {
		checked = "checked " + duration(age) + " ago"
	}
	view.Facts = strings.Join(append(facts, checked), " · ")

	if len(nodes) == 0 {
		view.ServersTitle = "This server"
		if load != nil {
			view.Servers = []server{{Name: hostname, Meters: loadMeters(*load)}}
		} else if m := report.Metrics; m != nil {
			view.Servers = []server{{Name: report.Host.Hostname, Meters: []meter{
				usage("Processor", m.Load5, float64(m.CPUCount), false),
				usage("Memory", float64(m.MemTotal)-float64(m.MemAvailable), float64(m.MemTotal), true),
			}}}
		} else {
			view.NoMetrics = true
		}
	}
	return view
}

func loadMeters(load inspect.Load) []meter {
	return []meter{usage("Processor", load.Processor, 1, false), usage("Memory", float64(load.MemoryUsed), float64(load.MemTotal), true)}
}

func serverOf(node inspect.Node) server {
	out := server{Name: node.Name, Tone: "green", Status: "Ready"}
	switch {
	case !node.Ready:
		out.Tone, out.Status = "red", "Not ready"
	case len(node.Pressure) > 0:
		out.Tone, out.Status = "red", "Low on resources"
	case node.Cordoned:
		out.Tone, out.Status = "amber", "Set aside"
	}
	if node.HasUsage && node.AllocatableCPUMillis > 0 {
		out.Meters = append(out.Meters, usage("Processor", float64(node.UsageCPUMillis), float64(node.AllocatableCPUMillis), false))
	}
	if node.HasUsage && node.AllocatableMemoryBytes > 0 {
		out.Meters = append(out.Meters, usage("Memory", float64(node.UsageMemoryBytes), float64(node.AllocatableMemoryBytes), true))
	}
	return out
}

func storage(report inspect.Report) []section {
	var shared, own, apps section
	shared.Title, own.Title, apps.Title = "Cluster storage", "This server's disks", "App data"
	if capacity := report.RKE2.StorageCapacity; capacity != nil {
		for _, disk := range capacity.Disks {
			shared.Meters = append(shared.Meters, usage(disk.Node, float64(disk.MaxBytes)-float64(disk.AvailableBytes), float64(disk.MaxBytes), true))
		}
	}
	if report.Metrics != nil {
		for _, disk := range report.Metrics.Disks {
			own.Meters = append(own.Meters, usage(disk.Mount, float64(disk.Used), float64(disk.Total), true))
		}
	}
	volumes := slices.Clone(report.RKE2.Volumes)
	slices.SortStableFunc(volumes, func(a, b inspect.Volume) int {
		_, _, worseA := volumeStatus(a)
		_, _, worseB := volumeStatus(b)
		if worseA != worseB {
			return worseB - worseA
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	for _, volume := range volumes {
		status, tone, _ := volumeStatus(volume)
		apps.Stored = append(apps.Stored, stored{Name: volume.Name, Tone: tone, Status: status, Text: joined(" · ", volume.Namespace, volume.Capacity)})
	}
	var out []section
	for _, s := range []section{shared, own, apps} {
		if len(s.Meters)+len(s.Stored) > 0 {
			out = append(out, s)
		}
	}
	return out
}

// volumeStatus puts Kubernetes' and Longhorn's states in a few words; a higher rank is worse.
// An "unknown" robustness means no pod has the volume attached, which is normal.
func volumeStatus(volume inspect.Volume) (label, tone string, rank int) {
	switch {
	case volume.Phase == "Lost":
		return "Lost", "red", 4
	case volume.Phase != "Bound":
		return "Waiting for storage", "amber", 2
	}
	switch volume.Robustness {
	case "faulted":
		return "Failed", "red", 4
	case "degraded":
		return "Degraded", "amber", 3
	case "healthy":
		return "Healthy", "green", 0
	case "unknown":
		return "Idle", "gray", 0
	}
	return "Ready", "green", 0
}
