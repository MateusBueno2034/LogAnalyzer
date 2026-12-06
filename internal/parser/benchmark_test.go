package parser

import "testing"

func BenchmarkParse(b *testing.B) {
	for _, sample := range []struct{ name, line string }{
		{"Text", "2026-12-06T12:00:00Z WARN connection refused"},
		{"JSON", `{"time":"2026-12-06T12:00:00Z","level":"ERROR","msg":"timeout"}`},
		{"HTTP", `192.0.2.10 - - [06/Dec/2026:12:00:00 +0000] "GET /status HTTP/1.1" 503 256`},
	} {
		b.Run(sample.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_ = Parse(sample.line, Auto)
			}
		})
	}
}
