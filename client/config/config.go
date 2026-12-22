package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	BaseUrl    string
	Dump       bool
	Timeout    time.Duration
	ServerPort string
	DataFile   string
}

func Load() Config {
	cfg := Config{
		BaseUrl:    envOrDefault("DEMO_API_BASE_URL", "http://localhost:8085"),
		ServerPort: envOrDefault("PORT", "8080"),
		DataFile:   envOrDefault("DATA_FILE", "data.json"),
		Dump:       false,
		Timeout:    10 * time.Second,
	}

	if raw := strings.TrimSpace(os.Getenv("DUMP_HTTP")); raw != "" {
		if v, err := strconv.ParseBool(raw); err == nil {
			cfg.Dump = v
		}
	}

	if raw := strings.TrimSpace(os.Getenv("HTTP_TIMEOUT")); raw != "" {
		if d, err := time.ParseDuration(raw); err == nil && d > 0 {
			cfg.Timeout = d
		}
	}

	return cfg
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
