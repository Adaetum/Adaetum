package main

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Adaetum/Adaetum/agent/internal/logredact"
)

const podLogByteCap = 256 << 10
const podLogScanCap = 5 << 20

var kubeLabel = regexp.MustCompile(`^[a-z0-9](?:[-a-z0-9]*[a-z0-9])?$`)
var kubePodName = regexp.MustCompile(`^[a-z0-9](?:[-a-z0-9]*[a-z0-9])?(?:\.[a-z0-9](?:[-a-z0-9]*[a-z0-9])?)*$`)

type podLogReader interface {
	PodLogs(context.Context, string, string, string, bool, int, *int64, int64) ([]byte, int, error)
}
type podLogRecord struct {
	Time           time.Time `json:"time"`
	Action         string    `json:"action"`
	By             string    `json:"by"`
	Namespace      string    `json:"namespace"`
	Pod            string    `json:"pod"`
	Container      string    `json:"container"`
	Previous       bool      `json:"previous"`
	TailLines      int       `json:"tailLines"`
	SinceSeconds   *int64    `json:"sinceSeconds"`
	SearchProvided bool      `json:"searchProvided"`
	Result         string    `json:"result"`
	Status         int       `json:"status"`
	Lines          int       `json:"lines"`
	Bytes          int       `json:"bytes"`
}
type podLogsResponse struct {
	Namespace     string   `json:"namespace"`
	Pod           string   `json:"pod"`
	Container     string   `json:"container"`
	Previous      bool     `json:"previous"`
	Lines         []string `json:"lines"`
	Truncated     bool     `json:"truncated"`
	ScanTruncated bool     `json:"scanTruncated"`
	Window        struct {
		TailLines    int    `json:"tailLines"`
		SinceSeconds *int64 `json:"sinceSeconds"`
		Search       string `json:"search"`
	} `json:"window"`
	Redaction string `json:"redaction"`
}

func registerPodLogs(mux *http.ServeMux, reader podLogReader, audit func(any) error, guard func(http.Handler) http.Handler) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		ns, pod, container := q.Get("namespace"), q.Get("pod"), q.Get("container")
		tail := 200
		var since *int64
		var search string
		_, searchProvided := q["search"]
		previous := false
		status, result := http.StatusOK, "ok"
		if r.Method != http.MethodGet {
			status, result = http.StatusMethodNotAllowed, "error"
		}
		var lines []string
		var bytes int
		truncated, scanTruncated := false, false
		valid := len(ns) <= 63 && len(container) <= 63 && len(pod) <= 253 && ns != "" && pod != "" && container != "" && kubeLabel.MatchString(ns) && kubePodName.MatchString(pod) && kubeLabel.MatchString(container)
		if raw, ok := q["tailLines"]; ok {
			n, err := strconv.Atoi(first(raw))
			if err != nil || n < 0 || n > 1000 {
				valid = false
			} else {
				tail = n
			}
		}
		if raw, ok := q["previous"]; ok {
			previous, _ = strconv.ParseBool(first(raw))
			if _, err := strconv.ParseBool(first(raw)); err != nil {
				valid = false
			}
		}
		if raw, ok := q["sinceSeconds"]; ok {
			n, err := strconv.ParseInt(first(raw), 10, 64)
			if err != nil || n < 0 || n > 7*24*60*60 {
				valid = false
			} else {
				since = &n
			}
		}
		if raw, ok := q["search"]; ok {
			search = first(raw)
		}
		if r.Method == http.MethodGet && !valid {
			status, result = http.StatusBadRequest, "error"
		}
		// OpenBao itself is in openbao/openbao; its chart-managed CSI provider
		// runs in kube-system as openbao-csi-provider.
		if valid && (ns == "openbao" || (ns == "kube-system" && (pod == "openbao-csi-provider" || strings.HasPrefix(pod, "openbao-csi-provider-")))) {
			status, result = http.StatusForbidden, "refused"
		}
		if status == http.StatusOK {
			// Read a bounded tail window so the byte-cap selection can retain
			// recent lines rather than only the beginning of an oversized reply.
			limit := int64(podLogScanCap)
			raw, kubeStatus, err := reader.PodLogs(r.Context(), ns, pod, container, previous, tail, since, limit)
			if err != nil {
				status, result = http.StatusServiceUnavailable, "error"
			} else if kubeStatus == http.StatusForbidden || kubeStatus == http.StatusUnauthorized {
				status, result = http.StatusForbidden, "refused"
			} else if kubeStatus == http.StatusNotFound {
				status, result = http.StatusNotFound, "error"
			} else if kubeStatus != http.StatusOK {
				status, result = http.StatusServiceUnavailable, "error"
			} else {
				if int64(len(raw)) > limit {
					if search != "" {
						scanTruncated = true
					} else {
						truncated = true
					}
				}
				chunks := strings.Split(strings.TrimSuffix(string(raw[:min(len(raw), int(limit))]), "\n"), "\n")
				if len(raw) == 0 {
					chunks = nil
				}
				if search != "" {
					filtered := chunks[:0]
					for _, line := range chunks {
						if strings.Contains(strings.ToLower(line), strings.ToLower(search)) {
							filtered = append(filtered, line)
						}
					}
					chunks = filtered
					if len(chunks) > 1000 {
						chunks = chunks[len(chunks)-1000:]
						truncated = true
					}
				}
				for i := range chunks {
					chunks[i] = logredact.Redact(chunks[i])
				}
				lines, truncated = fitRecent(chunks, truncated)
				bytes = len(strings.Join(lines, "\n"))
			}
		}
		who := personName(r)
		if who == "" {
			who = "operator"
		}
		record := podLogRecord{Time: time.Now().UTC(), Action: "pod-logs-read", By: who, Namespace: ns, Pod: pod, Container: container, Previous: previous, TailLines: tail, SinceSeconds: since, SearchProvided: searchProvided, Result: result, Status: status, Lines: len(lines), Bytes: bytes}
		if audit == nil || audit(record) != nil {
			http.Error(w, "audit unavailable", http.StatusServiceUnavailable)
			return
		}
		if status != http.StatusOK {
			http.Error(w, http.StatusText(status), status)
			return
		}
		out := podLogsResponse{Namespace: ns, Pod: pod, Container: container, Previous: previous, Lines: lines, Truncated: truncated, ScanTruncated: scanTruncated, Redaction: "best-effort"}
		out.Window.TailLines, out.Window.SinceSeconds, out.Window.Search = tail, since, search
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	})
	if guard != nil {
		mux.Handle("/api/v1/pod-logs", guard(h))
	} else {
		mux.Handle("/api/v1/pod-logs", h)
	}
}

func first(v []string) string {
	if len(v) == 0 {
		return ""
	}
	return v[0]
}
func fitRecent(in []string, already bool) ([]string, bool) {
	out := make([]string, 0, len(in))
	size := 0
	truncated := already
	for i := len(in) - 1; i >= 0; i-- {
		n := len(in[i])
		if len(out) > 0 {
			n++
		}
		if size+n > podLogByteCap {
			truncated = true
			continue
		}
		out = append(out, in[i])
		size += n
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, truncated
}
