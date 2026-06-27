package runner

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"

	"github.com/kunalkushwaha/commentary-studio/spine/internal/adapter"
	"github.com/kunalkushwaha/commentary-studio/spine/internal/auth"
	"github.com/kunalkushwaha/commentary-studio/spine/internal/busio"
	"github.com/kunalkushwaha/commentary-studio/spine/internal/config"
	"github.com/kunalkushwaha/commentary-studio/spine/internal/ingest"
	"github.com/kunalkushwaha/commentary-studio/spine/internal/metrics"
)

// IngestServe runs a provider-agnostic live push endpoint: feeds POST raw
// records (a single JSON object, a JSON array, or NDJSON) to /ingest/{domain}
// and the spine maps + validates + dedups them onto cs.events. This is the
// webhook/websocket "push" input mode (design §8.1, TASKS.md P1-FEED-1), kept
// independent of any specific data provider.
func IngestServe(ctx context.Context, cfg config.Config, args []string) error {
	fs := flag.NewFlagSet("ingest-serve", flag.ContinueOnError)
	addr := fs.String("addr", ":8091", "HTTP listen address for the push endpoint")
	if err := fs.Parse(args); err != nil {
		return err
	}

	prod, err := busio.NewProducer(cfg.KafkaBrokers)
	if err != nil {
		return err
	}
	defer prod.Close()

	reg := adapter.NewRegistry(adapter.NewCricketAdapter(), adapter.NewFootballAdapter())
	// One Ingestor per domain so dedup state (per match) persists across requests.
	ingestors := map[string]*ingest.Ingestor{}
	for _, dom := range []string{"cricket", "football"} {
		ingestors[dom] = ingest.New(reg.Get(dom), prod, cfg.TopicEvents)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintln(w, "ok")
	})
	mux.Handle("GET /metrics", metrics.Handler())
	mux.HandleFunc("POST /ingest/{domain}", func(w http.ResponseWriter, r *http.Request) {
		dom := r.PathValue("domain")
		ing := ingestors[dom]
		if ing == nil {
			http.Error(w, fmt.Sprintf("no adapter for domain %q", dom), http.StatusNotFound)
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		before := stats(ing)
		for _, rec := range splitRecords(body) {
			ev, err := ing.ProcessRecord(r.Context(), rec)
			if err != nil {
				log.Printf("ingest-serve: %s: %v", dom, err)
			} else if ev != nil {
				metrics.EventsIngested.WithLabelValues(dom).Inc()
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(delta(before, stats(ing)))
	})

	var handler http.Handler = mux
	if cfg.RequireAuth {
		authn, err := auth.LoadKeysFromDSN(ctx, cfg.PostgresDSN)
		if err != nil {
			return fmt.Errorf("ingest-serve: auth: %w", err)
		}
		handler = authn.Middleware(mux)
		log.Printf("ingest-serve: API-key auth enabled")
	}

	srv := &http.Server{Addr: *addr, Handler: handler}
	go func() { <-ctx.Done(); _ = srv.Close() }()
	log.Printf("ingest-serve: POST /ingest/{domain} on %s -> %s", *addr, cfg.TopicEvents)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

// splitRecords accepts a single JSON object, a JSON array, or NDJSON and
// returns the individual raw record bytes.
func splitRecords(body []byte) [][]byte {
	for i := 0; i < len(body); i++ {
		switch body[i] {
		case ' ', '\t', '\r', '\n':
			continue
		case '[':
			var arr []json.RawMessage
			if err := json.Unmarshal(body, &arr); err == nil {
				out := make([][]byte, len(arr))
				for i, m := range arr {
					out[i] = m
				}
				return out
			}
			return nil
		}
		break
	}
	// NDJSON (also handles a single object on one line).
	var out [][]byte
	start := 0
	for i := 0; i <= len(body); i++ {
		if i == len(body) || body[i] == '\n' {
			line := trimWS(body[start:i])
			if len(line) > 0 {
				rec := make([]byte, len(line))
				copy(rec, line)
				out = append(out, rec)
			}
			start = i + 1
		}
	}
	return out
}

func trimWS(b []byte) []byte {
	for len(b) > 0 && (b[0] == ' ' || b[0] == '\t' || b[0] == '\r') {
		b = b[1:]
	}
	for len(b) > 0 && (b[len(b)-1] == ' ' || b[len(b)-1] == '\t' || b[len(b)-1] == '\r') {
		b = b[:len(b)-1]
	}
	return b
}

type ingStats struct{ Mapped, Dropped, Dupes, Invalid int }

func stats(in *ingest.Ingestor) ingStats {
	return ingStats{in.Mapped, in.Dropped, in.Dupes, in.Invalid}
}

func delta(a, b ingStats) ingStats {
	return ingStats{b.Mapped - a.Mapped, b.Dropped - a.Dropped, b.Dupes - a.Dupes, b.Invalid - a.Invalid}
}
