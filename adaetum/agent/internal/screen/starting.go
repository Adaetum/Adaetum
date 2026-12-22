package screen

import (
	"slices"
	"strings"

	"github.com/Adaetum/Adaetum/agent/internal/inspect"
	"github.com/Adaetum/Adaetum/agent/internal/runs"
)

// known gives an app the name people know it by, in about the order first boot starts them. An
// app is a namespace, or a part of one: the workloads whose names start with a prefix. The first
// match counts. What is not here is not named: a workload's own name means little to someone
// waiting in front of the machine.
var known = []struct{ name, namespace, prefix string }{
	{"the network", "calico-system", ""},
	{"Longhorn", "longhorn-system", ""},
	{"cert-manager", "cert-manager", ""},
	{"Rancher", "cattle-system", ""},
	{"OpenBao", "openbao", ""},
	{"Argo CD", "argocd", ""},
	{"Gitea", "gitea", ""},
	{"External Secrets", "external-secrets", ""},
	{"Authentik", "authentik", ""},
	{"Tailscale", "tailscale", ""},
	{"Cloudflare Tunnel", "cloudflared", ""},
	{"Grafana", "observability", "grafana"},
	{"Alertmanager", "observability", "alertmanager"},
	{"ntfy", "observability", "ntfy"},
	{"Apprise", "observability", "apprise"},
	{"Prometheus", "observability", ""},
	{"Kubescape", "kubescape", ""},
	{"Kubewarden", "kubewarden", ""},
	{"the Ansible runner", "ansible", ""},
	{"the AI tools", "mcp", ""},
	{"Adaetum", "adaetum", ""},
}

// appsUp says which known apps are not completely up yet, and how many are.
func appsUp(workloads []inspect.Workload) (starting []string, running int) {
	const missing, up, waiting = 0, 1, 2
	states := make([]int, len(known))
	for _, w := range workloads {
		if w.Desired == 0 {
			continue
		}
		i := slices.IndexFunc(known, func(k struct{ name, namespace, prefix string }) bool {
			return k.namespace == w.Namespace && strings.HasPrefix(w.Name, k.prefix)
		})
		if i < 0 {
			continue
		}
		state := up
		if w.Ready < w.Desired {
			state = waiting
		}
		states[i] = max(states[i], state)
	}
	for i, state := range states {
		switch state {
		case missing:
		case up:
			running++
		case waiting:
			starting = append(starting, known[i].name)
		}
	}
	return starting, running
}

// listed is "A", "A and B" or "A, B and 3 more".
func listed(names []string) string {
	switch {
	case len(names) > 3:
		return strings.Join(names[:2], ", ") + " and " + count(len(names)-2) + " more"
	case len(names) > 1:
		last := len(names) - 1
		return strings.Join(names[:last], ", ") + " and " + names[last]
	}
	return strings.Join(names, "")
}

// activity is what first boot is doing now: the apps that are starting, or else what the stage
// does. The scripts' steps are long and say only that they run, so the cluster itself is asked.
func activity(doing string, workloads []inspect.Workload) string {
	starting, running := appsUp(workloads)
	up := ""
	if running > 0 {
		up = plural(running, "app") + " running"
	}
	if len(starting) > 0 {
		doing = "Starting " + listed(starting)
	}
	return joined(" · ", doing, up)
}

// buildsApps says whether first boot is far enough for apps to exist. Before that there is no
// cluster to ask.
func buildsApps(run runs.Snapshot) bool {
	return slices.ContainsFunc(run.Steps, func(step runs.StepStatus) bool {
		return strings.HasPrefix(step.Name, "phases/cluster") && step.State != runs.StepPending
	})
}
