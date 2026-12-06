package search

import (
	"context"
	"github.com/MateusBueno2034/LogAnalyzer/internal/parser"
	"github.com/MateusBueno2034/LogAnalyzer/internal/storage"
	"regexp"
	"strings"
	"time"
)

type Filter struct {
	Text, Level, Source string
	Regex, Reverse      bool
	From, Until         time.Time
}

func (f Filter) Compile() (func(parser.Record) bool, error) {
	var re *regexp.Regexp
	needle := strings.ToLower(f.Text)
	if f.Regex {
		var err error
		if re, err = regexp.Compile(f.Text); err != nil {
			return nil, err
		}
	}
	return func(r parser.Record) bool {
		if f.Level != "" && r.Level != f.Level || f.Source != "" && r.Source != f.Source {
			return false
		}
		if (!f.From.IsZero() || !f.Until.IsZero()) && r.Time.IsZero() {
			return false
		}
		if !f.From.IsZero() && r.Time.Before(f.From) || !f.Until.IsZero() && !r.Time.Before(f.Until) {
			return false
		}
		if re != nil {
			return re.MatchString(r.Raw)
		}
		return needle == "" || strings.Contains(strings.ToLower(r.Raw), needle)
	}, nil
}

func Walk(ctx context.Context, s *storage.Store, f Filter, start int64, visit func(int64, parser.Record) (bool, error)) error {
	matches, err := f.Compile()
	if err != nil {
		return err
	}
	for offset := start; offset < s.Len(); offset++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		index := offset
		if f.Reverse {
			index = s.Len() - 1 - offset
		}
		r, err := s.At(index)
		if err != nil {
			return err
		}
		if matches(r) {
			more, err := visit(offset, r)
			if err != nil || !more {
				return err
			}
		}
	}
	return nil
}
