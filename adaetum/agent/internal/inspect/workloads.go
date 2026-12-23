package inspect

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Workload is a Deployment, StatefulSet, or DaemonSet and how many of its
// desired replicas are ready.
type Workload struct {
	Kind      string `json:"kind"`
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	Desired   int    `json:"desired"`
	Ready     int    `json:"ready"`
	// Accepted names the sizing shortfalls a person has chosen to live with, from the
	// workload's own adaetum.io/accepted annotation (see acceptedKeys). The score still counts
	// them; the page shows them in gray instead of as problems.
	Accepted []string `json:"accepted,omitempty"`
	// Ignored marks a workload Adaetum installs but does not own (see thirdParty): its sizing
	// belongs to another project's chart, so it is left out of every score and suggestion.
	Ignored bool `json:"ignored,omitempty"`
}

// acceptedAnnotation holds a comma-separated list of acceptedKeys. It lives on the workload
// (the Deployment, StatefulSet or DaemonSet), so for a chart that is not ours it is added with
// a kustomize patch in pods/, next to the thing it excuses.
const acceptedAnnotation = "adaetum.io/accepted"

// acceptedKeys is every shortfall that can be accepted. The page's sizing (web/src/lib/sizing.ts)
// decides what each one covers; an unknown word is dropped here so a typo accepts nothing.
var acceptedKeys = map[string]bool{
	"memory-limit":     true, // no memory limit
	"memory-request":   true, // no memory request
	"cpu-request":      true, // no CPU request
	"memory-ratio":     true, // memory limit far above the request
	"over-provisioned": true, // reserves much more than it uses
}

// thirdParty lists what Adaetum installs but cannot size: the Kubernetes distribution, its
// network, storage and management layers. Their requests and limits belong to those projects'
// own charts, so they are left out of scoring entirely (neither a problem nor a gray "accepted"
// mark: there is nothing for an Adaetum operator to decide). It is an explicit list (never a
// guess about what is "third party"), and it is deliberately narrow: kube-system also holds
// Adaetum's own workloads, so only RKE2's own (rke2-*) count.
var thirdParty = []struct{ namespace, namePrefix string }{
	{"longhorn-system", ""},
	{"calico-system", ""},
	{"tigera-operator", ""},
	{"cattle-", ""}, // Rancher, Fleet, CAPI, system-upgrade-controller: any namespace with this prefix
	{"kube-system", "rke2-"},
}

func isThirdParty(namespace, name string) bool {
	for _, rule := range thirdParty {
		matchesNamespace := namespace == rule.namespace || (strings.HasSuffix(rule.namespace, "-") && strings.HasPrefix(namespace, rule.namespace))
		if matchesNamespace && strings.HasPrefix(name, rule.namePrefix) {
			return true
		}
	}
	return false
}

func parseAccepted(annotations map[string]string) []string {
	var keys []string
	seen := map[string]bool{}
	for _, word := range strings.Split(annotations[acceptedAnnotation], ",") {
		word = strings.TrimSpace(word)
		if acceptedKeys[word] && !seen[word] {
			seen[word] = true
			keys = append(keys, word)
		}
	}
	return keys
}

