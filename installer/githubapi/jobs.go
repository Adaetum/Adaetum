package githubapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

// Job is one job of a workflow run with its steps, which is the finest progress
// GitHub reports while a run is in flight.
type Job struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	Steps      []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	} `json:"steps"`
}

// Jobs lists a run's jobs. A matrix job that has not started has no steps yet.
func (c Client) Jobs(ctx context.Context, repo string, id int64) ([]Job, error) {
	_, data, err := c.do(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/actions/runs/%d/jobs?per_page=100", repo, id), nil, 3)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Jobs []Job `json:"jobs"`
	}
	return doc.Jobs, json.Unmarshal(data, &doc)
}
