package runner

import (
	"context"
	"flag"
	"log"

	"time"

	"github.com/kunalkushwaha/commentary-studio/spine/internal/busio"
	"github.com/kunalkushwaha/commentary-studio/spine/internal/config"
	"github.com/kunalkushwaha/commentary-studio/spine/internal/delivery"
	"github.com/kunalkushwaha/commentary-studio/spine/internal/metrics"
	commentaryv1 "github.com/kunalkushwaha/commentary-studio/spine/internal/pb/commentary/v1"
	"google.golang.org/protobuf/proto"
)

// Deliver consumes rendered Beats from cs.beats.rendered and streams them to
// SSE subscribers per stream. (TASKS.md P0-SPINE-7)
func Deliver(ctx context.Context, cfg config.Config, args []string) error {
	fs := flag.NewFlagSet("deliver", flag.ContinueOnError)
	group := fs.String("group", "spine-delivery", "kafka consumer group")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cons, err := busio.NewConsumer(cfg.KafkaBrokers, *group, cfg.TopicBeatsRendered)
	if err != nil {
		return err
	}
	defer cons.Close()

	hub := delivery.NewHub(cfg.DeliveryBacklog)
	srv := delivery.NewServer(hub)

	log.Printf("deliver: SSE on %s/streams/{id}/sse  <- %s", cfg.DeliveryAddr, cfg.TopicBeatsRendered)

	consume := func(ctx context.Context, onBeat func(*commentaryv1.Beat) error) error {
		return cons.Poll(ctx, func(rec busio.Record) error {
			beat := &commentaryv1.Beat{}
			if err := proto.Unmarshal(rec.Value, beat); err != nil {
				log.Printf("deliver: bad beat: %v", err)
				return nil
			}
			metrics.BeatsDelivered.Inc()
			if beat.CreatedTs != nil {
				metrics.DeliveryAgeSeconds.Observe(time.Since(beat.CreatedTs.AsTime()).Seconds())
			}
			log.Printf("deliver: beat %s -> %s (%q)", beat.BeatId, beat.StreamId, beat.Text)
			return onBeat(beat)
		})
	}

	return srv.Run(ctx, cfg.DeliveryAddr, consume)
}