// Pod is the subset of pod state needed to tell at a glance what is unhealthy.
type Pod struct {
	Namespace       string         `json:"namespace"`
	Name            string         `json:"name"`
	Node            string         `json:"node"`
	Phase           string         `json:"phase"`
	ReadyContainers int            `json:"readyContainers"`
	TotalContainers int            `json:"totalContainers"`
	Restarts        int            `json:"restarts"`
	Containers      []PodContainer `json:"containers,omitempty"`
	InitContainers  []PodContainer `json:"initContainers,omitempty"`
	// Reason is the first waiting reason (for example CrashLoopBackOff) or the
	// pod-level reason (for example Evicted). It is empty for healthy pods.
	Reason string `json:"reason,omitempty"`
	// JobUnderway is a Job's pod that is just starting or has just ended well. It is not
	// "ready" then, but nothing is wrong: several apps check their passwords this way every
	// two minutes, and each would look broken for a few seconds.
	JobUnderway bool `json:"jobUnderway,omitempty"`
	// HasUsage says the metrics server reported this pod; CPUMillis (thousandths of a
	// core) and MemoryBytes are what it is using right now.
	HasUsage    bool  `json:"hasUsage,omitempty"`
	CPUMillis   int64 `json:"cpuMillis,omitempty"`
	MemoryBytes int64 `json:"memoryBytes,omitempty"`
	// The limits are totals over the pod's containers. Zero means at least one
	// container has no limit, so the pod's ceiling is unknown, not zero.
	CPULimitMillis   int64 `json:"cpuLimitMillis,omitempty"`
	MemoryLimitBytes int64 `json:"memoryLimitBytes,omitempty"`
	// Requests are what the scheduler reserves for the pod, totalled like the limits:
	// zero means at least one container requests none.
	CPURequestMillis   int64 `json:"cpuRequestMillis,omitempty"`
	MemoryRequestBytes int64 `json:"memoryRequestBytes,omitempty"`
	// Calls are the services ("namespace/name") this pod's own settings mention. A hint
	// found by reading environment values and arguments, not a record of traffic.
	Calls []string `json:"calls,omitempty"`

	// labels and settings are only needed to link services, so they never leave the agent.
	labels   map[string]string
	settings []string
}

// PodContainer exposes only the name and the previous-instance hint needed by Logs.
type PodContainer struct {
	Name         string `json:"name"`
	RestartCount int    `json:"restartCount"`
	HasPrevious  bool   `json:"hasPrevious"`
	Ready        bool   `json:"ready"`
	Status       string `json:"status,omitempty"`
}

type objectMeta struct {
	Name        string            `json:"name"`
	Namespace   string            `json:"namespace"`
	Annotations map[string]string `json:"annotations"`
}

