package screen

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Adaetum/Adaetum/agent/internal/inspect"
)

// What counts as a problem, and in which words. The full interface decides the same in
// TypeScript (web/src/lib/attention.ts, apps.ts and status.ts), because it works from reports
// of other servers too. A rule changed there has to be changed here: testdata/ holds a report
// and the answer both must give.
//
// Two of its rules are missing on purpose. Recent warnings and what could not be read are
// free text from the cluster, and backups come from a source this page does not ask.

type item struct {
	Critical      bool
	Title, Detail string
}

func attention(report inspect.Report) []item {
	var critical, warnings []item
	add := func(broken bool, title, detail string) {
		if broken {
			critical = append(critical, item{true, title, detail})
		} else {
			warnings = append(warnings, item{false, title, detail})
		}
	}
	cluster := report.RKE2

	// First, because a sealed OpenBao makes every app that needs a secret fail in its own
	// confusing way; this is the one cause behind them.
	if cluster.Vault != nil && cluster.Vault.Reachable && cluster.Vault.Sealed {
		add(true, "The private information store is locked", "Apps that need stored passwords or keys may not work.")
	}
	if n := len(report.Host.FailedUnits); n > 0 {
		add(true, plural(n, "server service")+" stopped unexpectedly", "Server features that rely on those services may not work.")
	}
	for _, node := range cluster.Nodes {
		if !node.Ready {
			add(true, "Server "+node.Name+" isn't ready", "Apps running on this server may be affected.")
		} else if len(node.Pressure) > 0 {
			add(true, "Server "+node.Name+" is running low on resources", "Apps on this server may slow down or stop.")
		}
		if node.Cordoned {
			add(false, "Server "+node.Name+" isn't taking on new work", "Existing apps may keep running; new work will go elsewhere.")
		}
	}

	var troubled, drifting []string
	for _, app := range namespaces(cluster) {
		if app.problem() != "" {
			troubled = append(troubled, app.name)
		}
	}
	if len(troubled) > 0 {
		add(true, plural(len(troubled), "app")+" isn't working as expected", "The affected apps are "+names(troubled)+".")
	}
	for _, app := range cluster.ArgoApps {
		if app.Sync != "Synced" || app.Health != "Healthy" {
			drifting = append(drifting, app.Name)
		}
	}
	if len(drifting) > 0 {
		add(false, plural(len(drifting), "app")+" needs an update or has a problem", "The apps to review are "+names(drifting)+".")
	}

	bad := 0
	for _, volume := range cluster.Volumes {
		if volume.Phase != "Bound" || volume.Robustness == "degraded" || volume.Robustness == "faulted" {
			bad++
		}
	}
	if bad > 0 {
		add(true, plural(bad, "stored data area")+" has a problem", "Apps using those data areas may not be able to access their data.")
	}

	// A full disk is what actually takes storage down, so each disk is judged on its own: a
	// healthy cluster total can hide one server that is nearly full.
	if cluster.StorageCapacity != nil {
		for _, disk := range cluster.StorageCapacity.Disks {
			if full := fraction(float64(disk.MaxBytes)-float64(disk.AvailableBytes), float64(disk.MaxBytes)); full >= 0.8 {
				add(full >= 0.9, fmt.Sprintf("Cluster storage disk %s on %s is %s full", disk.Path, disk.Node, percent(full)), "Apps may stop saving data if the disk fills.")
			}
		}
	}
	for _, volume := range cluster.Volumes {
		if volume.UsedBytes == nil {
			continue
		}
		if full := fraction(float64(*volume.UsedBytes), float64(volume.CapacityBytes)); full >= 0.8 {
			name := volume.Namespace + "/" + volume.Name
			add(full >= 0.9, "App volume "+name+" is "+percent(full)+" full", "The app using "+name+" may not be able to save more data if the volume fills.")
		}
	}

	for _, cert := range cluster.Certificates {
		expires, err := time.Parse(time.RFC3339, cert.NotAfter)
		days := int(math.Floor(expires.Sub(report.CollectedAt).Hours() / 24))
		switch {
		case !cert.Ready:
			add(true, "A security certificate for "+cert.Name+" is missing", "The related app or connection may not work securely.")
		case err == nil && days <= 30:
			add(false, "A security certificate for "+cert.Name+" expires in "+plural(days, "day"), "The related app or connection may stop working securely.")
		}
	}
	return append(critical, warnings...)
}

// app is a namespace and everything in it, or one component of a namespace that holds several
// unrelated apps.
type app struct {
	name   string
	system bool
	parts  []inspect.Workload
	pods   []inspect.Pod
}

func podHealthy(pod inspect.Pod) bool {
	return pod.Phase == "Succeeded" || pod.JobUnderway || pod.Phase == "Running" && pod.ReadyContainers == pod.TotalContainers
}

// problem says in one sentence what is wrong, and is empty when nothing is.
func (a app) problem() string {
	short, unhealthy := 0, 0
	for _, part := range a.parts {
		if part.Ready < part.Desired {
			short++
		}
	}
	for _, pod := range a.pods {
		if !podHealthy(pod) {
			unhealthy++
		}
	}
	var problems []string
	if short > 0 {
		problems = append(problems, plural(short, "component")+" below the wanted number of copies")
	}
	if unhealthy > 0 {
		problems = append(problems, plural(unhealthy, "instance")+" not healthy")
	}
	return strings.Join(problems, ", ")
}

