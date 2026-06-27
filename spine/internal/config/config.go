// Package config loads spine configuration from the environment. Everything
// that varies by scale, cost, or deployment is a config value with a safe
// default (tech-stack doc §"Configurable operational parameters") — never a
// hardcoded constant — so the same binary runs on a laptop and on GKE.
package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is the full spine configuration.
type Config struct {
	// Kafka / Redpanda
	KafkaBrokers       []string // comma-separated in env
	TopicEvents        string   // canonical Event stream
	TopicBeats         string   // GenerationRequest stream (pacer -> generation)
	TopicBeatsRendered string   // rendered Beat stream (generation -> delivery)

	// Redis (live context / rolling window)
	RedisAddr string

	// Postgres DSN for the per-stream registry (empty disables it → defaults).
	PostgresDSN string

	// RequireAuth gates the tenant-facing HTTP surfaces behind API keys.
	RequireAuth bool

	// Delivery HTTP server (SSE)
	DeliveryAddr string

	// Standalone Prometheus /metrics address for components without their own
	// HTTP server (the pacer). Delivery + ingest-serve expose /metrics on their
	// existing port.
	MetricsAddr string

	// DeliveryBacklog is how many recent beats per stream are replayed to a
	// newly-connected SSE client (catch-up / reconnect).
	DeliveryBacklog int

	// Pacing / scoring defaults (per-stream overridable later)
	WindowSize        int     // recent events kept per stream
	SignificanceFloor float64 // events scoring below this earn no beat
	DefaultPersonaID  string
	DefaultLanguage   string

	// SingleTier pins every beat to one intelligence tier (Light-AI) — the
	// Phase-0 default. Set false to let significance pick across all four tiers
	// (the cost/richness dial; P2 implements the tier behaviors).
	SingleTier bool

	// Real-time pacing (the pacer scheduler)
	PacerMinGap        time.Duration // silence left after a beat
	PacerPreemptMargin int           // priority gap required to barge in
	BeatBaseDuration   time.Duration // estimated floor duration of a beat
	BeatMaxExtra       time.Duration // extra duration a max-significance beat earns
	FillerIdle         time.Duration // emit color commentary after this much quiet (0 = off)

	// Per-beat latency budget band (Broadcast default 2–8 s, design §9)
	LatencyFloorMs int
	LatencyCeilMs  int
}

// Load reads config from the environment, applying defaults.
func Load() Config {
	return Config{
		KafkaBrokers:       splitCSV(env("CS_KAFKA_BROKERS", "localhost:19092")),
		TopicEvents:        env("CS_TOPIC_EVENTS", "cs.events"),
		TopicBeats:         env("CS_TOPIC_BEATS", "cs.beats"),
		TopicBeatsRendered: env("CS_TOPIC_BEATS_RENDERED", "cs.beats.rendered"),
		RedisAddr:          env("CS_REDIS_ADDR", "localhost:6379"),
		PostgresDSN:        env("CS_POSTGRES_DSN", "postgresql://studio:studio@localhost:5432/studio"),
		RequireAuth:        env("CS_REQUIRE_AUTH", "false") == "true",
		DeliveryAddr:       env("CS_DELIVERY_ADDR", ":8090"),
		MetricsAddr:        env("CS_METRICS_ADDR", ":9095"),
		DeliveryBacklog:    envInt("CS_DELIVERY_BACKLOG", 30),
		WindowSize:         envInt("CS_WINDOW_SIZE", 12),
		SignificanceFloor:  envFloat("CS_SIGNIFICANCE_FLOOR", 0.15),
		DefaultPersonaID:   env("CS_DEFAULT_PERSONA", "neutral-en-anchor"),
		DefaultLanguage:    env("CS_DEFAULT_LANGUAGE", "en"),
		SingleTier:         env("CS_SINGLE_TIER", "true") != "false",
		PacerMinGap:        envDur("CS_PACER_MIN_GAP", 800*time.Millisecond),
		PacerPreemptMargin: envInt("CS_PACER_PREEMPT_MARGIN", 25),
		BeatBaseDuration:   envDur("CS_BEAT_BASE_DURATION", 2500*time.Millisecond),
		BeatMaxExtra:       envDur("CS_BEAT_MAX_EXTRA", 4*time.Second),
		FillerIdle:         envDur("CS_FILLER_IDLE", 0),
		LatencyFloorMs:     envInt("CS_LATENCY_FLOOR_MS", 2000),
		LatencyCeilMs:      envInt("CS_LATENCY_CEIL_MS", 8000),
	}
}

func envDur(key string, def time.Duration) time.Duration {
	if v, ok := os.LookupEnv(key); ok {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return def
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v, ok := os.LookupEnv(key); ok {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func envFloat(key string, def float64) float64 {
	if v, ok := os.LookupEnv(key); ok {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return def
}

func splitCSV(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
