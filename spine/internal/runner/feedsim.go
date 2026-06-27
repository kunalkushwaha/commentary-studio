package runner

import (
	"bufio"
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/kunalkushwaha/commentary-studio/spine/internal/config"
)

// Feedsim simulates a live data provider: it replays a match file by POSTing
// each record to the live push endpoint (`ingest-serve`) at a wall-clock
// cadence — exercising the real live ingestion path (incl. API-key auth). It
// stands in for an integrator's feed so the v1 live demo runs without a
// specific provider (TASKS.md P1-FEED / P1-EXIT).
func Feedsim(ctx context.Context, _ config.Config, args []string) error {
	fs := flag.NewFlagSet("feedsim", flag.ContinueOnError)
	url := fs.String("url", "http://localhost:8091", "ingest-serve base URL")
	domain := fs.String("domain", "cricket", "domain")
	file := fs.String("file", "", "JSONL match file to replay")
	delay := fs.Duration("delay", 4*time.Second, "delay between events (live cadence)")
	key := fs.String("key", "", "API key (bearer) if auth is enabled")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *file == "" {
		return fmt.Errorf("feedsim: --file is required")
	}

	f, err := os.Open(*file)
	if err != nil {
		return err
	}
	defer f.Close()

	endpoint := fmt.Sprintf("%s/ingest/%s", *url, *domain)
	client := &http.Client{Timeout: 10 * time.Second}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	log.Printf("feedsim: replaying %s -> %s every %s", *file, endpoint, *delay)
	sent := 0
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		body := make([]byte, len(line))
		copy(body, line)
		if err := post(ctx, client, endpoint, *key, body); err != nil {
			log.Printf("feedsim: post failed: %v", err)
		} else {
			sent++
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(*delay):
		}
	}
	log.Printf("feedsim: done, sent=%d", sent)
	return sc.Err()
}

func post(ctx context.Context, client *http.Client, endpoint, key string, body []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return nil
}
