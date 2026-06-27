package runner

import (
	"context"
	"flag"
	"log"
	"sync"
	"time"

	"github.com/kunalkushwaha/commentary-studio/spine/internal/busio"
	"github.com/kunalkushwaha/commentary-studio/spine/internal/config"
	"github.com/kunalkushwaha/commentary-studio/spine/internal/metrics"
	"github.com/kunalkushwaha/commentary-studio/spine/internal/pacer"
	commentaryv1 "github.com/kunalkushwaha/commentary-studio/spine/internal/pb/commentary/v1"
	"github.com/kunalkushwaha/commentary-studio/spine/internal/registry"
	"github.com/kunalkushwaha/commentary-studio/spine/internal/significance"
	"github.com/kunalkushwaha/commentary-studio/spine/internal/state"
	"google.golang.org/protobuf/proto"
)

// Pace consumes canonical Events from cs.events, folds them into per-stream
// state, scores significance, and emits GenerationRequests on cs.beats for
// events that earn a beat. (TASKS.md P0-SPINE-6)
func Pace(ctx context.Context, cfg config.Config, args []string) error {
	fs := flag.NewFlagSet("pace", flag.ContinueOnError)
	group := fs.String("group", "spine-pacer", "kafka consumer group")
	if err := fs.Parse(args); err != nil {
		return err
	}

	st, err := state.New(cfg.RedisAddr, cfg.WindowSize)
	if err != nil {
		return err
	}
	defer st.Close()

	prod, err := busio.NewProducer(cfg.KafkaBrokers)
	if err != nil {
		return err
	}
	defer prod.Close()

	cons, err := busio.NewConsumer(cfg.KafkaBrokers, *group, cfg.TopicEvents)
	if err != nil {
		return err
	}
	defer cons.Close()

	p := pacer.New(significance.New(), pacer.Options{
		SignificanceFloor: cfg.SignificanceFloor,
		PersonaID:         cfg.DefaultPersonaID,
		Language:          cfg.DefaultLanguage,
		Phase0SingleTier:  cfg.SingleTier,
		LatencyFloorMs:    uint32(cfg.LatencyFloorMs),
		LatencyCeilMs:     uint32(cfg.LatencyCeilMs),
	})
	sched := pacer.NewScheduler(cfg.PacerMinGap, uint32(cfg.PacerPreemptMargin))
	metrics.Serve(cfg.MetricsAddr)

	// Per-stream registry (multi-tenant): resolve persona/language per stream,
	// falling back to deployment defaults when a stream isn't registered or the
	// registry is unavailable.
	var reg *registry.Registry
	if cfg.PostgresDSN != "" {
		r, pool, err := registry.PostgresRegistry(ctx, cfg.PostgresDSN)
		if err != nil {
			log.Printf("pace: stream registry disabled (%v) — using defaults", err)
		} else {
			reg = r
			defer pool.Close()
			log.Printf("pace: stream registry enabled")
		}
	}

	log.Printf("pace: consuming %s -> %s (floor=%.2f gap=%s preemptMargin=%d, metrics %s)",
		cfg.TopicEvents, cfg.TopicBeats, cfg.SignificanceFloor, cfg.PacerMinGap, cfg.PacerPreemptMargin, cfg.MetricsAddr)

	// Track last activity per stream so the filler loop can spot lulls.
	var actMu sync.Mutex
	lastActivity := map[string]time.Time{}
	touch := func(streamID string) {
		actMu.Lock()
		lastActivity[streamID] = time.Now()
		actMu.Unlock()
	}

	applyRegistry := func(req *commentaryv1.GenerationRequest) {
		if reg == nil {
			return
		}
		if sc, found := reg.Get(ctx, req.StreamId); found {
			if sc.PersonaID != "" {
				req.PersonaId = sc.PersonaID
			}
			if sc.Language != "" {
				req.Language = sc.Language
			}
		}
	}

	if cfg.FillerIdle > 0 {
		go runFiller(ctx, cfg, p, sched, st, prod, &actMu, lastActivity, touch, applyRegistry)
		log.Printf("pace: filler enabled after %s of quiet", cfg.FillerIdle)
	}

	var beats, belowFloor, dropped, preempted int
	err = cons.Poll(ctx, func(rec busio.Record) error {
		ev := &commentaryv1.Event{}
		if err := proto.Unmarshal(rec.Value, ev); err != nil {
			log.Printf("pace: bad event on %s: %v", rec.Topic, err)
			return nil // skip poison record, keep the stream moving
		}

		snap, err := st.Apply(ctx, ev)
		if err != nil {
			return err
		}

		req, ok := p.Plan(ev, snap.State, snap.Window)
		if !ok {
			belowFloor++
			return nil
		}
		// Apply per-stream persona/language from the registry (multi-tenant).
		applyRegistry(req)
		touch(req.StreamId)
		metrics.Significance.Observe(req.Significance)

		// Real-time pacing: decide whether this beat speaks now, barges in, or
		// is dropped so we don't talk over the live action (design §8.5).
		estDur := pacer.EstimateDuration(req.Significance, cfg.BeatBaseDuration, cfg.BeatMaxExtra)
		switch sched.Submit(req.StreamId, req.Priority, estDur, time.Now()) {
		case pacer.Drop:
			dropped++
			metrics.BeatsDropped.Inc()
			log.Printf("pace: drop %s (sig=%.2f) — channel busy with a higher beat", req.RequestId, req.Significance)
			return nil
		case pacer.Preempt:
			preempted++
			metrics.BeatsPreempted.Inc()
			log.Printf("pace: PREEMPT for %s (sig=%.2f, %s)", req.RequestId, req.Significance, eventLabel(ev))
		}

		if err := prod.Publish(ctx, cfg.TopicBeats, req.StreamId, req); err != nil {
			return err
		}
		beats++
		metrics.BeatsEmitted.WithLabelValues(req.Tier.String()).Inc()
		log.Printf("pace: beat %s tier=%s sig=%.2f (%s)",
			req.RequestId, req.Tier, req.Significance, eventLabel(ev))
		return nil
	})
	log.Printf("pace stopped: emitted=%d preempted=%d dropped=%d belowFloor=%d",
		beats, preempted, dropped, belowFloor)
	return err
}

