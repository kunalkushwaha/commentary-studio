package runner

import (
	"context"
	"flag"
	"log"

	"github.com/kunalkushwaha/commentary-studio/spine/internal/busio"
	"github.com/kunalkushwaha/commentary-studio/spine/internal/config"
	"github.com/kunalkushwaha/commentary-studio/spine/internal/pacer"
	commentaryv1 "github.com/kunalkushwaha/commentary-studio/spine/internal/pb/commentary/v1"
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
		Phase0SingleTier:  true,
	})

	log.Printf("pace: consuming %s -> %s (floor=%.2f persona=%s)",
		cfg.TopicEvents, cfg.TopicBeats, cfg.SignificanceFloor, cfg.DefaultPersonaID)

	var beats, skipped int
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
			skipped++
			return nil
		}
		if err := prod.Publish(ctx, cfg.TopicBeats, req.StreamId, req); err != nil {
			return err
		}
		beats++
		log.Printf("pace: beat %s tier=%s sig=%.2f (%s)",
			req.RequestId, req.Tier, req.Significance, eventLabel(ev))
		return nil
	})
	log.Printf("pace stopped: beats=%d skipped=%d", beats, skipped)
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
