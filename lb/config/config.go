package config

import "os"

type Config struct {
	ProxyPort            string
	ControlPort          string
	BlueBackendAddr      string
	BlueFrontendAddr     string
	GreenBackendAddr     string
	GreenFrontendAddr    string
	FrontendHealthSuffix string
	BackendHealthSuffix  string
}

func Load() Config {
	return Config{
		ProxyPort:            getEnv("PROXY_PORT", ":8080"),
		ControlPort:          getEnv("CONTROL_PORT", ":9090"),
		BlueBackendAddr:      getEnv("BACKEND_BLUE_ADDR", "http://backend-blue:8000"),
		GreenBackendAddr:     getEnv("BACKEND_GREEN_ADDR", "http://backend-green:8000"),
		BlueFrontendAddr:     getEnv("FRONTEND_BLUE_ADDR", "http://frontend-blue:3000"),
		GreenFrontendAddr:    getEnv("FRONTEND_GREEN_ADDR", "http://frontend-green:3000"),
		FrontendHealthSuffix: getEnv("FRONTEND_HEALTH_SUFFIX", "/health"),
		BackendHealthSuffix:  getEnv("BACKEND_HEALTH_SUFFIX", "/api/health"),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
