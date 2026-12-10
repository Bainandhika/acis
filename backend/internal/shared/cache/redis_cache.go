package cache

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/Bainandhika/acis/backend/internal/infrastructure/metrics"
	"github.com/redis/go-redis/v9"
)

// RedisCache provides a fail-open JSON Cache-Aside wrapper over Redis.
// Any Redis outage or timeout degrades gracefully to a cache miss without failing requests.
type RedisCache struct {
	client redis.Cmdable
}

func NewRedisCache(client redis.Cmdable) *RedisCache {
	return &RedisCache{client: client}
}

// GetJSON reads and unmarshals key into dst. Returns true only on a valid cache hit.
func (c *RedisCache) GetJSON(ctx context.Context, cacheLabel, key string, dst any) bool {
	if c == nil || c.client == nil {
		metrics.RedisCacheMissesTotal.WithLabelValues(cacheLabel).Inc()
		return false
	}

	opCtx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()

	raw, err := c.client.Get(opCtx, key).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			metrics.RedisCacheMissesTotal.WithLabelValues(cacheLabel).Inc()
			return false
		}
		metrics.RedisCacheErrorsTotal.WithLabelValues(cacheLabel).Inc()
		slog.Warn("Redis cache read failed, falling back to PostgreSQL",
			slog.String("cache", cacheLabel),
			slog.String("key", key),
			slog.Any("error", err),
		)
		return false
	}

	if err := json.Unmarshal(raw, dst); err != nil {
		metrics.RedisCacheErrorsTotal.WithLabelValues(cacheLabel).Inc()
		slog.Warn("Redis cached payload corrupted, falling back to PostgreSQL",
			slog.String("cache", cacheLabel),
			slog.String("key", key),
			slog.Any("error", err),
		)
		return false
	}

	metrics.RedisCacheHitsTotal.WithLabelValues(cacheLabel).Inc()
	return true
}

// SetJSON serializes val as JSON with ttl on a best-effort basis.
func (c *RedisCache) SetJSON(ctx context.Context, cacheLabel, key string, val any, ttl time.Duration) {
	if c == nil || c.client == nil {
		return
	}

	raw, err := json.Marshal(val)
	if err != nil {
		metrics.RedisCacheErrorsTotal.WithLabelValues(cacheLabel).Inc()
		return
	}

	opCtx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()

	if err := c.client.Set(opCtx, key, raw, ttl).Err(); err != nil {
		metrics.RedisCacheErrorsTotal.WithLabelValues(cacheLabel).Inc()
		slog.Warn("Redis cache write failed (non-fatal)",
			slog.String("cache", cacheLabel),
			slog.String("key", key),
			slog.Any("error", err),
		)
	}
}

// Delete removes one or more keys on a best-effort basis.
func (c *RedisCache) Delete(ctx context.Context, keys ...string) {
	if c == nil || c.client == nil || len(keys) == 0 {
		return
	}

	opCtx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()

	if err := c.client.Del(opCtx, keys...).Err(); err != nil {
		slog.Warn("Redis cache invalidation failed (non-fatal)",
			slog.Any("keys", keys),
			slog.Any("error", err),
		)
	}
}
