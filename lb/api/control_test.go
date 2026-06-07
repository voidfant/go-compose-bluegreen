package api

import (
	"lb/balancer"
	"lb/healthcheck"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestControlAPIHealthEndpoint(t *testing.T) {
	b, err := balancer.New(
		"http://127.0.0.1:1",
		"http://127.0.0.1:1",
		"http://127.0.0.1:1",
		"http://127.0.0.1:1",
	)
	if err != nil {
		t.Fatalf("failed to create balancer: %v", err)
	}

	mux := http.NewServeMux()
	New(b, healthcheck.New(b)).RegisterRoutes(mux)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rec.Code)
	}
	if body := rec.Body.String(); body != `{"status":"ok"}` {
		t.Fatalf("unexpected body: %q", body)
	}
}