func namespaces(cluster inspect.RKE2) []*app {
	var order []*app
	byName := map[string]*app{}
	entry := func(name string) *app {
		if byName[name] == nil {
			byName[name] = &app{name: name, system: systemNamespaces[name] || systemPattern.MatchString(name)}
			order = append(order, byName[name])
		}
		return byName[name]
	}
	for _, workload := range cluster.Workloads {
		a := entry(workload.Namespace)
		a.parts = append(a.parts, workload)
	}
	for _, pod := range cluster.Pods {
		a := entry(pod.Namespace)
		a.pods = append(a.pods, pod)
	}
	return order
}

// Namespaces that are the platform, not something a person runs.
var systemNamespaces = set("default", "argocd", "ansible", "cert-manager", "cdi", "cloudflared", "external-secrets",
	"ingress", "kubescape", "kubevirt", "kubewarden", "longhorn-system", "openbao", "reloader",
	"seaweedfs-csi-driver", "tailscale", "tigera-operator", "calico-system", "autoscaling-system")

var systemPattern = regexp.MustCompile(`^(kube-|cattle-|fleet-)|-system$`)

// Namespaces whose components are separate apps.
var brokenOut = set("media", "ai-dev")

// Components that support an app rather than being one.
var supporting = regexp.MustCompile(`^(.*-)?(postgres(ql)?|redis(-master)?|mariadb|mysql|valkey|memcached|mongodb)$`)

func set(values ...string) map[string]bool {
	out := map[string]bool{}
	for _, value := range values {
		out[value] = true
	}
	return out
}

type card struct {
	Name, Text string
	Healthy    bool
	system     bool
}

// appCards is one card for each thing a person thinks of as an app: what is broken first, the
// platform's own parts last.
func appCards(cluster inspect.RKE2) []card {
	var out []card
	add := func(a app) {
		problem := a.problem()
		if len(a.parts) == 1 && brokenOut[a.parts[0].Namespace] && a.parts[0].Ready < a.parts[0].Desired {
			problem = "Fewer copies running than wanted"
		}
		text := problem
		if text == "" {
			text = plural(len(a.pods), "instance") + " running"
		}
		out = append(out, card{Name: a.name, Text: text, Healthy: problem == "", system: a.system})
	}
	for _, namespace := range namespaces(cluster) {
		if !brokenOut[namespace.name] {
			add(*namespace)
			continue
		}
		// A component's name loses the stack's prefix ("media-stack-bazarr" becomes "bazarr").
		prefixes := []string{namespace.name + "-"}
		for _, deployed := range cluster.ArgoApps {
			if deployed.DestNamespace == namespace.name {
				prefixes = append(prefixes, deployed.Name+"-")
			}
		}
		display := func(name string) string {
			if prefix := longestPrefix(name, prefixes); prefix != "" && len(prefix) < len(name) {
				return name[len(prefix):]
			}
			return name
		}
		var owned []inspect.Workload
		var owners []string
		for _, part := range namespace.parts {
			if !supporting.MatchString(display(part.Name)) {
				owned, owners = append(owned, part), append(owners, part.Name+"-")
			}
		}
		for _, part := range owned {
			one := app{name: display(part.Name), system: namespace.system, parts: []inspect.Workload{part}}
			for _, pod := range namespace.pods {
				// The longest name it starts with, so "octo-ytdlp-shim" pods are not counted for "octo".
				if longestPrefix(pod.Name, owners) == part.Name+"-" {
					one.pods = append(one.pods, pod)
				}
			}
			add(one)
		}
		// Stored data no component's name claims is shared by the stack.
		for _, volume := range cluster.Volumes {
			if volume.Namespace == namespace.name && longestPrefix(volume.Name, owners) == "" {
				add(app{name: namespace.name + " (shared)", system: namespace.system})
				break
			}
		}
	}
	slices.SortStableFunc(out, func(a, b card) int {
		if a.Healthy != b.Healthy {
			return order(!a.Healthy)
		}
		if a.system != b.system {
			return order(!a.system)
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return out
}

// order puts the one for which first holds in front.
func order(first bool) int {
	if first {
		return -1
	}
	return 1
}

func longestPrefix(name string, prefixes []string) string {
	best := ""
	for _, prefix := range prefixes {
		if len(prefix) > len(best) && strings.HasPrefix(name, prefix) {
			best = prefix
		}
	}
	return best
}

// names lists the first few, shortened: a container scope is 70 characters and more.
func names(values []string) string {
	const limit, longest = 3, 36
	var shown []string
	for _, value := range values[:min(limit, len(values))] {
		if letters := []rune(value); len(letters) > longest {
			value = string(letters[:longest]) + "…"
		}
		shown = append(shown, value)
	}
	out := strings.Join(shown, ", ")
	if more := len(values) - limit; more > 0 {
		out += fmt.Sprintf(" and %d more", more)
	}
	return out
}
