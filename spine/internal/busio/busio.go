// Package busio wraps the Kafka/Redpanda client (franz-go) for the spine,
// providing thin typed producer/consumer helpers over the protobuf-encoded
// Event / GenerationRequest / Beat messages. Records are keyed by stream_id so
// each match preserves ordering (docs/topics.md).
package busio

import (
	"context"
	"fmt"

	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"
)

// Producer publishes protobuf messages to a topic, keyed by stream_id.
type Producer struct {
	cl *kgo.Client
}

// NewProducer connects an idempotent producer to the given brokers.
func NewProducer(brokers []string) (*Producer, error) {
	cl, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ProducerLinger(0), // low-latency over throughput (tech-stack doc)
		// gzip is decodable by every client (Go/Python/TS) with no extra native
		// deps, unlike franz-go's snappy default — keeps the seams portable.
		kgo.ProducerBatchCompression(kgo.GzipCompression()),
	)
	if err != nil {
		return nil, fmt.Errorf("busio: new producer: %w", err)
	}
	return &Producer{cl: cl}, nil
}

// Publish marshals msg and produces it to topic with key. It blocks until the
// broker acknowledges, so callers get back-pressure and delivery errors.
func (p *Producer) Publish(ctx context.Context, topic, key string, msg proto.Message) error {
	b, err := proto.Marshal(msg)
	if err != nil {
		return fmt.Errorf("busio: marshal: %w", err)
	}
	rec := &kgo.Record{Topic: topic, Key: []byte(key), Value: b}
	if err := p.cl.ProduceSync(ctx, rec).FirstErr(); err != nil {
		return fmt.Errorf("busio: produce to %s: %w", topic, err)
	}
	return nil
}

// Close flushes and shuts down the producer.
func (p *Producer) Close() { p.cl.Close() }

// Consumer reads records from one or more topics as a consumer group.
type Consumer struct {
	cl *kgo.Client
}

// NewConsumer joins group on the given topics, starting at the earliest offset
// for a fresh group (so a replay isn't missed).
func NewConsumer(brokers []string, group string, topics ...string) (*Consumer, error) {
	cl, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ConsumerGroup(group),
		kgo.ConsumeTopics(topics...),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
	)
	if err != nil {
		return nil, fmt.Errorf("busio: new consumer: %w", err)
	}
	return &Consumer{cl: cl}, nil
}

// Record is a decoded message handed to a Consumer callback.
type Record struct {
	Topic string
	Key   string
	Value []byte
}

// Poll fetches the next batch and invokes fn for each record. It returns on
// ctx cancellation. Offsets are committed automatically by the group client.
func (c *Consumer) Poll(ctx context.Context, fn func(Record) error) error {
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		fetches := c.cl.PollFetches(ctx)
		if errs := fetches.Errors(); len(errs) > 0 {
			// ctx cancellation surfaces here as an error; treat as clean stop.
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("busio: poll: %v", errs[0].Err)
		}
		var cbErr error
		fetches.EachRecord(func(r *kgo.Record) {
			if cbErr != nil {
				return
			}
			cbErr = fn(Record{Topic: r.Topic, Key: string(r.Key), Value: r.Value})
		})
		if cbErr != nil {
			return cbErr
		}
	}
}

// Close shuts down the consumer.
func (c *Consumer) Close() { c.cl.Close() }
