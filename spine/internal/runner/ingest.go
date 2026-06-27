// Package runner holds the entrypoint logic for each spine subcommand, keeping
// cmd/spine/main.go thin.
package runner

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/kunalkushwaha/commentary-studio/spine/internal/adapter"
	"github.com/kunalkushwaha/commentary-studio/spine/internal/busio"
	"github.com/kunalkushwaha/commentary-studio/spine/internal/config"
	"github.com/kunalkushwaha/commentary-studio/spine/internal/ingest"
)

// Ingest maps raw records from a file (or stdin) onto canonical Events and
// publishes them to cs.events. (TASKS.md P0-SPINE-1,2,3)
func Ingest(ctx context.Context, cfg config.Config, args []string) error {
	fs := flag.NewFlagSet("ingest", flag.ContinueOnError)
	file := fs.String("file", "", "JSONL file of raw records (default: stdin)")
	domain := fs.String("domain", "cricket", "domain adapter to use")
	delay := fs.Duration("delay", 0, "delay between records to mimic live cadence, e.g. 2s")
	if err := fs.Parse(args); err != nil {
		return err
	}

	reg := adapter.NewRegistry(adapter.NewCricketAdapter(), adapter.NewFootballAdapter())
	ad := reg.Get(*domain)
	if ad == nil {
		return fmt.Errorf("no adapter for domain %q", *domain)
	}

	in := os.Stdin
	if *file != "" {
		f, err := os.Open(*file)
		if err != nil {
			return err
		}
		defer f.Close()
		in = f
	}

	prod, err := busio.NewProducer(cfg.KafkaBrokers)
	if err != nil {
		return err
	}
	defer prod.Close()

	ing := ingest.New(ad, prod, cfg.TopicEvents)
	ing.Delay = *delay
	log.Printf("ingest: domain=%s topic=%s source=%s delay=%s", *domain, cfg.TopicEvents, srcName(*file), *delay)

	err = ing.ProcessJSONL(ctx, in, func(line int, err error) {
		log.Printf("ingest: line %d: %v", line, err)
	})
	log.Printf("ingest done: mapped=%d dropped=%d dupes=%d invalid=%d",
		ing.Mapped, ing.Dropped, ing.Dupes, ing.Invalid)
	return err
}

func srcName(file string) string {
	if file == "" {
		return "stdin"
	}
	return file
}
