package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	DatabaseURL        string
	HTTPAddr           string
	BuybackRatio       float64
	TransactionTimeout time.Duration
	AdminToken         string
	AdminIPAllowlist   []string
}

func Load() (Config, error) {
	cfg := Config{
		DatabaseURL:        os.Getenv("DATABASE_URL"),
		HTTPAddr:           getEnv("HTTP_ADDR", ":8080"),
		BuybackRatio:       0.70,
		TransactionTimeout: 5 * time.Second,
		AdminToken:         os.Getenv("ADMIN_TOKEN"),
		AdminIPAllowlist:   parseListEnv("ADMIN_IP_ALLOWLIST"),
	}

	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}

	if raw := os.Getenv("BUYBACK_RATIO"); raw != "" {
		value, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return Config{}, fmt.Errorf("parse BUYBACK_RATIO: %w", err)
		}
		cfg.BuybackRatio = value
	}

	if raw := os.Getenv("TX_TIMEOUT"); raw != "" {
		value, err := time.ParseDuration(raw)
		if err != nil {
			return Config{}, fmt.Errorf("parse TX_TIMEOUT: %w", err)
		}
		cfg.TransactionTimeout = value
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}

func parseListEnv(key string) []string {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return nil
	}

	parts := strings.Split(raw, ",")
	values := make([]string, 0, len(parts))
	for _, part := range parts {
		value := strings.TrimSpace(part)
		if value != "" {
			values = append(values, value)
		}
	}
	return values
}
