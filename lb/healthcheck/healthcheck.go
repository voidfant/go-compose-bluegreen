package healthcheck

import (
	"fmt"
	"lb/balancer"
	"lb/bluegreen"
	"lb/config"
	"net/http"
	"time"
)

type HealthCheck struct {
	b *balancer.Balancer
}

var (
	healthCheckRetryAttempts = 5
	healthCheckRetryInterval = 2 * time.Second
)

type HealthStatus struct {
	FrontendHealth bool
	BackendHealth  bool
}

type SelectedAddresses struct {
	frontendAddr string
	backendAddr  string
}

func New(b *balancer.Balancer) *HealthCheck {
	return &HealthCheck{b: b}
}

func (h *HealthCheck) SelectAddr(active bool) SelectedAddresses {
	addresses := h.b.GetAddresses()

	addressesMap := map[bluegreen.Color]SelectedAddresses{
		bluegreen.Blue: {
			frontendAddr: addresses.BlueFrontendAddr,
			backendAddr:  addresses.BlueBackendAddr,
		},
		bluegreen.Green: {
			frontendAddr: addresses.GreenFrontendAddr,
			backendAddr:  addresses.GreenBackendAddr,
		},
	}

	selectedColor := h.b.GetActive()
	if !active {
		selectedColor = selectedColor.Opposite()
	}

	return addressesMap[selectedColor]
}

func (h *HealthCheck) CheckHealth(active bool) *HealthStatus {
	cfg := config.Load()
	client := &http.Client{Timeout: 10 * time.Second}
	addresses := h.SelectAddr(active)
	backendHealth, frontendHealth := true, true
	backendResp, err := client.Get(addresses.backendAddr + cfg.BackendHealthSuffix)
	if err != nil {
		backendHealth = false
	} else {
		defer backendResp.Body.Close()
	}
	frontendResp, err := client.Get(addresses.frontendAddr + cfg.FrontendHealthSuffix)
	if err != nil {
		frontendHealth = false
	} else {
		defer frontendResp.Body.Close()
	}

	return &HealthStatus{
		BackendHealth:  backendHealth,
		FrontendHealth: frontendHealth,
	}
}

func (h *HealthCheck) checkHealthWithRetries(active bool) *HealthStatus {
	var health *HealthStatus
	for attempt := 0; attempt < healthCheckRetryAttempts; attempt++ {
		health = h.CheckHealth(active)
		if health.FrontendHealth && health.BackendHealth {
			return health
		}
		if attempt < healthCheckRetryAttempts-1 {
			time.Sleep(healthCheckRetryInterval)
		}
	}
	return health
}

func (h *HealthCheck) WrappedSwitch() (bluegreen.Color, error) {
	health := h.checkHealthWithRetries(false)
	if !health.FrontendHealth || !health.BackendHealth {
		return bluegreen.Error, fmt.Errorf("requested color is not up yet")
	}
	return h.b.Switch()
}

func (h *HealthCheck) WrappedSwitchTo(color bluegreen.Color) error {
	// Have to double-check
	if color != bluegreen.Blue && color != bluegreen.Green {
		return fmt.Errorf("unknown color: %s", color)
	}
	health := h.checkHealthWithRetries(color == h.b.GetActive())
	if !health.FrontendHealth || !health.BackendHealth {
		return fmt.Errorf("requested color is not up yet")
	}
	return h.b.SwitchTo(color)
}
