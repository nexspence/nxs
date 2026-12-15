package client

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// SystemInfo is what `nxs health` reports: the readiness of the server and of
// the services it depends on, and the product version.
type SystemInfo struct {
	Status  string            `json:"status"`
	Version string            `json:"version"`
	AppName string            `json:"appName"`
	Checks  map[string]string `json:"checks,omitempty"`
}

// Healthy reports whether the server said it is ready to serve requests.
func (i *SystemInfo) Healthy() bool { return i.Status == "ok" }

// SystemInfo reads the readiness probe and the product version. A server that
// answers "degraded" is a result, not an error: the caller gets the checks that
// name the failed dependency.
func (c *Client) SystemInfo() (*SystemInfo, error) {
	resp, err := c.r.R().Get("/readyz")
	if err != nil {
		return nil, fmt.Errorf("connection failed: %w", err)
	}
	// The probe answers 503 with the same JSON body when a dependency is down.
	if resp.StatusCode() != http.StatusServiceUnavailable {
		if err := checkErr(resp); err != nil {
			return nil, err
		}
	}
	var info SystemInfo
	if err := json.Unmarshal(resp.Body(), &info); err != nil || info.Status == "" {
		if err := checkErr(resp); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("unexpected response from /readyz: is this a Nexspence server?")
	}
	info.Version, info.AppName = c.productVersion()
	return &info, nil
}

// productVersion returns empty strings when the server does not say. Servers
// before v2.13.5 have no such endpoint and answer with the web UI's page, and a
// missing version must not turn a healthy server into a failed check.
func (c *Client) productVersion() (version, product string) {
	resp, err := c.r.R().Get("/api/v1/version")
	if err != nil || resp.StatusCode() != http.StatusOK {
		return "", ""
	}
	var v struct {
		Version string `json:"version"`
		Product string `json:"product"`
	}
	if json.Unmarshal(resp.Body(), &v) != nil {
		return "", ""
	}
	return v.Version, v.Product
}

// CleanupRun triggers immediate execution of a cleanup policy by id.
// The endpoint addresses a policy by its id, so a name has to be resolved to
// one before it is called.
func (c *Client) CleanupRun(policyID string) error {
	resp, err := c.r.R().
		SetHeader("Content-Type", "application/json").
		Post(fmt.Sprintf("/service/rest/v1/cleanup-policies/%s/run", policyID))
	if err != nil {
		return err
	}
	return checkErr(resp)
}

type MigrateRequest struct {
	SourceURL string `json:"sourceUrl"`
	Username  string `json:"username"`
	Password  string `json:"password"`
	Repos     bool   `json:"repos"`
	Users     bool   `json:"users"`
	Blobs     bool   `json:"blobs"`
}

type MigrateJob struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

func (c *Client) MigrateStart(req MigrateRequest) (*MigrateJob, error) {
	resp, err := c.r.R().
		SetHeader("Content-Type", "application/json").
		SetBody(req).
		Post("/api/v1/migration/jobs")
	if err != nil {
		return nil, err
	}
	if err := checkErr(resp); err != nil {
		return nil, err
	}
	var job MigrateJob
	return &job, json.Unmarshal(resp.Body(), &job)
}