// runFiller periodically checks for streams that have gone quiet and emits a
// low-priority color beat (design §8.5). Event beats always preempt filler.
func runFiller(
	ctx context.Context, cfg config.Config, p *pacer.Pacer, sched *pacer.Scheduler,
	st *state.Engine, prod *busio.Producer,
	actMu *sync.Mutex, lastActivity map[string]time.Time,
	touch func(string), applyRegistry func(*commentaryv1.GenerationRequest),
) {
	tick := cfg.FillerIdle / 2
	if tick < time.Second {
		tick = time.Second
	}
	t := time.NewTicker(tick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		now := time.Now()
		// Snapshot the quiet streams without holding the lock during I/O.
		var quiet []string
		actMu.Lock()
		for id, last := range lastActivity {
			if now.Sub(last) >= cfg.FillerIdle {
				quiet = append(quiet, id)
			}
		}
		actMu.Unlock()

		for _, id := range quiet {
			snap, err := st.Get(ctx, id)
			if err != nil {
				continue
			}
			req, ok := p.Filler(id, snap.State, snap.Window)
			if !ok {
				continue
			}
			estDur := pacer.EstimateDuration(req.Significance, cfg.BeatBaseDuration, cfg.BeatMaxExtra)
			if sched.Submit(req.StreamId, req.Priority, estDur, time.Now()) == pacer.Drop {
				continue
			}
			applyRegistry(req)
			if err := prod.Publish(ctx, cfg.TopicBeats, req.StreamId, req); err != nil {
				continue
			}
			metrics.BeatsEmitted.WithLabelValues(req.Tier.String()).Inc()
			touch(id) // reset the quiet timer so we don't spam filler
			log.Printf("pace: filler beat for %s", id)
		}
	}
}

// eventLabel is a short human description for logs.
func eventLabel(ev *commentaryv1.Event) string {
	label := ev.Type
	if len(ev.Tags) > 0 {
		label += " " + ev.Tags[0]
	}
	return label
}
