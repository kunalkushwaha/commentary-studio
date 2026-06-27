package runner

import (
	"context"
	"flag"
	"log"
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
		if reg != nil {
			if sc, found := reg.Get(ctx, req.StreamId); found {
				if sc.PersonaID != "" {
					req.PersonaId = sc.PersonaID
				}
				if sc.Language != "" {
					req.Language = sc.Language
				}
			}
		}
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

// eventLabel is a short human description for logs.
func eventLabel(ev *commentaryv1.Event) string {
	label := ev.Type
	if len(ev.Tags) > 0 {
		label += " " + ev.Tags[0]
	}
	return label
}
