package auth

import (
	"context"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

type RateLimiter struct {
	redisClient *redis.Client

	mu      sync.Mutex
	buckets map[string][]time.Time
}

func NewRateLimiter(redisClient *redis.Client) *RateLimiter {
	return &RateLimiter{
		redisClient: redisClient,
		buckets:     make(map[string][]time.Time),
	}
}

// Allow checks sliding window limit (uses Redis when configured, else swept in-memory map).
func (l *RateLimiter) Allow(ctx context.Context, key string, limit int, window time.Duration) bool {
	if limit <= 0 {
		return true
	}
	if l.redisClient != nil {
		count, err := l.redisClient.Incr(ctx, "rl:"+key).Result()
		if err == nil {
			if count == 1 {
				_ = l.redisClient.Expire(ctx, "rl:"+key, window).Err()
			}
			return int(count) <= limit
		}
	}

	now := time.Now()
	cutoff := now.Add(-window)

	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.buckets) > 4096 {
		for k, times := range l.buckets {
			if len(times) == 0 || times[len(times)-1].Before(cutoff) {
				delete(l.buckets, k)
			}
		}
	}
	list := l.buckets[key]
	kept := list[:0]
	for _, ts := range list {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= limit {
		l.buckets[key] = kept
		return false
	}
	kept = append(kept, now)
	l.buckets[key] = kept
	return true
}
