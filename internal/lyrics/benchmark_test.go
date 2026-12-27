package lyrics

import "testing"

func BenchmarkParseTTML(b *testing.B) {
	const fixture = `<tt><body><p begin="0:01.000" end="0:03.000"><span begin="0:01.000" end="0:01.500">Paper </span><span begin="0:01.500" end="0:03.000">sails</span></p></body></tt>`
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = ParseTTML(fixture, 4000)
	}
}
func BenchmarkActive(b *testing.B) {
	lines := make([]Line, 500)
	for i := range lines {
		lines[i].Start = int64(i * 1000)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = Active(lines, int64(i%500)*1000)
	}
}
