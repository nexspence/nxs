package client_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/nexspence/nxs/internal/client"
)

func TestClient_HandlesUnauthorized(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	c := client.New(srv.URL, "bad-token")
	err := c.HealthCheck()
	if err == nil {
		t.Fatal("expected error")
	}
	if err.Error() != "invalid token or session expired" {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestClient_BearerHeader(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	c := client.New(srv.URL, "nxs_test_token")
	_ = c.HealthCheck()
	if gotAuth != "Bearer nxs_test_token" {
		t.Errorf("expected Bearer header, got %q", gotAuth)
	}
}

func TestClient_RepoList(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/service/rest/v1/repositories" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`[{"name":"maven-releases","format":"maven2","type":"hosted","url":"http://x/repository/maven-releases","online":true}]`))
	}))
	defer srv.Close()

	c := client.New(srv.URL, "token")
	repos, err := c.RepoList("", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(repos) != 1 || repos[0].Name != "maven-releases" {
		t.Errorf("unexpected repos: %+v", repos)
	}
}

func TestClient_RepoDelete(t *testing.T) {
	var gotMethod, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	c := client.New(srv.URL, "token")
	if err := c.RepoDelete("maven-releases"); err != nil {
		t.Fatal(err)
	}
	if gotMethod != http.MethodDelete {
		t.Errorf("expected DELETE, got %s", gotMethod)
	}
	if gotPath != "/service/rest/v1/repositories/maven-releases" {
		t.Errorf("unexpected path: %s", gotPath)
	}
}

func TestClient_Search(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"items":[{"id":"abc","repository":"maven-releases","format":"maven2","name":"app","version":"1.0"}],"continuationToken":null}`))
	}))
	defer srv.Close()

	c := client.New(srv.URL, "token")
	results, err := c.Search(client.SearchParams{Repo: "maven-releases"})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Name != "app" {
		t.Errorf("unexpected results: %+v", results)
	}
}

func TestClient_UserList(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`[{"userId":"admin","firstName":"Admin","emailAddress":"a@b.com","roles":["nx-admin"]}]`))
	}))
	defer srv.Close()

	c := client.New(srv.URL, "token")
	users, err := c.UserList()
	if err != nil {
		t.Fatal(err)
	}
	if len(users) != 1 || users[0].UserID != "admin" {
		t.Errorf("unexpected: %+v", users)
	}
}

// healthServer answers the way a server does: the two routes the health check
// reads, and the web UI's page with a 200 for any path it does not know.
func healthServer(t *testing.T, readyCode int, readyBody, version string) *client.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/readyz" && readyBody != "":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(readyCode)
			w.Write([]byte(readyBody))
		case r.URL.Path == "/api/v1/version" && version != "":
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(version))
		default:
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte("<!DOCTYPE html><html></html>"))
		}
	}))
	t.Cleanup(srv.Close)
	return client.New(srv.URL, "token")
}

func TestClient_SystemInfo(t *testing.T) {
	c := healthServer(t, http.StatusOK, `{"status":"ok","checks":{"db":"ok"}}`,
		`{"version":"v2.13.9","product":"Nexspence"}`)
	info, err := c.SystemInfo()
	if err != nil {
		t.Fatal(err)
	}
	if !info.Healthy() || info.Checks["db"] != "ok" || info.Version != "v2.13.9" || info.AppName != "Nexspence" {
		t.Errorf("unexpected info: %+v", info)
	}
}

func TestClient_SystemInfo_DegradedNamesTheFailedCheck(t *testing.T) {
	c := healthServer(t, http.StatusServiceUnavailable, `{"status":"degraded","checks":{"db":"error"}}`,
		`{"version":"v2.13.9","product":"Nexspence"}`)
	info, err := c.SystemInfo()
	if err != nil {
		t.Fatal(err)
	}
	if info.Healthy() || info.Status != "degraded" || info.Checks["db"] != "error" {
		t.Errorf("unexpected info: %+v", info)
	}
}

func TestClient_SystemInfo_ServerWithoutVersionEndpoint(t *testing.T) {
	c := healthServer(t, http.StatusOK, `{"status":"ok"}`, "")
	info, err := c.SystemInfo()
	if err != nil {
		t.Fatal(err)
	}
	if !info.Healthy() || info.Version != "" {
		t.Errorf("unexpected info: %+v", info)
	}
}

func TestClient_SystemInfo_NotAHealthAnswer(t *testing.T) {
	// A page with a 200 is not a healthy server.
	if _, err := healthServer(t, 0, "", "").SystemInfo(); err == nil {
		t.Error("expected an error for an HTML page")
	}
	// Neither is a 503 that comes from a proxy in front of the server.
	_, err := healthServer(t, http.StatusServiceUnavailable, "no backend", "").SystemInfo()
	if err == nil || !strings.Contains(err.Error(), "503") {
		t.Errorf("expected the 503 to be reported, got %v", err)
	}
}

func TestClient_HealthCheckPath(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = r.URL.Path }))
	defer srv.Close()
	if err := client.New(srv.URL, "token").HealthCheck(); err != nil {
		t.Fatal(err)
	}
	if got != "/healthz" {
		t.Errorf("path %q, want /healthz", got)
	}
}
