package main

import (
	"fmt"
	"lb/api"
	"lb/balancer"
	"lb/config"
	"lb/healthcheck"
	"log"
	"net/http"
	"os"
	"time"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(runHealthcheck(os.Args[2:]))
	}

	cfg := config.Load()

	b, err := balancer.New(
		cfg.BlueBackendAddr,
		cfg.BlueFrontendAddr,
		cfg.GreenBackendAddr,
		cfg.GreenFrontendAddr,
	)
	if err != nil {
		log.Fatal(err)
	}

	controlMux := http.NewServeMux()
	healthControl := healthcheck.New(b)
	controlAPI := api.New(b, healthControl)
	controlAPI.RegisterRoutes(controlMux)

	go func() {
		fmt.Printf("Control API: http://localhost%s\n", cfg.ControlPort)
		if err := http.ListenAndServe(cfg.ControlPort, controlMux); err != nil {
			log.Fatal("control server:", err)
		}
	}()

	fmt.Printf("Proxy: http://localhost %s -> active: blue\n", cfg.ProxyPort)
	fmt.Printf("Blue:\n%s\n%s\n", cfg.BlueBackendAddr, cfg.BlueFrontendAddr)
	fmt.Printf("Green:\n%s\n%s\n", cfg.GreenBackendAddr, cfg.GreenFrontendAddr)

	if err := http.ListenAndServe(cfg.ProxyPort, b); err != nil {
		log.Fatal("proxy server:", err)
	}
}

func runHealthcheck(args []string) int {
	healthURL := "http://localhost:8080/health"
	if len(args) > 0 {
		healthURL = args[0]
	}

	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(healthURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "healthcheck failed: %v\n", err)
		return 1
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		fmt.Fprintf(os.Stderr, "healthcheck failed: %s\n", resp.Status)
		return 1
	}
	return 0
}