// parseWorkloads reads `kubectl get deployments,statefulsets,daemonsets -o json`.
// Items of any other kind are skipped. A list straight from the API server names the kind only once.
func parseWorkloads(data []byte) ([]Workload, error) {
	var list struct {
		Kind  string `json:"kind"`
		Items []struct {
			Kind     string     `json:"kind"`
			Metadata objectMeta `json:"metadata"`
			Spec     struct {
				// A nil replica count means the Kubernetes default of 1.
				Replicas *int `json:"replicas"`
			} `json:"spec"`
			Status struct {
				ReadyReplicas          int `json:"readyReplicas"`
				DesiredNumberScheduled int `json:"desiredNumberScheduled"`
				NumberReady            int `json:"numberReady"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, err
	}

	workloads := []Workload{}
	for _, item := range list.Items {
		if item.Kind == "" {
			item.Kind = strings.TrimSuffix(list.Kind, "List")
		}
		workload := Workload{Kind: item.Kind, Namespace: item.Metadata.Namespace, Name: item.Metadata.Name, Accepted: parseAccepted(item.Metadata.Annotations), Ignored: isThirdParty(item.Metadata.Namespace, item.Metadata.Name)}
		switch item.Kind {
		case "Deployment", "StatefulSet":
			workload.Desired = 1
			if item.Spec.Replicas != nil {
				workload.Desired = *item.Spec.Replicas
			}
			workload.Ready = item.Status.ReadyReplicas
		case "DaemonSet":
			workload.Desired = item.Status.DesiredNumberScheduled
			workload.Ready = item.Status.NumberReady
		default:
			continue
		}
		workloads = append(workloads, workload)
	}
	return workloads, nil
}

// parsePods reads `kubectl get pods -A -o json`.
func parsePods(data []byte) ([]Pod, error) {
	var list struct {
		Items []struct {
			Metadata struct {
				objectMeta
				Labels            map[string]string `json:"labels"`
				CreationTimestamp time.Time         `json:"creationTimestamp"`
				OwnerReferences   []struct {
					Kind string `json:"kind"`
				} `json:"ownerReferences"`
			} `json:"metadata"`
			Spec struct {
				NodeName       string          `json:"nodeName"`
				Containers     []containerSpec `json:"containers"`
				InitContainers []containerSpec `json:"initContainers"`
			} `json:"spec"`
			Status struct {
				Phase             string `json:"phase"`
				Reason            string `json:"reason"`
				ContainerStatuses []struct {
					Name         string `json:"name"`
					Ready        bool   `json:"ready"`
					RestartCount int    `json:"restartCount"`
					LastState    struct {
						Terminated *struct{} `json:"terminated"`
					} `json:"lastState"`
					State struct {
						Waiting *struct {
							Reason string `json:"reason"`
						} `json:"waiting"`
						Terminated *struct {
							ExitCode int `json:"exitCode"`
						} `json:"terminated"`
					} `json:"state"`
				} `json:"containerStatuses"`
				InitContainerStatuses []struct {
					Name         string `json:"name"`
					Ready        bool   `json:"ready"`
					RestartCount int    `json:"restartCount"`
					State        struct {
						Waiting *struct {
							Reason string `json:"reason"`
						} `json:"waiting"`
						Terminated *struct {
							Reason   string `json:"reason"`
							ExitCode int    `json:"exitCode"`
						} `json:"terminated"`
					} `json:"state"`
					LastState struct {
						Terminated *struct{} `json:"terminated"`
					} `json:"lastState"`
				} `json:"initContainerStatuses"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, err
	}

	pods := make([]Pod, 0, len(list.Items))
	for _, item := range list.Items {
		pod := Pod{
			Namespace: item.Metadata.Namespace,
			Name:      item.Metadata.Name,
			Node:      item.Spec.NodeName,
			Phase:     item.Status.Phase,
			Reason:    item.Status.Reason,
			labels:    item.Metadata.Labels,
		}
		statusByName := make(map[string]struct {
			restarts int
			previous bool
		})
		for _, s := range item.Status.ContainerStatuses {
			statusByName[s.Name] = struct {
				restarts int
				previous bool
			}{s.RestartCount, s.LastState.Terminated != nil}
		}
		for _, c := range item.Spec.Containers {
			s := statusByName[c.Name]
			pod.Containers = append(pod.Containers, PodContainer{Name: c.Name, RestartCount: s.restarts, HasPrevious: s.previous})
		}
		for _, c := range item.Spec.InitContainers {
			var status struct {
				restarts int
				previous bool
				ready    bool
				state    string
			}
			for _, s := range item.Status.InitContainerStatuses {
				if s.Name == c.Name {
					state := "Not ready"
					if s.Ready {
						state = "Ready"
					} else if s.State.Waiting != nil {
						state = s.State.Waiting.Reason
					} else if s.State.Terminated != nil {
						state = s.State.Terminated.Reason
					}
					status = struct {
						restarts int
						previous bool
						ready    bool
						state    string
					}{s.RestartCount, s.LastState.Terminated != nil, s.Ready, state}
					break
				}
			}
			pod.InitContainers = append(pod.InitContainers, PodContainer{Name: c.Name, RestartCount: status.restarts, HasPrevious: status.previous, Ready: status.ready, Status: status.state})
		}
		for _, container := range item.Spec.Containers {
			for _, variable := range container.Env {
				pod.settings = append(pod.settings, variable.Value)
			}
			pod.settings = append(pod.settings, container.Command...)
			pod.settings = append(pod.settings, container.Args...)
		}
		pod.CPULimitMillis, pod.MemoryLimitBytes = podTotals(item.Spec.Containers, func(c containerSpec) resourceQuantities { return c.Resources.Limits })
		pod.CPURequestMillis, pod.MemoryRequestBytes = podTotals(item.Spec.Containers, func(c containerSpec) resourceQuantities { return c.Resources.Requests })
		for _, container := range item.Status.ContainerStatuses {
			pod.TotalContainers++
			pod.Restarts += container.RestartCount
			if container.Ready {
				pod.ReadyContainers++
			}
			if pod.Reason == "" && container.State.Waiting != nil {
				pod.Reason = container.State.Waiting.Reason
			}
		}
		if len(item.Metadata.OwnerReferences) > 0 && item.Metadata.OwnerReferences[0].Kind == "Job" &&
			(pod.Phase == "Pending" || pod.Phase == "Running") && normalStart(pod.Reason) && pod.Restarts == 0 {
			failed, ended := false, len(item.Status.ContainerStatuses) > 0
			for _, s := range item.Status.InitContainerStatuses {
				failed = failed || s.RestartCount > 0 || (s.State.Waiting != nil && !normalStart(s.State.Waiting.Reason)) ||
					(s.State.Terminated != nil && s.State.Terminated.ExitCode != 0)
			}
			for _, s := range item.Status.ContainerStatuses {
				failed = failed || (s.State.Terminated != nil && s.State.Terminated.ExitCode != 0)
				ended = ended && s.State.Terminated != nil
			}
			// A long job may end hours after it was created, so ending has no time limit.
			pod.JobUnderway = !failed && (ended || time.Since(item.Metadata.CreationTimestamp) < jobStartTime)
		}
		pods = append(pods, pod)
	}
	return pods, nil
}

// jobStartTime is how long a Job's pod may take to start before it counts as stuck.
const jobStartTime = 5 * time.Minute

// normalStart reports whether a waiting reason is an ordinary step of starting, as opposed
// to a fault such as ImagePullBackOff.
func normalStart(reason string) bool {
	return reason == "" || reason == "ContainerCreating" || reason == "PodInitializing"
}

// containerSpec is the part of a container definition the report reads.
type containerSpec struct {
	Name string `json:"name"`
	Env  []struct {
		Value string `json:"value"`
	} `json:"env"`
	Command   []string `json:"command"`
	Args      []string `json:"args"`
	Resources struct {
		Limits   resourceQuantities `json:"limits"`
		Requests resourceQuantities `json:"requests"`
	} `json:"resources"`
}

type resourceQuantities struct {
	CPU    string `json:"cpu"`
	Memory string `json:"memory"`
}

// podTotals adds up one kind of quantity (limits or requests) over the containers.
// One container without it leaves that resource unset for the pod, which is reported
// as 0 (unknown) rather than a misleading sum of the others.
func podTotals(containers []containerSpec, pick func(containerSpec) resourceQuantities) (cpuMillis, memoryBytes int64) {
	cpuKnown, memoryKnown := len(containers) > 0, len(containers) > 0
	for _, container := range containers {
		quantities := pick(container)
		if millis, ok := parseCPUMillis(quantities.CPU); ok && millis > 0 {
			cpuMillis += millis
		} else {
			cpuKnown = false
		}
		if bytes, ok := parseBytes(quantities.Memory); ok && bytes > 0 {
			memoryBytes += bytes
		} else {
			memoryKnown = false
		}
	}
	if !cpuKnown {
		cpuMillis = 0
	}
	if !memoryKnown {
		memoryBytes = 0
	}
	return cpuMillis, memoryBytes
}

// kubectlGet runs a read-only `kubectl get` against the local RKE2 server.
func (i *Inspector) kubectlGet(ctx context.Context, resources string, extra ...string) ([]byte, error) {
	if i.Get != nil {
		return i.Get(ctx, resources, extra...)
	}
	args := append([]string{"--kubeconfig", rke2Kubeconfig, "get", resources}, extra...)
	args = append(args, "-o", "json")
	out, err := i.Run(ctx, rke2Kubectl, args...)
	if err != nil {
		return nil, fmt.Errorf("kubectl get %s: %w", resources, err)
	}
	return []byte(out), nil
}

// kubectlRaw reads an API server path directly, such as a kubelet's stats via
// the node proxy. It is still a read: `get --raw` issues a GET.
func (i *Inspector) kubectlRaw(ctx context.Context, path string) ([]byte, error) {
	if i.Raw != nil {
		return i.Raw(ctx, path)
	}
	out, err := i.Run(ctx, rke2Kubectl, "--kubeconfig", rke2Kubeconfig, "get", "--raw", path)
	if err != nil {
		return nil, fmt.Errorf("kubectl get --raw %s: %w", path, err)
	}
	return []byte(out), nil
}
