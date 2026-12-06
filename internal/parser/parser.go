package parser

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Format string

const (
	Auto Format = "Automático"
	JSON Format = "JSON Lines"
	Text Format = "Texto"
	HTTP Format = "Acesso HTTP"
)

var Levels = [...]string{"TRACE", "DEBUG", "INFO", "WARN", "ERROR", "FATAL", "Desconhecido"}

type Record struct {
	Source     string
	Line       int64
	Raw        string
	Message    string
	Level      string
	Time       time.Time
	HTTPStatus int
	Problem    string
}

var access = regexp.MustCompile(`^\S+ \S+ \S+ \[([^]]+)\] "([^"]*)" ([0-9]{3}) (?:[0-9]+|-)`)
var plain = regexp.MustCompile(`(?i)^\[?(\d{4}-\d\d-\d\d[T ]\d\d:\d\d:\d\d(?:[.,]\d+)?(?:Z|[+-]\d\d:?\d\d)?)\]?\s+\[?([a-z]+)\]?(?:\s*[:|-]\s*|\s+|$)(.*)$`)

func severity(s string) string {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "TRACE":
		return "TRACE"
	case "DEBUG":
		return "DEBUG"
	case "INFO", "INFORMATION":
		return "INFO"
	case "WARN", "WARNING":
		return "WARN"
	case "ERROR", "ERR":
		return "ERROR"
	case "FATAL", "CRITICAL", "PANIC":
		return "FATAL"
	default:
		return Levels[6]
	}
}

func stamp(s string) time.Time {
	for _, layout := range []string{
		time.RFC3339Nano,
		"2006-01-02 15:04:05Z07:00",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
		"02/Jan/2006:15:04:05 -0700",
		"2006-01-02 15:04:05Z0700",
		"2006-01-02T15:04:05Z0700",
	} {
		if t, e := time.Parse(layout, s); e == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

func Detect(s string) Format {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "{") {
		return JSON
	}
	if access.MatchString(s) {
		return HTTP
	}
	if plain.MatchString(s) {
		return Text
	}
	return Auto
}

func Parse(raw string, format Format) Record {
	r := Record{Raw: raw, Message: raw, Level: Levels[6]}
	s := strings.TrimSpace(raw)
	if format == Auto {
		format = Detect(s)
	}
	var timestamp string
	switch format {
	case JSON:
		var fields map[string]json.RawMessage
		if json.Unmarshal([]byte(s), &fields) != nil || fields == nil {
			r.Problem = "Objeto JSON inválido"
			return r
		}
		get := func(keys ...string) string {
			for _, key := range keys {
				var value string
				if json.Unmarshal(fields[key], &value) == nil && value != "" {
					return value
				}
			}
			return ""
		}
		timestamp = get("timestamp", "time", "@timestamp", "ts")
		r.Level = severity(get("level", "severity"))
		if message := get("message", "msg"); message != "" {
			r.Message = message
		}
		if json.Unmarshal(fields["status"], &r.HTTPStatus) != nil {
			r.HTTPStatus, _ = strconv.Atoi(get("status", "status_code"))
			if r.HTTPStatus == 0 {
				_ = json.Unmarshal(fields["status_code"], &r.HTTPStatus)
			}
		}
	case HTTP:
		m := access.FindStringSubmatch(s)
		if m == nil {
			r.Problem = "Formato HTTP inválido"
			return r
		}
		timestamp, r.Message = m[1], m[2]
		r.HTTPStatus, _ = strconv.Atoi(m[3])
		r.Level = "INFO"
		if r.HTTPStatus >= 500 {
			r.Level = "ERROR"
		} else if r.HTTPStatus >= 400 {
			r.Level = "WARN"
		}
	case Text:
		m := plain.FindStringSubmatch(s)
		if m == nil {
			r.Problem = "Formato de texto inválido"
			return r
		}
		timestamp, r.Level, r.Message = m[1], severity(m[2]), m[3]
	default:
		r.Problem = "Formato não reconhecido"
	}
	r.Time = stamp(timestamp)
	if timestamp != "" && r.Time.IsZero() {
		r.Problem = "Timestamp inválido"
	}
	if r.HTTPStatus < 100 || r.HTTPStatus > 599 {
		r.HTTPStatus = 0
	}
	return r
}
