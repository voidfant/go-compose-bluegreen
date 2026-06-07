package api

import (
	"encoding/json"
	"fmt"
	"lb/balancer"
	"lb/bluegreen"
	"lb/healthcheck"
	"net/http"
	"time"
)

type ControlAPI struct {
	b *balancer.Balancer
	h *healthcheck.HealthCheck
}

type HealthPayload struct {
	Active bool `json:"active"`
}

func New(b *balancer.Balancer, h *healthcheck.HealthCheck) *ControlAPI {
	return &ControlAPI{
		b: b,
		h: h,
	}
}

func (a *ControlAPI) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/switch", a.handleSwitch)
	mux.HandleFunc("/switch/{color}", a.handleSwtichTo)
	mux.HandleFunc("/status", a.handleStatus)
	mux.HandleFunc("/health", a.handleSelfHealth)
	mux.HandleFunc("/health/{active}", a.handleHealth)
	mux.HandleFunc("/drain/{color}", a.handleDrain)
}

func (a *ControlAPI) handleSelfHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "use GET", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}
}

func (a *ControlAPI) handleDrain(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "use GET", http.StatusMethodNotAllowed)
		return
	}
	color, err := bluegreen.ParseColor(r.PathValue("color"))
	if err != nil {
		errMsg := fmt.Sprintf("%s", err)
		http.Error(w, errMsg, http.StatusBadRequest)
		return
	}
	timeout := 30 * time.Second
	if t := r.URL.Query().Get("timeout"); t != "" {
		if d, err := time.ParseDuration(t); err == nil {
			timeout = d
		}
	}

	drained := a.b.Drained(color)
	select {
	case <-drained:
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]any{
			"color":   color.String(),
			"drained": true,
		})
	case <-time.After(timeout):
		w.WriteHeader(http.StatusGatewayTimeout)
		json.NewEncoder(w).Encode(map[string]any{
			"color":   color.String(),
			"drained": false,
			"warning": "timeout waiting for drain",
		})
	}
}

func (a *ControlAPI) handleSwitch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "use POST", http.StatusMethodNotAllowed)
		return
	}
	newActive, err := a.h.WrappedSwitch()
	if err != nil {
		errMsg := fmt.Sprintf("%s", err)
		http.Error(w, errMsg, http.StatusBadRequest)
		return
	}
	json.NewEncoder(w).Encode(map[string]string{
		"switched_to": newActive.String(),
	})
}

func (a *ControlAPI) handleSwtichTo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "use POST", http.StatusMethodNotAllowed)
		return
	}
	color, err := bluegreen.ParseColor(r.PathValue("color"))
	if err != nil {
		errMsg := fmt.Sprintf("%s", err)
		http.Error(w, errMsg, http.StatusBadRequest)
		return
	}
	if err = a.h.WrappedSwitchTo(color); err != nil {
		errMsg := fmt.Sprintf("Error during switch: %s", err)
		http.Error(w, errMsg, http.StatusInternalServerError)
		return
	}
	json.NewEncoder(w).Encode(map[string]string{
		"switched_to": color.String(),
	})
}

func (a *ControlAPI) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "use GET", http.StatusMethodNotAllowed)
		return
	}
	if err := json.NewEncoder(w).Encode(a.b.Status()); err != nil {
		http.Error(w, "Error during status processing", http.StatusInternalServerError)
		return
	}
}

func (a *ControlAPI) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "use GET", http.StatusMethodNotAllowed)
		return
	}
	var active bool
	activeStr := r.PathValue("active")
	if activeStr == "active" {
		active = true
	} else if activeStr == "inactive" {
		active = false
	} else {
		http.Error(w, "Wrong activity status", http.StatusBadRequest)
		return
	}

	if err := json.NewEncoder(w).Encode(a.h.CheckHealth(active)); err != nil {
		http.Error(w, "Error during healthcheck processing", http.StatusInternalServerError)
		return
	}
}
