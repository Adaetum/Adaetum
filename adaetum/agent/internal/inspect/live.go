package inspect

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Refresh reads again what the machine's own screen shows of a report: the servers, apps,
// certificates and storage of the cluster, and this machine's disks and stopped services. The
// rest is kept from last, and what is measured per pod or per image is left out. Collect costs
// seconds of processor time, most of it kubectl writing its answers out again, so this takes
// the API server's own answers, from its cache.
//
// It gives all or nothing: a report that is part new and part old would claim one age for
// both. What the cluster did not have at the last Collect is not asked for.
func (i *Inspector) Refresh(ctx context.Context, last Report) (Report, error) {
	report := last
	report.CollectedAt = i.Now().UTC()
	sink := &errorSink{}
	// It exits with an error only when it could not ask.
	if out, err := i.Run(ctx, "systemctl", "--failed", "--no-legend", "--plain"); err != nil {
		sink.add("failed units", err)
	} else {
		report.Host.FailedUnits = parseFailedUnits(out)
	}
	report.Metrics = i.collectMetrics(ctx, sink.add)
	if last.RKE2.Services["rke2-server"] == "active" {
		i.refreshCluster(ctx, &report.RKE2, sink)
	}
	if failed := sink.sorted(); len(failed) > 0 {
		return last, errors.New(strings.Join(failed, "; "))
	}
	return report, nil
}

// refreshCluster replaces fields of cluster. It never writes into what they pointed to: that is
// still being shown.
func (i *Inspector) refreshCluster(ctx context.Context, cluster *RKE2, sink *errorSink) {
	raw := func(path string, parse func([]byte) error) func() {
		return func() {
			data, err := i.kubectlRaw(ctx, path+"?resourceVersion=0")
			if err == nil {
				err = parse(data)
			}
			if err != nil {
				sink.add(path, err)
			}
		}
	}
	var workloads [3][]Workload
	var volumes []Volume
	var backing []string
	var measured map[string]longhornVolume
	tasks := []func(){
		raw("/api/v1/nodes", into(&cluster.Nodes, parseNodes)),
		raw("/api/v1/pods", into(&cluster.Pods, parsePods)),
		raw("/apis/apps/v1/deployments", into(&workloads[0], parseWorkloads)),
		raw("/apis/apps/v1/statefulsets", into(&workloads[1], parseWorkloads)),
		raw("/apis/apps/v1/daemonsets", into(&workloads[2], parseWorkloads)),
		raw("/api/v1/persistentvolumeclaims", func(data []byte) (err error) {
			volumes, backing, err = parseVolumes(data)
			return err
		}),
	}
	if len(cluster.ArgoApps) > 0 {
		tasks = append(tasks, raw("/apis/argoproj.io/v1alpha1/applications", into(&cluster.ArgoApps, parseArgoApps)))
	}
	if len(cluster.Certificates) > 0 {
		tasks = append(tasks, raw("/apis/cert-manager.io/v1/certificates", into(&cluster.Certificates, parseCertificates)))
	}
	if cluster.StorageCapacity != nil {
		const longhorn = "/apis/longhorn.io/v1beta2/namespaces/longhorn-system/"
		capacity := *cluster.StorageCapacity
		cluster.StorageCapacity = &capacity
		tasks = append(tasks,
			raw(longhorn+"nodes", into(&capacity.Disks, parseLonghornDisks)),
			raw(longhorn+"volumes", func(data []byte) (err error) {
				measured, err = parseLonghornVolumes(data)
				return err
			}))
	}
	runConcurrently(kubectlConcurrency, tasks...)
	if len(sink.errors) > 0 {
		return
	}
	cluster.Workloads = append(append(workloads[0], workloads[1]...), workloads[2]...)
	attachMeasured(volumes, backing, measured)
	cluster.Volumes = volumes
	// Missing for a while after a server starts, and then its meters are too: not a failure.
	i.collectNodeUsage(ctx, cluster, func(string, error) {})
}

func into[T any](dest *[]T, parse func([]byte) ([]T, error)) func([]byte) error {
	return func(data []byte) (err error) {
		*dest, err = parse(data)
		return err
	}
}

// Load is how busy this machine is.
type Load struct {
	// Processor is the share in use, from 0 to 1.
	Processor            float64
	MemoryUsed, MemTotal uint64
	// Model is the processor's name. This, Cores and Sticks are empty where the machine does not
	// tell. How full one stick is, no machine tells.
	Model  string
	Cores  []Core
	Sticks []Stick
}

// LoadMeter reads Load from the kernel. That costs next to nothing, so it can be asked every
// second; Kubernetes measures the same only about four times a minute.
type LoadMeter struct {
	ReadFile func(path string) ([]byte, error)
	Now      func() time.Time

	mutex   sync.Mutex
	samples []cpuSample
	// These hardly ever change, so they are read once; see hardware.go.
	coreOf    map[string]coreID
	model     string
	sticks    []Stick
	sticksFor uint64
}

type cpuSample struct {
	at          time.Time
	busy, total uint64
	cores       []coreTime
}

// The kernel only counts processor time, so a share needs two readings. This far apart the
// number still follows what happens and does not jump with every small task.
const loadWindow = 5 * time.Second

// Read says false when there is nothing to compare with yet, or nothing to read.
func (m *LoadMeter) Read() (Load, bool) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	stat, err := m.ReadFile("/proc/stat")
	if err != nil {
		return Load{}, false
	}
	now := cpuSample{at: m.Now()}
	if now.busy, now.total, err = parseCPUTime(string(stat)); err != nil {
		return Load{}, false
	}
	now.cores = m.readCores(string(stat))
	m.samples = append(m.samples, now)
	// Keep one that is at least a window old, and none before it.
	for len(m.samples) > 2 && now.at.Sub(m.samples[1].at) >= loadWindow {
		m.samples = m.samples[1:]
	}
	before := m.samples[0]
	memory, err := m.ReadFile("/proc/meminfo")
	if err != nil || now.total <= before.total || now.busy < before.busy {
		return Load{}, false
	}
	info := parseMeminfo(string(memory))
	if info["MemTotal"] == 0 {
		return Load{}, false
	}
	return Load{
		Processor:  float64(now.busy-before.busy) / float64(now.total-before.total),
		MemoryUsed: info["MemTotal"] - info["MemAvailable"], MemTotal: info["MemTotal"],
		Model: m.model, Cores: coreShares(before.cores, now.cores), Sticks: m.readSticks(info["MemTotal"]),
	}, true
}

// parseCPUTime adds up the first line it is given, which is one of /proc/stat: user,
// nice, system, idle, iowait, irq, softirq, steal. The two after those are already part of user and nice.
func parseCPUTime(content string) (busy, total uint64, err error) {
	line, _, _ := strings.Cut(content, "\n")
	fields := strings.Fields(line)
	if len(fields) < 9 || !strings.HasPrefix(fields[0], "cpu") {
		return 0, 0, fmt.Errorf("unexpected /proc/stat %q", line)
	}
	for index, field := range fields[1:9] {
		ticks, err := strconv.ParseUint(field, 10, 64)
		if err != nil {
			return 0, 0, err
		}
		total += ticks
		if index != 3 && index != 4 {
			busy += ticks
		}
	}
	return busy, total, nil
}
