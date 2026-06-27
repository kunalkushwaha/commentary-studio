// Package metrics exposes Prometheus instrumentation for the spine. Per-beat
// latency and pacing counters let us defend the 2–8 s Broadcast budget and see
// how much commentary the pacer is dropping/preempting (tech-stack
// §"Observability"). Each spine process serves /metrics; scrape per component.
package metrics

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	EventsIngested = prometheus.NewCounterVec(
		prometheus.CounterOpts{Name: "cs_events_ingested_total", Help: "Canonical events published to cs.events."},
		[]string{"domain"},
	)
	BeatsEmitted = prometheus.NewCounterVec(
		prometheus.CounterOpts{Name: "cs_beats_emitted_total", Help: "Generation requests emitted by the pacer."},
		[]string{"tier"},
	)
	BeatsDropped = prometheus.NewCounter(
		prometheus.CounterOpts{Name: "cs_beats_dropped_total", Help: "Beats dropped by the pacer (channel busy)."},
	)
	BeatsPreempted = prometheus.NewCounter(
		prometheus.CounterOpts{Name: "cs_beats_preempted_total", Help: "Beats that preempted an in-progress beat."},
	)
	BeatsDelivered = prometheus.NewCounter(
		prometheus.CounterOpts{Name: "cs_beats_delivered_total", Help: "Rendered beats fanned out over SSE."},
	)
	Significance = prometheus.NewHistogram(
		prometheus.HistogramOpts{
			Name:    "cs_significance",
			Help:    "Distribution of event significance scores.",
			Buckets: prometheus.LinearBuckets(0.1, 0.1, 10),
		},
	)
	DeliveryAgeSeconds = prometheus.NewHistogram(
		prometheus.HistogramOpts{
			Name:    "cs_delivery_age_seconds",
			Help:    "Wall-clock age of a beat (created -> delivered); guards the Broadcast budget.",
			Buckets: []float64{0.5, 1, 2, 4, 8, 15, 30},
		},
	)
)

func init() {
	prometheus.MustRegister(
		EventsIngested, BeatsEmitted, BeatsDropped, BeatsPreempted,
		BeatsDelivered, Significance, DeliveryAgeSeconds,
	)
}

// Handler returns the Prometheus scrape handler.
func Handler() http.Handler { return promhttp.Handler() }

// Serve starts a standalone /metrics server (for components without their own
// HTTP server, e.g. the pacer). Non-blocking; logs nothing on its own.
func Serve(addr string) *http.Server {
	mux := http.NewServeMux()
	mux.Handle("/metrics", Handler())
	srv := &http.Server{Addr: addr, Handler: mux}
	go func() { _ = srv.ListenAndServe() }()
	return srv
}
