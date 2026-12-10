package cache

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
)

type stubRedisCmdable struct {
	redis.Cmdable
	store  map[string]string
	getErr error
	setErr error
	delErr error
}

func (s *stubRedisCmdable) Get(ctx context.Context, key string) *redis.StringCmd {
	cmd := redis.NewStringCmd(ctx)
	if s.getErr != nil {
		cmd.SetErr(s.getErr)
		return cmd
	}
	v, ok := s.store[key]
	if !ok {
		cmd.SetErr(redis.Nil)
		return cmd
	}
	cmd.SetVal(v)
	return cmd
}

func (s *stubRedisCmdable) Set(ctx context.Context, key string, value interface{}, expiration time.Duration) *redis.StatusCmd {
	cmd := redis.NewStatusCmd(ctx)
	if s.setErr != nil {
		cmd.SetErr(s.setErr)
		return cmd
	}
	switch v := value.(type) {
	case []byte:
		s.store[key] = string(v)
	case string:
		s.store[key] = v
	}
	cmd.SetVal("OK")
	return cmd
}

func (s *stubRedisCmdable) Del(ctx context.Context, keys ...string) *redis.IntCmd {
	cmd := redis.NewIntCmd(ctx)
	if s.delErr != nil {
		cmd.SetErr(s.delErr)
		return cmd
	}
	var removed int64
	for _, k := range keys {
		if _, ok := s.store[k]; ok {
			delete(s.store, k)
			removed++
		}
	}
	cmd.SetVal(removed)
	return cmd
}

func TestRedisCache_HitMissInvalidate(t *testing.T) {
	stub := &stubRedisCmdable{store: make(map[string]string)}
	rc := NewRedisCache(stub)
	ctx := context.Background()

	type payload struct {
		FamilyID string `json:"family_id"`
		Role     string `json:"role"`
	}

	var out payload
	assert.False(t, rc.GetJSON(ctx, "member_ctx", "cache:member_ctx:u1", &out))

	rc.SetJSON(ctx, "member_ctx", "cache:member_ctx:u1", payload{FamilyID: "fam-1", Role: "admin"}, 5*time.Minute)
	assert.True(t, rc.GetJSON(ctx, "member_ctx", "cache:member_ctx:u1", &out))
	assert.Equal(t, "fam-1", out.FamilyID)
	assert.Equal(t, "admin", out.Role)

	rc.Delete(ctx, "cache:member_ctx:u1")
	assert.False(t, rc.GetJSON(ctx, "member_ctx", "cache:member_ctx:u1", &out))
}

func TestRedisCache_FailOpenOnOutageAndCorruptJSON(t *testing.T) {
	ctx := context.Background()
	stub := &stubRedisCmdable{
		store:  map[string]string{"bad": "{not-json"},
		getErr: errors.New("connection refused"),
		setErr: errors.New("connection refused"),
		delErr: errors.New("connection refused"),
	}
	rc := NewRedisCache(stub)

	var out map[string]string
	// Fail-open on connection error
	assert.False(t, rc.GetJSON(ctx, "wallets", "any", &out))
	// Non-fatal on write & delete errors
	rc.SetJSON(ctx, "wallets", "any", map[string]string{"a": "b"}, time.Minute)
	rc.Delete(ctx, "any")

	// Fail-open on corrupt cached JSON
	stub.getErr = nil
	assert.False(t, rc.GetJSON(ctx, "wallets", "bad", &out))

	// Safe when nil
	var nilCache *RedisCache
	assert.False(t, nilCache.GetJSON(ctx, "wallets", "any", &out))
	nilCache.SetJSON(ctx, "wallets", "any", out, time.Minute)
	nilCache.Delete(ctx, "any")
}
