package money

import "testing"

func BenchmarkToCentsAndAdd(b *testing.B) {
	a, c := 125000.45, 74999.55
	var res float64
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res = Add(a, c)
	}
	_ = res
}
