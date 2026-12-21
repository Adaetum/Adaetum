package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakePodLogs struct {
	body   []byte
	status int
	err    error
}

func (f fakePodLogs) PodLogs(context.Context, string, string, string, bool, int, *int64, int64) ([]byte, int, error) {
	return f.body, f.status, f.err
}

func logsRequest(t *testing.T, reader podLogReader, audit func(any) error, query string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	registerPodLogs(mux, reader, audit, nil)
	r := httptest.NewRequest("GET", "/api/v1/pod-logs?"+query, nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	return w
}

func TestPodLogsValidationAndExclusion(t *testing.T) {
	audit := func(any) error { return nil }
	for _, query := range []string{"pod=x&container=c", "namespace=bad_name&pod=p&container=c", "namespace=n&pod=p&container=c&tailLines=1001", "namespace=n&pod=p&container=c&sinceSeconds=-1", "namespace=n&pod=p&container=c&previous=no"} {
		if got := logsRequest(t, fakePodLogs{status: 200}, audit, query).Code; got != 400 {
			t.Errorf("%s: got %d", query, got)
		}
	}
	if got := logsRequest(t, fakePodLogs{status: 200}, audit, "namespace=openbao&pod=openbao-0&container=openbao").Code; got != 403 {
		t.Fatal(got)
	}
}

func TestPodLogsTruncatesRecentAndSearchScan(t *testing.T) {
	gotLines, wasTruncated := fitRecent([]string{"old", strings.Repeat("z", podLogByteCap+1), "last"}, false)
	if !wasTruncated || len(gotLines) != 2 || gotLines[1] != "last" {
		t.Fatalf("recent lines were not retained: %v", gotLines)
	}
	body := strings.Repeat("line\n", podLogByteCap/5+2)
	w := logsRequest(t, fakePodLogs{body: []byte(body), status: 200}, func(any) error { return nil }, "namespace=n&pod=p&container=c")
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	var out podLogsResponse
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if !out.Truncated || len(out.Lines) == 0 {
		t.Fatalf("%+v", out)
	}
	scan := logsRequest(t, fakePodLogs{body: []byte(strings.Repeat("hit\n", podLogScanCap/4+1)), status: 200}, func(any) error { return nil }, "namespace=n&pod=p&container=c&search=hit")
	if err := json.Unmarshal(scan.Body.Bytes(), &out); err != nil || !out.ScanTruncated {
		t.Fatalf("scan truncation missing: %v %+v", err, out)
	}
}

func TestPodLogsAuditFailureWithholdsBodyAndRecordIsMetadataOnly(t *testing.T) {
	content := "password=hunter2"
	fail := logsRequest(t, fakePodLogs{body: []byte(content), status: 200}, func(any) error { return errors.New("disk") }, "namespace=n&pod=p&container=c")
	if fail.Code != 503 || strings.Contains(fail.Body.String(), content) {
		t.Fatalf("%d %s", fail.Code, fail.Body.String())
	}
	var got podLogRecord
	ok := logsRequest(t, fakePodLogs{body: []byte(content), status: 200}, func(v any) error { got = v.(podLogRecord); return nil }, "namespace=n&pod=p&container=c&search=needle")
	if ok.Code != 200 || got.Action != "pod-logs-read" || got.By != "operator" || !got.SearchProvided || strings.Contains(ok.Body.String(), content) {
		t.Fatalf("response %d record %+v", ok.Code, got)
	}
	encoded, _ := json.Marshal(got)
	if strings.Contains(string(encoded), content) || strings.Contains(string(encoded), "needle") {
		t.Fatal(string(encoded))
	}
}
