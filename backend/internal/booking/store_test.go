package booking

import (
	"booking-system/pkg/rdb"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// connectRedis connects to the Redis in addr, or skips the test if addr is "". Once an address is given, as in CI, a
// Redis that doesn't answer fails the test, so the hold checks can't be skipped unnoticed.
func connectRedis(t *testing.T, addr string) {
	t.Helper()
	if addr == "" {
		t.Skip("REDIS_ADDRESS not set")
	}
	t.Setenv("REDIS_ADDRESS", addr)
	rdb.Connect(context.Background())
	if err := rdb.Client.Ping(context.Background()).Err(); err != nil {
		t.Fatalf("Redis at %s: %v", addr, err)
	}
}

// TestHolds checks seat holds: all-or-nothing between users, refreshable by the holder, released only by the holder,
// one checkout's worth per user, and skipped when Redis is down. All but the last need REDIS_ADDRESS.
func TestHolds(t *testing.T) {
	ctx, addr := context.Background(), os.Getenv("REDIS_ADDRESS")

	t.Setenv("REDIS_ADDRESS", "127.0.0.1:1") // nothing listens here
	rdb.Connect(ctx)
	if err := hold(ctx, "e", "alice", []string{"a"}); err != nil {
		t.Fatalf("hold with Redis down = %v, want nil", err)
	}
	if h := Holders(ctx, "e", []string{"a"}); h != nil {
		t.Fatalf("Holders with Redis down = %v, want nil", h)
	}

	connectRedis(t, addr)
	event, other := "test-"+t.Name(), "test-other-"+t.Name()
	t.Cleanup(func() {
		rdb.Client.Del(ctx, holdKeys(event, []string{"a", "b", "c"})...)
		rdb.Client.Del(ctx, append(holdKeys(other, []string{"x"}), "holds:alice", "holds:bob")...)
	})

	if err := hold(ctx, event, "alice", []string{"a", "b"}); err != nil {
		t.Fatalf("alice hold: %v", err)
	}
	if err := hold(ctx, event, "alice", []string{"a", "b"}); err != nil {
		t.Fatalf("alice re-hold: %v", err)
	}
	if err := hold(ctx, event, "bob", []string{"b", "c"}); !errors.Is(err, errSeatsTaken) {
		t.Fatalf("bob hold over alice = %v, want errSeatsTaken", err)
	}
	if h := Holders(ctx, event, []string{"a", "b", "c"}); !slices.Equal(h, []string{"alice", "alice", ""}) {
		t.Fatalf("Holders = %q, want alice, alice, none (bob's clash must hold nothing)", h)
	}
	release(ctx, event, "bob", []string{"a"})
	release(ctx, event, "alice", []string{"b"})
	if h := Holders(ctx, event, []string{"a", "b"}); !slices.Equal(h, []string{"alice", ""}) {
		t.Fatalf("after releases Holders = %q, want alice, none", h)
	}
	// One checkout at a time: holding seats elsewhere releases the ones held before.
	if err := hold(ctx, other, "alice", []string{"x"}); err != nil {
		t.Fatalf("alice hold at another showing: %v", err)
	}
	if h := Holders(ctx, event, []string{"a"}); !slices.Equal(h, []string{""}) {
		t.Fatalf("first showing's Holders = %q, want none once alice holds seats elsewhere", h)
	}
	if h := Holders(ctx, other, []string{"x"}); !slices.Equal(h, []string{"alice"}) {
		t.Fatalf("other showing's Holders = %q, want alice", h)
	}
}

// TestHoldsExpire checks a hold lapses by itself, so an abandoned checkout gives its seats back, and that holding again
// restarts the clock. Needs REDIS_ADDRESS.
func TestHoldsExpire(t *testing.T) {
	ctx := context.Background()
	connectRedis(t, os.Getenv("REDIS_ADDRESS"))
	event := "test-" + t.Name()
	seat := holdKeys(event, []string{"a"})[0]
	t.Cleanup(func() { rdb.Client.Del(ctx, seat, "holds:alice-expire", "holds:bob-expire") })

	if err := hold(ctx, event, "alice-expire", []string{"a"}); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{seat, "holds:alice-expire"} {
		if ttl := rdb.Client.PTTL(ctx, key).Val(); ttl <= 9*time.Minute || ttl > 10*time.Minute {
			t.Errorf("%s expires in %v, want just under 10 minutes", key, ttl)
		}
	}

	rdb.Client.PExpire(ctx, seat, time.Minute)
	if err := hold(ctx, event, "alice-expire", []string{"a"}); err != nil {
		t.Fatal(err)
	}
	if ttl := rdb.Client.PTTL(ctx, seat).Val(); ttl <= 9*time.Minute {
		t.Errorf("held again, the seat expires in %v, want a fresh 10 minutes", ttl)
	}

	rdb.Client.PExpire(ctx, seat, time.Millisecond)
	time.Sleep(20 * time.Millisecond)
	if err := hold(ctx, event, "bob-expire", []string{"a"}); err != nil {
		t.Errorf("bob holds a lapsed seat = %v, want nil", err)
	}
}

// TestHoldsRace checks that when many people go for overlapping seats at once, exactly one gets them, and the rest are
// left holding nothing. Needs REDIS_ADDRESS.
func TestHoldsRace(t *testing.T) {
	ctx := context.Background()
	connectRedis(t, os.Getenv("REDIS_ADDRESS"))
	const buyers = 50
	event := "test-" + t.Name()
	keys := holdKeys(event, []string{"shared"})
	for i := range buyers {
		keys = append(keys, holdKeys(event, []string{fmt.Sprint("own-", i)})[0], fmt.Sprint("holds:racer-", i))
	}
	t.Cleanup(func() { rdb.Client.Del(ctx, keys...) })

	var won, lost atomic.Int32
	var wg sync.WaitGroup
	for i := range buyers {
		wg.Go(func() {
			switch err := hold(ctx, event, fmt.Sprint("racer-", i), []string{fmt.Sprint("own-", i), "shared"}); {
			case err == nil:
				won.Add(1)
			case errors.Is(err, errSeatsTaken):
				lost.Add(1)
			default:
				t.Errorf("racer %d: %v", i, err)
			}
		})
	}
	wg.Wait()
	if won.Load() != 1 || lost.Load() != buyers-1 {
		t.Errorf("%d won and %d lost, want 1 and %d", won.Load(), lost.Load(), buyers-1)
	}
	held := 0
	for i := range buyers {
		if Holders(ctx, event, []string{fmt.Sprint("own-", i)})[0] != "" {
			held++
		}
	}
	if held != 1 {
		t.Errorf("%d buyers hold their own seat, want only the winner", held)
	}
}
