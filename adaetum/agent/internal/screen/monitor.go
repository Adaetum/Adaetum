package screen

import (
	"math"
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
	// Settling, in place of the items, says how long problems are still held back.
	Settling  string
	Servers   []server
	NoMetrics bool
	// Other leads to the same page in the other style, named OtherName. Both are empty when
	// this machine does not tell its parts, and the styles would be the same.
	Other, OtherName string
}

type server struct {
	Name, Tone, Status string
	Meters             []meter
	// Drawn is set when the meters are drawn as the parts themselves.
	Drawn bool
}

type meter struct {
	Label, Detail, Tone string
	Percent             int
	// Amount says what Percent is a share of, below a drawing.
	Amount string
	// Processors or Sticks are the parts this is made of. Without any it is one bar.
	Processors []processor
	Sticks     []stick
}

type processor struct {
	Model string
	// Percent is how busy its cores are together.
	Percent int
	// Cores has an entry for each core, only to be drawn, in so many columns.
	Cores   []struct{}
	Columns int
}

type stick struct{ Label, Type string }

// simple is the style with one bar for the processor and one for memory. The other, which
// shows every core and memory stick, is what the display starts with and goes back to.
const simple = "simple"

type section struct {
	Title  string
	Meters []meter
	Stored []stored
}

type stored struct{ Name, Tone, Status, Text string }

// monitor makes the view. load is how busy the machine called hostname, this one, is right now.
func monitor(report inspect.Report, load *inspect.Load, hostname, chosen, style string, now time.Time) *monitorView {
	view := &monitorView{Tabs: slices.Clone(tabs)}
	active := 0
	for i, t := range tabs {
		if strings.HasSuffix(t.Link, "tab="+chosen) {
			active = i
		}
	}
	view.Tabs[active].Active = true
	if style == simple { // stays while someone looks at the other tabs
		for i := range view.Tabs {
			view.Tabs[i].Link = withStyle(view.Tabs[i].Link)
		}
	}
	switch tabs[active].Label {
	case "Apps":
		cards := appCards(report.RKE2)
		view.Apps = &cards
	case "Storage":
		view.Storage = storage(report)
	default:
		view.Overview = summary(report, load, hostname, style, now)
	}
	return view
}

func summary(report inspect.Report, load *inspect.Load, hostname, style string, now time.Time) *overview {
	nodes := report.RKE2.Nodes
	view := &overview{Items: attention(report)}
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
			shown.Meters, shown.Drawn = loadMeters(*load, style)
		}
		view.Servers = append(view.Servers, shown)
	}
	var facts []string
	if len(apps) > 0 {
		facts = append(facts, count(working)+" of "+plural(len(apps), "app")+" working")
	}
	if len(nodes) > 1 {
		facts = append(facts, count(ready)+" of "+plural(len(nodes), "server")+" ready")
	}
	// Only when it is not live. In minutes, not seconds: a page that never says the same twice
	// would be drawn all day.
	if age := now.Sub(report.CollectedAt); age >= time.Minute {
		facts = append(facts, "checked "+duration(age)+" ago")
	}
	view.Facts = strings.Join(facts, " · ")

	if len(nodes) == 0 {
		if load != nil {
			shown := server{Name: hostname}
			shown.Meters, shown.Drawn = loadMeters(*load, style)
			view.Servers = []server{shown}
		} else if m := report.Metrics; m != nil {
			view.Servers = []server{{Name: report.Host.Hostname, Meters: []meter{
				usage("Processor", m.Load5, float64(m.CPUCount), false),
				usage("Memory", float64(m.MemTotal)-float64(m.MemAvailable), float64(m.MemTotal), true),
			}}}
		} else {
			view.NoMetrics = true
		}
	}
	if load != nil && len(load.Cores)+len(load.Sticks) > 0 {
		view.Other, view.OtherName = withStyle("/"), "Simple view"
		if style == simple {
			view.Other, view.OtherName = "/", "Detailed view"
		}
	}
	return view
}

func withStyle(link string) string {
	if strings.Contains(link, "?") {
		return link + "&style=" + simple
	}
	return link + "?style=" + simple
}

// Alone says that there is one server. The top of the page names it, and how it
// is only needs saying when something is wrong.
func (view *overview) Alone() bool { return len(view.Servers) == 1 }

// settle holds back every problem while the apps start for the first time. The facts below the
// verdict and the other tabs still say how things are.
func (view *overview) settle(left time.Duration) {
	view.Tone, view.Verdict, view.Items = "indigo", "Finishing setup", nil
	view.Settling = count(int((left+time.Minute-1)/time.Minute)) + " min"
}

func loadMeters(load inspect.Load, style string) (meters []meter, drawn bool) {
	busy := usage("Processor", load.Processor, 1, false)
	memory := usage("Memory", float64(load.MemoryUsed), float64(load.MemTotal), true)
	if style == simple || len(load.Cores)+len(load.Sticks) == 0 {
		return []meter{busy, memory}, false
	}
	if cores := len(load.Cores); cores > 0 {
		busy.Amount = plural(cores, "core")
		busy.Processors = processors(load)
	}
	// The machine spreads what it holds over all its sticks and does not tell how much is on
	// which. So each is drawn as full as all together, and only the total is given as a number.
	if len(load.Sticks) > 0 {
		var installed uint64
		for _, s := range load.Sticks {
			installed += s.Bytes
			memory.Sticks = append(memory.Sticks, stick{Label: gigabytes(s.Bytes), Type: s.Type})
		}
		memory.Detail = percent(fraction(float64(load.MemoryUsed), float64(load.MemTotal)))
		memory.Amount = gigabytes(load.MemoryUsed) + " used of " + gigabytes(installed)
	}
	return []meter{busy, memory}, true
}

// processors counts the cores of each processor and adds up how busy they are.
func processors(load inspect.Load) []processor {
	cores, busy := map[int]int{}, map[int]float64{}
	var sockets []int
	for _, c := range load.Cores {
		if cores[c.Socket] == 0 {
			sockets = append(sockets, c.Socket)
		}
		cores[c.Socket]++
		busy[c.Socket] += c.Share
	}
	// A virtual machine often calls every core a processor of its own. That says nothing about
	// the real one, so they are shown together. One processor is as busy as the machine.
	if len(sockets) == len(load.Cores) || len(sockets) == 1 {
		sockets = sockets[:1]
		cores[sockets[0]], busy[sockets[0]] = len(load.Cores), load.Processor*float64(len(load.Cores))
	}
	var out []processor
	for _, socket := range sockets {
		n := cores[socket]
		p := processor{Model: load.Model, Cores: make([]struct{}, n), Columns: columns(n), Percent: int(math.Round(busy[socket] / float64(n) * 100))}
		out = append(out, p)
	}
	return out
}

// columns is how many columns give n boxes the most room in the middle of a processor. That is
// about as wide as high, less the name, and a box looks best a little wider than high.
func columns(n int) int {
	best, most := 1, 0.0
	for columns := 1; columns <= n; columns++ {
		rows := (n + columns - 1) / columns
		if room := min(1/float64(columns), 1/float64(rows)); room > most {
			best, most = columns, room
		}
	}
	return best
}

// gigabytes writes memory the way it is sold: a stick of 16 GiB says 16 GB on its label.
func gigabytes(bytes uint64) string {
	return strings.NewReplacer("iB", "B", ".0 ", " ").Replace(size(float64(bytes)))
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
