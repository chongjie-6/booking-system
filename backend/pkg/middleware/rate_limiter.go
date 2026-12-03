package middleware

import (
	"booking-system/pkg/rdb"
	"booking-system/pkg/response"
	"context"
	"fmt"
	"log"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// tokenBucketScript is the canonical Lua script for atomic token bucket operations.
// All language implementations use this exact script for behavioral consistency.
const tokenBucketScript = `
local key = KEYS[1]
local capacity = tonumber(ARGV[1])
local refill_rate = tonumber(ARGV[2])
local refill_interval = tonumber(ARGV[3])
local now = tonumber(ARGV[4])

-- Get current state or initialize
local bucket = redis.call('HMGET', key, 'tokens', 'last_refill')
local tokens = tonumber(bucket[1])
local last_refill = tonumber(bucket[2])

-- Initialize if this is the first request
if tokens == nil then
    tokens = capacity
    last_refill = now
end

-- Calculate token refill
local time_passed = now - last_refill
local refills = math.floor(time_passed / refill_interval)

if refills > 0 then
    tokens = math.min(capacity, tokens + (refills * refill_rate))
    last_refill = last_refill + (refills * refill_interval)
end

-- Try to consume a token
local allowed = 0
if tokens >= 1 then
    tokens = tokens - 1
    allowed = 1
end

-- Update state
redis.call('HMSET', key, 'tokens', tokens, 'last_refill', last_refill)

-- Expire once an idle bucket would be full again, which matches a fresh one
redis.call('EXPIRE', key, math.ceil(math.ceil(capacity / refill_rate) * refill_interval))

-- Return result: allowed (1 or 0) and remaining tokens
return {allowed, tokens}
`

var tokenBucket = redis.NewScript(tokenBucketScript)

// TokenBucketConfig holds the configuration for a TokenBucket rate limiter.
type TokenBucketConfig struct {
	// Capacity is the maximum number of tokens in the bucket.
	Capacity int

	// RefillRate is the number of tokens added per refill interval.
	RefillRate float64

	// RefillInterval is the time between refills.
	RefillInterval time.Duration

	// Client is the Redis client to use. Required.
	Client *redis.Client
}

// TokenBucket is a Redis-based token bucket rate limiter.
//
// It maintains a fixed capacity of tokens that refill at a constant rate.
// Each request consumes one token. When the bucket is empty, requests are
// denied until tokens refill.
type TokenBucket struct {
	client         *redis.Client
	capacity       int
	refillRate     float64
	refillInterval float64 // in seconds

	mu    sync.Mutex
	local map[string]localBucket // allowLocal's buckets, used while Redis is unreachable
}

// localBucket is one key's bucket in this process: the tokens left, and when they were last refilled.
type localBucket struct {
	tokens float64
	last   time.Time
}

// maxLocalKeys caps allowLocal's map, so a Redis outage during a flood of new IPs can't run the server out of memory.
const maxLocalKeys = 100_000

// NewTokenBucket creates a TokenBucket limiter; zero fields default to 10 tokens refilled at 1 per second.
// Takes a TokenBucketConfig; returns the *TokenBucket.
func NewTokenBucket(cfg TokenBucketConfig) *TokenBucket {
	if cfg.Capacity == 0 {
		cfg.Capacity = 10
	}
	if cfg.RefillRate == 0 {
		cfg.RefillRate = 1.0
	}
	if cfg.RefillInterval == 0 {
		cfg.RefillInterval = time.Second
	}

	return &TokenBucket{
		client:         cfg.Client,
		capacity:       cfg.Capacity,
		refillRate:     cfg.RefillRate,
		refillInterval: cfg.RefillInterval.Seconds(),
		local:          map[string]localBucket{},
	}
}

// allowLocal is Allow without Redis: the same bucket, kept in this process's memory, so limits like the login one still
// hold while Redis is down, though per instance rather than across them. Takes the key; returns whether the request is
// allowed and the tokens left.
// ponytail: a full map is cleared, refilling every bucket at once; evict idle buckets instead if outages ever see that.
func (tb *TokenBucket) allowLocal(key string) (bool, float64) {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	now := time.Now()
	b, ok := tb.local[key]
	if !ok {
		if len(tb.local) >= maxLocalKeys {
			clear(tb.local)
		}
		b = localBucket{tokens: float64(tb.capacity), last: now}
	}
	// Whole refills only, as in tokenBucketScript.
	if refills := math.Floor(now.Sub(b.last).Seconds() / tb.refillInterval); refills > 0 {
		b.tokens = min(float64(tb.capacity), b.tokens+refills*tb.refillRate)
		b.last = b.last.Add(time.Duration(refills * tb.refillInterval * float64(time.Second)))
	}
	allowed := b.tokens >= 1
	if allowed {
		b.tokens--
	}
	tb.local[key] = b
	return allowed, b.tokens
}

// Allow atomically takes one token from the key's bucket in Redis. Takes a context and the bucket key;
// returns whether the request is allowed, the tokens left, and any Redis error.
func (tb *TokenBucket) Allow(ctx context.Context, key string) (bool, float64, error) {
	now := float64(time.Now().UnixMicro()) / 1e6

	result, err := tokenBucket.Run(ctx, tb.client, []string{key},
		tb.capacity, tb.refillRate, tb.refillInterval, now).Int64Slice()
	if err != nil {
		return false, 0, fmt.Errorf("token bucket eval failed: %w", err)
	}

	allowed := result[0] == 1
	remaining := float64(result[1])

	return allowed, remaining, nil
}

// NewBucket builds the app-wide limiter: bursts of up to 20 requests, refilled at 10 per second.
// Takes nothing; returns the *TokenBucket.
func NewBucket() *TokenBucket {
	return NewTokenBucket(TokenBucketConfig{
		Client:         rdb.Client,
		Capacity:       20,
		RefillRate:     10,
		RefillInterval: time.Second,
	})
}

// RateLimiterMiddleware gives each keyFn(r) value its own bucket and responds 429 once it's empty; if Redis errors, the
// bucket is kept in this process instead (see allowLocal). Takes the limiter, a key function (e.g. ClientIP) and the
// handler to wrap; returns the wrapped handler, which also sets X-RateLimit-* headers.
func RateLimiterMiddleware(limiter *TokenBucket, keyFn func(*http.Request) string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := keyFn(r)
		allowed, remaining, err := limiter.Allow(r.Context(), key)
		if err != nil {
			log.Printf("rate limiter counting in process: %v", err)
			allowed, remaining = limiter.allowLocal(key)
		}

		h := w.Header()
		h.Set("X-RateLimit-Limit", strconv.Itoa(limiter.capacity))
		h.Set("X-RateLimit-Remaining", strconv.FormatFloat(remaining, 'f', 0, 64))
		h.Set("X-RateLimit-Reset", strconv.FormatInt(
			time.Now().Add(time.Duration(limiter.refillInterval*float64(time.Second))).Unix(), 10))

		if !allowed {
			h.Set("Retry-After", strconv.Itoa(int(math.Ceil(limiter.refillInterval)))) // seconds until the next token
			response.Error(w, response.ErrTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}
