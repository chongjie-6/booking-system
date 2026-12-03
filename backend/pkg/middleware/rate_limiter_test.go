package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// TestRateLimiterWithoutRedis checks a limit still holds while Redis is unreachable, so an outage doesn't open login to
// unlimited password guessing: each key's bucket is kept in process, and one that runs out gets 429 while another doesn't.
func TestRateLimiterWithoutRedis(t *testing.T) {
	down := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", DialTimeout: 50 * time.Millisecond, DialerRetries: 1, MaxRetries: -1})
	limiter := NewTokenBucket(TokenBucketConfig{Client: down, Capacity: 2, RefillRate: 1, RefillInterval: time.Minute})
	h := RateLimiterMiddleware(limiter, func(r *http.Request) string { return r.URL.Path }, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	status := func(path string) int {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, path, nil))
		return w.Code
	}
	for i, want := range []int{http.StatusOK, http.StatusOK, http.StatusTooManyRequests} {
		if got := status("/login"); got != want {
			t.Fatalf("request %d = %d, want %d", i+1, got, want)
		}
	}
	if got := status("/other"); got != http.StatusOK {
		t.Fatalf("another key = %d, want 200", got)
	}
}
