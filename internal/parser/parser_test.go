package parser

import "testing"

func TestFormats(t *testing.T) {
	for _, tc := range []struct {
		raw     string
		format  Format
		level   string
		status  int
		problem bool
	}{
		{"2026-12-06 10:20:23 [warning] repeat", Text, "WARN", 0, false},
		{"2026-12-06T12:00:00Z FATAL panic", Text, "FATAL", 0, false},
		{"2026-12-06T12:00:00-0300 INFO offset", Text, "INFO", 0, false},
		{"2026-12-06T12:00:00Z CUSTOM sample", Text, "Desconhecido", 0, false},
		{"2026-99-06T12:00:00Z DEBUG sample", Text, "DEBUG", 0, true},
		{"{\"level\":\"trace\"}", JSON, "TRACE", 0, false},
		{"{\"severity\":\"debug\"}", JSON, "DEBUG", 0, false},
		{"{\"level\":\"info\",\"status_code\":201}", JSON, "INFO", 201, false},
		{"{", JSON, "Desconhecido", 0, true},
		{"192.0.2.2 - - [06/Dec/2026:10:20:23 -0300] \"GET / HTTP/1.1\" 503 12", HTTP, "ERROR", 503, false},
		{"unrecognized", Auto, "Desconhecido", 0, true},
	} {
		r := Parse(tc.raw, Auto)
		if Detect(tc.raw) != tc.format || r.Raw != tc.raw || r.Level != tc.level || r.HTTPStatus != tc.status || (r.Problem != "") != tc.problem {
			t.Errorf("%q: %+v", tc.raw, r)
		}
	}
}
