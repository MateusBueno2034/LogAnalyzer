package analyzer

import (
	"github.com/MateusBueno2034/LogAnalyzer/internal/parser"
	"slices"
	"strings"
	"time"
)

const MaxGroups = 4096

type Pattern struct {
	Key, Example string
	Count        int64
}

type Stats struct {
	Files                                                int
	Bytes, Records, Invalid, WithoutTime                 int64
	Levels                                               map[string]int64
	HTTP                                                 map[int]int64
	Minutes                                              map[time.Time]int64
	Messages, Errors, Network                            map[string]Pattern
	UntrackedMessages, UntrackedErrors, UntrackedMinutes int64
	Elapsed                                              time.Duration
}

func New(files int) *Stats {
	s := &Stats{Files: files, Levels: map[string]int64{}, HTTP: map[int]int64{}, Minutes: map[time.Time]int64{}, Messages: map[string]Pattern{}, Errors: map[string]Pattern{}, Network: map[string]Pattern{}}
	for _, level := range parser.Levels {
		s.Levels[level] = 0
	}
	return s
}

func (s *Stats) Rate() float64 {
	if s.Elapsed <= 0 {
		return 0
	}
	return float64(s.Records) / s.Elapsed.Seconds()
}

func group(m map[string]Pattern, key, example string) bool {
	p, ok := m[key]
	if !ok {
		if len(m) >= MaxGroups {
			return false
		}
		p = Pattern{Key: key, Example: short(example)}
	}
	p.Count++
	m[key] = p
	return true
}

func short(s string) string {
	for i := range s {
		if i >= 256 {
			return strings.Clone(s[:i])
		}
	}
	return strings.Clone(s)
}

func (s *Stats) Add(r parser.Record) {
	s.Records++
	s.Levels[r.Level]++
	if r.Problem != "" {
		s.Invalid++
	}
	if r.HTTPStatus != 0 {
		s.HTTP[r.HTTPStatus]++
	}
	if r.Time.IsZero() {
		s.WithoutTime++
	} else {
		minute := r.Time.Truncate(time.Minute)
		if _, ok := s.Minutes[minute]; ok || len(s.Minutes) < MaxGroups {
			s.Minutes[minute]++
		} else {
			s.UntrackedMinutes++
		}
	}
	key := short(strings.ToLower(strings.Join(strings.Fields(r.Message), " ")))
	if !group(s.Messages, key, r.Message) {
		s.UntrackedMessages++
	}
	if r.Level == "ERROR" || r.Level == "FATAL" {
		if !group(s.Errors, key, r.Message) {
			s.UntrackedErrors++
		}
	}
	lower := strings.ToLower(r.Message)
	if strings.Contains(lower, "timeout") || strings.Contains(lower, "timed out") || strings.Contains(lower, "tempo limite") {
		group(s.Network, "Timeout", r.Message)
	}
	if strings.Contains(lower, "connection refused") || strings.Contains(lower, "connection reset") || strings.Contains(lower, "falha de conexão") {
		group(s.Network, "Falha de conexão", r.Message)
	}
}

func Ranked(m map[string]Pattern, min int64) []Pattern {
	result := []Pattern{}
	for _, p := range m {
		if p.Count >= min {
			result = append(result, p)
		}
	}
	slices.SortFunc(result, func(a, b Pattern) int {
		if a.Count > b.Count {
			return -1
		}
		if a.Count < b.Count {
			return 1
		}
		return strings.Compare(a.Key, b.Key)
	})
	return result
}
