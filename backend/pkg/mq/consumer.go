package mq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

// retries is how many times a failed event is retried, each from its own topic, before it's dead-lettered.
const retries = 3

// backoff is how long retry-1 waits before trying an event again; each later retry waits backoffFactor times as long
// (1s, 10s, 100s), plus up to 50% random jitter.
var backoff = time.Second

const backoffFactor = 10

// Handler handles one event, given its ID and raw JSON to decode. The ID is the same on every delivery and retry of the
// event ("" if the record has none), so a handler can use it to act once on an event it's given twice. A returned
// error sends it through the retry topics, then dead-letters it.
type Handler func(ctx context.Context, eventID string, event []byte) error

// consumer holds what handle needs to route an event that fails.
type consumer struct {
	group    string
	handlers map[string]Handler
	retry    []string // retry[n-1] is the retry-n topic
	dlq      string   // where events go after the last retry, or straight away if they can't be handled at all
}

// newConsumer names the retry and dead-letter topics for group on topic, e.g. "notifications.notification.retry-1".
// They're per group, so replaying them only reaches the group that failed the event.
func newConsumer(group string, topic string, handlers map[string]Handler) consumer {
	c := consumer{group: group, handlers: handlers, dlq: topic + "." + group + ".dlq"}
	for n := 1; n <= retries; n++ {
		c.retry = append(c.retry, fmt.Sprintf("%s.%s.retry-%d", topic, group, n))
	}
	return c
}

// Consume runs the handler matching each event's "type" field for every event on topic, until ctx is cancelled.
// Run it in its own goroutine, and wait for it to return before exiting. It finishes the events in hand, then commits.
// Takes the shutdown context, the consumer group (one per service, shared by all its instances so each event is handled
// once), the topic, and a handler per event type; returns nothing, logging failures.
// A failed event moves to retry-1, retry-2, retry-3, then the dead-letter topic. Each retry topic has its own consumer
// that waits out that topic's delay, so a failing event never holds up the main topic.
func Consume(ctx context.Context, group string, topic string, handlers map[string]Handler) {
	c := newConsumer(group, topic, handlers)
	var wg sync.WaitGroup
	wg.Go(func() { poll(ctx, group, topic, func(r *kgo.Record) { c.handle(r, 0) }) })
	// n and delay are fresh variables each iteration, so every goroutine keeps its own.
	for n, delay := 1, backoff; n <= retries; n, delay = n+1, delay*backoffFactor {
		wg.Go(func() {
			poll(ctx, fmt.Sprintf("%s.retry-%d", group, n), c.retry[n-1], func(r *kgo.Record) {
				// Up to +50% jitter, so a burst of events that failed together (e.g. a dependency outage) doesn't retry
				// all at once. Events are still handled in arrival order, since this topic is read one record at a time.
				wait := delay + rand.N(delay/2+1)
				select {
				case <-time.After(time.Until(r.Timestamp.Add(wait))):
				case <-ctx.Done(): // shutting down: try now rather than hold up exit; a failure still moves on to the next topic
				}
				c.handle(r, n)
			})
		})
	}
	wg.Wait()
}

// poll runs each on every record of topic, read as group, until ctx is cancelled. Takes the shutdown context, the group,
// the topic and the per-record func; returns nothing, logging failures.
// Each record is marked once handled, and only marked records are committed (every 5s and on Close), so an event cut
// off by a crash or left unhandled at shutdown is read again on restart.
func poll(ctx context.Context, group string, topic string, each func(*kgo.Record)) {
	cl, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.AllowAutoTopicCreation(),
		kgo.ConsumerGroup(group),
		kgo.ConsumeTopics(topic),
		kgo.AutoCommitMarks(),
	)
	if err != nil {
		log.Printf("kafka consumer %s: %v", group, err)
		return
	}
	defer cl.Close() // leaves the group and commits the marked records

	for {
		fetches := cl.PollFetches(ctx)
		if fetches.IsClientClosed() {
			return
		}
		fetches.EachError(func(t string, p int32, err error) {
			if !errors.Is(err, context.Canceled) { // the shutdown signal, not a failure
				log.Printf("kafka consumer %s: %s/%d: %v", group, t, p, err)
			}
		})
		fetches.EachRecord(func(r *kgo.Record) {
			if ctx.Err() != nil {
				return // shutting down: left unmarked, so it's read again on the next start
			}
			each(r)
			cl.MarkCommitRecords(r)
		})
		if ctx.Err() != nil {
			return
		}
	}
}

// handle runs the handler for r's event type once. Takes the record and its stage: 0 from the main topic, n from retry-n.
// A failure forwards it to the next retry topic, or the dead-letter topic after the last; bad JSON and unknown types
// go straight to the dead-letter topic.
func (c consumer) handle(r *kgo.Record, stage int) {
	var e struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(r.Value, &e); err != nil {
		c.forward(r, c.dlq, fmt.Errorf("bad event: %w", err))
		return
	}
	h, ok := c.handlers[e.Type]
	if !ok {
		c.forward(r, c.dlq, fmt.Errorf("no handler for event type %q", e.Type))
		return
	}

	// context.Background, not the shutdown context: shutdown waits for this event, so it shouldn't cut it short.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := h(ctx, eventID(r), r.Value)
	if err == nil {
		return
	}
	if stage < len(c.retry) {
		c.forward(r, c.retry[stage], err)
	} else {
		c.forward(r, c.dlq, err)
	}
}

// eventID returns r's event_id header: Debezium sets it to the outbox row's ID (see debezium/outbox.json), and forward
// copies it onto retries. Returns "" if r has none.
func eventID(r *kgo.Record) string {
	for _, h := range r.Headers {
		if h.Key == "event_id" {
			return string(h.Value)
		}
	}
	return ""
}

// forward copies r to topic with the reason in an "error" header, and waits for the write, since r's offset is committed
// after. The copy gets a fresh timestamp, which the retry consumers time their delay from.
// Takes the record, the topic and the reason; returns nothing, logging and dropping the event if the write fails.
func (c consumer) forward(r *kgo.Record, topic string, reason error) {
	log.Printf("kafka consumer %s: offset %d to %s: %v", c.group, r.Offset, topic, reason)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	headers := slices.DeleteFunc(slices.Clone(r.Headers), func(h kgo.RecordHeader) bool { return h.Key == "error" })
	fwd := &kgo.Record{
		Topic:   topic,
		Key:     r.Key,
		Value:   r.Value,
		Headers: append(headers, kgo.RecordHeader{Key: "error", Value: []byte(reason.Error())}),
	}
	if err := Produce(ctx, fwd); err != nil {
		log.Printf("kafka consumer %s: write to %s failed, offset %d dropped: %v", c.group, topic, r.Offset, err)
	}
}
