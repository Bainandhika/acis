package cache

import (
	"fmt"
	"testing"
	"time"
)

func BenchmarkTokenBucketLimiter_Parallel(b *testing.B) {
	limiter := NewTokenBucketLimiter(1_000_000, 1_000_000, 10*time.Minute)
	defer limiter.Close()

	keys := make([]string, 64)
	for i := range keys {
		keys[i] = fmt.Sprintf("10.0.0.%d", i)
	}

	b.ResetTimer()
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		idx := 0
		for pb.Next() {
			limiter.Allow(keys[idx&63])
			idx++
		}
	})
}
