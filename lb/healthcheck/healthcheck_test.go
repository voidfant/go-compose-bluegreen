package healthcheck

import (
	"lb/balancer"
	"lb/bluegreen"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCheckHealthHandlesUnavailableServices(t *testing.T) {
	t.Setenv("BACKEND_HEALTH_SUFFIX", "/api/health")
	t.Setenv("FRONTEND_HEALTH_SUFFIX", "/health")

	activeServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer activeServer.Close()

	inactiveServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	inactiveURL := inactiveServer.URL
	inactiveServer.Close()

	b, err := balancer.New(activeServer.URL, activeServer.URL, inactiveURL, inactiveURL)
	if err != nil {
		t.Fatalf("failed to create balancer: %v", err)
	}

	h := New(b)
	status := h.CheckHealth(false)

	if status.BackendHealth || status.FrontendHealth {
		t.Fatalf("expected inactive services to be unhealthy, got backend=%v frontend=%v", status.BackendHealth, status.FrontendHealth)
	}
}

func TestWrappedSwitchToRetriesHealthChecks(t *testing.T) {
	t.Setenv("BACKEND_HEALTH_SUFFIX", "/api/health")
	t.Setenv("FRONTEND_HEALTH_SUFFIX", "/health")
	withHealthCheckRetries(t, 5, 20*time.Millisecond)

	activeServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer activeServer.Close()

	inactiveURL, serverCh, errCh := delayedServerURL(t, 30*time.Millisecond)

	b, err := balancer.New(activeServer.URL, activeServer.URL, inactiveURL, inactiveURL)
	if err != nil {
		t.Fatalf("failed to create balancer: %v", err)
	}

	h := New(b)
	if err := h.WrappedSwitchTo(bluegreen.Green); err != nil {
		t.Fatalf("expected switch to succeed after retry: %v", err)
	}
	if active := b.GetActive(); active != bluegreen.Green {
		t.Fatalf("expected active color green, got %s", active)
	}

	select {
	case server := <-serverCh:
		server.Close()
	case err := <-errCh:
		t.Fatalf("failed to start delayed server: %v", err)
	default:
		t.Fatal("delayed server was not started")
	}
}

func TestWrappedSwitchToFailsAfterRetries(t *testing.T) {
	t.Setenv("BACKEND_HEALTH_SUFFIX", "/api/health")
	t.Setenv("FRONTEND_HEALTH_SUFFIX", "/health")
	withHealthCheckRetries(t, 3, time.Millisecond)

	activeServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer activeServer.Close()

	inactiveURL := unavailableURL(t)
	b, err := balancer.New(activeServer.URL, activeServer.URL, inactiveURL, inactiveURL)
	if err != nil {
		t.Fatalf("failed to create balancer: %v", err)
	}

	h := New(b)
	if err := h.WrappedSwitchTo(bluegreen.Green); err == nil {
		t.Fatal("expected switch to fail after retries")
	}
	if active := b.GetActive(); active != bluegreen.Blue {
		t.Fatalf("expected active color to remain blue, got %s", active)
	}
}

func withHealthCheckRetries(t *testing.T, attempts int, interval time.Duration) {
	t.Helper()

	originalAttempts := healthCheckRetryAttempts
	originalInterval := healthCheckRetryInterval
	healthCheckRetryAttempts = attempts
	healthCheckRetryInterval = interval

	t.Cleanup(func() {
		healthCheckRetryAttempts = originalAttempts
		healthCheckRetryInterval = originalInterval
	})
}

func delayedServerURL(t *testing.T, delay time.Duration) (string, <-chan *httptest.Server, <-chan error) {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to reserve delayed server port: %v", err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatalf("failed to close reserved delayed server port: %v", err)
	}

	serverCh := make(chan *httptest.Server, 1)
	errCh := make(chan error, 1)
	go func() {
		time.Sleep(delay)
		listener, err := net.Listen("tcp", addr)
		if err != nil {
			errCh <- err
			return
		}

		server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		server.Listener = listener
		server.Start()
		serverCh <- server
	}()

	return "http://" + addr, serverCh, errCh
}

func unavailableURL(t *testing.T) string {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to reserve unavailable port: %v", err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatalf("failed to close unavailable port: %v", err)
	}

	return "http://" + addr
}
