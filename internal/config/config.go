// Package config loads twelve-factor configuration from the environment.
package config

import (
	"os"
	"strconv"
	"time"
)

// Config is the fully-resolved service configuration.
type Config struct {
	HTTPAddr          string
	LogLevel          string
	HTTPTimeout       time.Duration
	RailTimeout       time.Duration
	ShutdownTimeout   time.Duration
	SettlementWorkers int
	RetryAttempts     int
	BreakerFailures   int
	BreakerCooldown   time.Duration
	RateLimitRPS      float64
	RateLimitBurst    int
	AIProvider        string // "heuristic" | "llm"
}

// Load reads configuration from the environment, applying defaults.
func Load() Config {
	return Config{
		HTTPAddr:          getEnv("MARKETFLOW_HTTP_ADDR", ":8082"),
		LogLevel:          getEnv("MARKETFLOW_LOG_LEVEL", "info"),
		HTTPTimeout:       getEnvDuration("MARKETFLOW_HTTP_TIMEOUT", 15*time.Second),
		RailTimeout:       getEnvDuration("MARKETFLOW_RAIL_TIMEOUT", 2*time.Second),
		ShutdownTimeout:   getEnvDuration("MARKETFLOW_SHUTDOWN_TIMEOUT", 10*time.Second),
		SettlementWorkers: getEnvInt("MARKETFLOW_SETTLEMENT_WORKERS", 8),
		RetryAttempts:     getEnvInt("MARKETFLOW_RETRY_ATTEMPTS", 3),
		BreakerFailures:   getEnvInt("MARKETFLOW_BREAKER_FAILURES", 10),
		BreakerCooldown:   getEnvDuration("MARKETFLOW_BREAKER_COOLDOWN", 5*time.Second),
		RateLimitRPS:      getEnvFloat("MARKETFLOW_RATE_LIMIT_RPS", 1000),
		RateLimitBurst:    getEnvInt("MARKETFLOW_RATE_LIMIT_BURST", 500),
		AIProvider:        getEnv("MARKETFLOW_AI_PROVIDER", "heuristic"),
	}
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getEnvInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func getEnvFloat(key string, def float64) float64 {
	if v := os.Getenv(key); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return def
}

func getEnvDuration(key string, def time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return def
}
