package delivery

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/kunalkushwaha/commentary-studio/spine/internal/metrics"
	commentaryv1 "github.com/kunalkushwaha/commentary-studio/spine/internal/pb/commentary/v1"
	"google.golang.org/protobuf/encoding/protojson"
)

// Server exposes the SSE delivery endpoints backed by a Hub.
type Server struct {
	hub *Hub
}

// NewServer builds a delivery Server.
func NewServer(hub *Hub) *Server { return &Server{hub: hub} }

// Handler returns the HTTP routes:
//
//	GET /healthz                  liveness
//	GET /streams/{id}/sse         Server-Sent Events of rendered beats
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprintln(w, "ok")
	})
	mux.HandleFunc("GET /streams/{id}/sse", s.handleSSE)
	mux.Handle("GET /metrics", metrics.Handler())
	return mux
}

var marshaler = protojson.MarshalOptions{EmitUnpopulated: false, UseProtoNames: true}

func (s *Server) handleSSE(w http.ResponseWriter, r *http.Request) {
	streamID := r.PathValue("id")
	if streamID == "" {
		http.Error(w, "missing stream id", http.StatusBadRequest)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	backlog, ch, unsub := s.hub.Subscribe(streamID)
	defer unsub()

	// Tell the client we're live so it can render immediately.
	fmt.Fprintf(w, ": subscribed to %s\n\n", streamID)
	flusher.Flush()

	send := func(beat *commentaryv1.Beat) bool {
		b, err := marshaler.Marshal(beat)
		if err != nil {
			return true
		}
		// Text leads; the SDK aligns audio (audio_ref) to playback.
		if _, err := fmt.Fprintf(w, "event: beat\nid: %s\ndata: %s\n\n", beat.BeatId, b); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}

	// Replay recent beats so a late-connecting client catches up.
	for _, beat := range backlog {
		if !send(beat) {
			return
		}
	}

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case beat, ok := <-ch:
			if !ok {
				return
			}
			if !send(beat) {
				return
			}
		}
	}
}

// Run starts the consumer→hub pump and the HTTP server, blocking until ctx is
// cancelled. consume is a function that delivers each rendered Beat (wired to
// Kafka by the runner; injectable for tests).
func (s *Server) Run(ctx context.Context, addr string, consume func(context.Context, func(*commentaryv1.Beat) error) error) error {
	srv := &http.Server{Addr: addr, Handler: s.Handler()}

	errc := make(chan error, 2)
	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errc <- err
		}
	}()
	go func() {
		errc <- consume(ctx, func(b *commentaryv1.Beat) error {
			s.hub.Broadcast(b)
			return nil
		})
	}()

	select {
	case <-ctx.Done():
	case err := <-errc:
		_ = srv.Close()
		return err
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
