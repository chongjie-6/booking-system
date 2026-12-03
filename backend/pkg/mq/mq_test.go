package mq

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/twmb/franz-go/pkg/kgo"
)

// capture swaps Produce for one that records which topic each write went to, for the length of the test.
func capture(t *testing.T) *[]string {
	var topics []string
	old := Produce
	Produce = func(_ context.Context, r *kgo.Record) error { topics = append(topics, r.Topic); return nil }
	t.Cleanup(func() { Produce = old })
	return &topics
}

// TestHandleDispatch checks that handle routes an event to the handler for its type, with its event_id header, and
// dead-letters unknown types and bad JSON without running a handler.
func TestHandleDispatch(t *testing.T) {
	sent := capture(t)
	type ev struct{ Type, UserID string }
	var got ev
	var gotID string
	c := newConsumer("g", "t", map[string]Handler{
		"a": func(_ context.Context, id string, b []byte) error { gotID = id; return json.Unmarshal(b, &got) },
	})

	c.handle(&kgo.Record{Value: []byte(`{"type":"a","userID":"u1"}`), Headers: []kgo.RecordHeader{{Key: "event_id", Value: []byte("e1")}}}, 0)
	if got.UserID != "u1" || gotID != "e1" || len(*sent) != 0 {
		t.Fatalf("handler for %q got %+v, ID %q, and forwarded to %v; want userID u1, ID e1, nothing forwarded", "a", got, gotID, *sent)
	}

	got = ev{}
	c.handle(&kgo.Record{Value: []byte(`{"type":"b","userID":"u2"}`)}, 0)
	c.handle(&kgo.Record{Value: []byte(`not json`)}, 0)
	if got != (ev{}) {
		t.Fatalf("unknown type or bad JSON reached a handler: %+v", got)
	}
	if want := []string{"t.g.dlq", "t.g.dlq"}; !slices.Equal(*sent, want) {
		t.Fatalf("forwarded to %v, want %v", *sent, want)
	}
}

// TestHandleRetries checks that an event failing at every stage moves through each retry topic, then the dead-letter
// topic, keeping its event ID, so a handler that dedupes on it still does on a retry.
func TestHandleRetries(t *testing.T) {
	var ids []string
	old := Produce
	Produce = func(_ context.Context, r *kgo.Record) error { ids = append(ids, r.Topic+" "+eventID(r)); return nil }
	t.Cleanup(func() { Produce = old })
	c := newConsumer("g", "t", map[string]Handler{"a": func(context.Context, string, []byte) error { return errors.New("down") }})
	for stage := range retries + 1 {
		c.handle(&kgo.Record{Value: []byte(`{"type":"a"}`), Headers: []kgo.RecordHeader{{Key: "event_id", Value: []byte("e1")}}}, stage)
	}
	if want := []string{"t.g.retry-1 e1", "t.g.retry-2 e1", "t.g.retry-3 e1", "t.g.dlq e1"}; !slices.Equal(ids, want) {
		t.Fatalf("forwarded %v, want %v", ids, want)
	}
}
