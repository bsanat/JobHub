package handlers

import (
	"context"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// RateLimiter counts attempts shared by every copy of the API.
type RateLimiter interface {
	Hit(ctx context.Context, key string, limit int, window time.Duration) (bool, time.Duration, error)
}

// limiter allows n actions per key per window. With a shared store it counts
// in the database; without one (tests, a store error) it counts in memory.
type limiter struct {
	name   string
	n      int
	window time.Duration
	store  RateLimiter
	logger *slog.Logger

	mu    sync.Mutex
	start time.Time
	seen  map[string]int
}

func (l *limiter) hit(ctx context.Context, key string) (bool, time.Duration) {
	if l.store != nil {
		ok, retry, err := l.store.Hit(ctx, l.name+":"+key, l.n, l.window)
		if err == nil {
			return ok, retry
		}
		if l.logger != nil {
			l.logger.Error("rate limit store failed", "limit", l.name, "error", err)
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if time.Since(l.start) > l.window || l.seen == nil {
		l.start, l.seen = time.Now(), map[string]int{}
	}
	l.seen[key]++
	return l.seen[key] <= l.n, l.window - time.Since(l.start)
}

func (l *limiter) allow(key string) bool {
	ok, _ := l.hit(context.Background(), key)
	return ok
}

// tooMany answers 429 with Retry-After and reports whether it did.
func (l *limiter) tooMany(c *gin.Context, key string) bool {
	ok, retry := l.hit(c.Request.Context(), key)
	if ok {
		return false
	}
	c.Header("Retry-After", strconv.Itoa(int(math.Ceil(max(retry, time.Second).Seconds()))))
	c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": gin.H{"code": "TOO_MANY_ATTEMPTS", "message": "Too many attempts. Try again later."}})
	return true
}
