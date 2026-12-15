package cmd

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/nexspence/nxs/internal/client"
	"github.com/nexspence/nxs/internal/output"
)

// The exit status comes from the returned error, so an unhealthy or
// unreachable server has to produce one.
func TestShowHealth_ReturnsErrorUnlessHealthy(t *testing.T) {
	oldClient, oldPrinter := nxsClient, printer
	t.Cleanup(func() { nxsClient, printer = oldClient, oldPrinter })
	printer = output.NewPrinter(false, true)

	for _, tc := range []struct {
		name    string
		code    int
		body    string
		wantErr bool
	}{
		{"ok", http.StatusOK, `{"status":"ok"}`, false},
		{"degraded", http.StatusServiceUnavailable, `{"status":"degraded","checks":{"db":"error"}}`, true},
		{"html page", http.StatusOK, `<!DOCTYPE html>`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.code)
				w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			nxsClient = client.New(srv.URL, "token")
			if err := showHealth(); (err != nil) != tc.wantErr {
				t.Errorf("err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}
