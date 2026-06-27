// Command spine is the Go real-time spine for Commentary Studio: ingest,
// adapter, state, significance, pacer, and delivery (TASKS.md P0-SPINE). For
// Phase 0 it ships as one binary with subcommands; stages split into separate
// services later without touching the protobuf seams.
//
// Usage:
//
//	spine ingest --file data/match.jsonl   # map raw records -> cs.events
//	spine pace                             # consume cs.events -> cs.beats
//	spine deliver                          # consume cs.beats.rendered -> SSE
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/kunalkushwaha/commentary-studio/spine/internal/config"
	"github.com/kunalkushwaha/commentary-studio/spine/internal/runner"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg := config.Load()
	cmd := os.Args[1]
	args := os.Args[2:]

	var err error
	switch cmd {
	case "ingest":
		err = runner.Ingest(ctx, cfg, args)
	case "ingest-serve":
		err = runner.IngestServe(ctx, cfg, args)
	case "feedsim":
		err = runner.Feedsim(ctx, cfg, args)
	case "pace":
		err = runner.Pace(ctx, cfg, args)
	case "deliver":
		err = runner.Deliver(ctx, cfg, args)
	case "-h", "--help", "help":
		usage()
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", cmd)
		usage()
		os.Exit(2)
	}

	if err != nil && ctx.Err() == nil {
		fmt.Fprintf(os.Stderr, "spine %s: %v\n", cmd, err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `commentary-studio spine

Commands:
  ingest        Map raw records from a file to canonical Events on cs.events
  ingest-serve  Run a live push endpoint (POST /ingest/{domain}) -> cs.events
  feedsim       Simulate a live provider: replay a match file into ingest-serve
  pace      Consume cs.events; update state, score, emit GenerationRequests
  deliver   Consume cs.beats.rendered; stream text+audio over SSE

Run "spine <command> -h" for command flags.
`)
}
