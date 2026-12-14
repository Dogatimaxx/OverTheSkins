// Package config reads settings from environment variables.
package config

import (
	"os"
	"runtime"
	"strconv"
	"strings"
)

type Config struct {
	Addr               string
	Providers          []string // default provider order
	RateLimitPerMinute int      // 0 disables
	RenderConcurrency  int
	RenderMaxQueue     int
	TrustProxy         bool // use the rightmost X-Forwarded-For entry as the client IP
}

func Load() Config {
	conc := max(1, envInt("RENDER_MAX_CONCURRENCY", runtime.NumCPU()))
	c := Config{
		Addr:               ":" + env("PORT", "8080"),
		Providers:          split(env("PROVIDERS", "mojang,elyby,skmedix,tlauncher,drasl,blessingskin,littleskin")),
		RateLimitPerMinute: envInt("RATE_LIMIT_PER_MINUTE", 120),
		RenderConcurrency:  conc,
		RenderMaxQueue:     max(1, envInt("RENDER_MAX_QUEUE", conc*16)),
		TrustProxy:         env("TRUST_PROXY", "true") != "false",
	}
	return c
}

func split(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func envInt(k string, d int) int {
	if v, err := strconv.Atoi(os.Getenv(k)); err == nil {
		return v
	}
	return d
}
