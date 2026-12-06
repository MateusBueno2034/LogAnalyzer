package export

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/MateusBueno2034/LogAnalyzer/internal/analyzer"
	"github.com/MateusBueno2034/LogAnalyzer/internal/parser"
	"github.com/MateusBueno2034/LogAnalyzer/internal/search"
	"github.com/MateusBueno2034/LogAnalyzer/internal/storage"
)

var sensitive = regexp.MustCompile(`(?i)(?:bearer\s+[a-z0-9._~+/-]+=*|(?:password|passwd|token|api[_-]?key|senha)\s*["']?\s*[:=]\s*(?:"[^"]*"|'[^']*'|[^\s,;}]+)|[a-z0-9._%+-]+@[a-z0-9.-]+\.[a-z]{2,}|\b(?:\d{1,3}\.){3}\d{1,3}\b)`)

func protect(s string) string {
	trimmed := strings.TrimLeftFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) || r == '\uFEFF' })
	first, _ := utf8.DecodeRuneInString(trimmed)
	if strings.HasPrefix(s, "\t") || strings.HasPrefix(s, "\r") || strings.HasPrefix(s, "\n") || strings.ContainsRune("=+-@＝＋－＠", first) {
		return "'" + s
	}
	return s
}

func mask(s string, hide bool) string {
	if hide {
		return sensitive.ReplaceAllString(s, "[oculto]")
	}
	return s
}

func Records(ctx context.Context, w io.Writer, s *storage.Store, f search.Filter, format string, hide bool) error {
	if format == "CSV" {
		cw := csv.NewWriter(w)
		if err := cw.Write([]string{"Arquivo", "Linha", "Timestamp", "Severidade", "HTTP", "Mensagem", "Original", "Problema"}); err != nil {
			return err
		}
		err := search.Walk(ctx, s, f, 0, func(_ int64, r parser.Record) (bool, error) {
			if hide {
				r.Source = "[oculto]"
			}
			timestamp := ""
			if !r.Time.IsZero() {
				timestamp = r.Time.Format(time.RFC3339Nano)
			}
			row := []string{r.Source, strconv.FormatInt(r.Line, 10), timestamp, r.Level, strconv.Itoa(r.HTTPStatus), mask(r.Message, hide), mask(r.Raw, hide), r.Problem}
			for i := range row {
				row[i] = protect(row[i])
			}
			return true, cw.Write(row)
		})
		cw.Flush()
		if err != nil {
			return err
		}
		return cw.Error()
	}
	if _, err := io.WriteString(w, "["); err != nil {
		return err
	}
	enc := json.NewEncoder(w)
	first := true
	err := search.Walk(ctx, s, f, 0, func(_ int64, r parser.Record) (bool, error) {
		if !first {
			if _, err := io.WriteString(w, ","); err != nil {
				return false, err
			}
		}
		first = false
		if hide {
			r.Source = "[oculto]"
		}
		r.Raw, r.Message = mask(r.Raw, hide), mask(r.Message, hide)
		return true, enc.Encode(r)
	})
	if err != nil {
		return err
	}
	_, err = io.WriteString(w, "]\n")
	return err
}

func Summary(w io.Writer, s *analyzer.Stats, format string, hide bool) error {
	recurring := analyzer.Ranked(s.Messages, 2)
	for i := range recurring {
		recurring[i].Key = mask(recurring[i].Key, hide)
		recurring[i].Example = mask(recurring[i].Example, hide)
	}
	if format == "CSV" {
		rows := [][]string{{"Categoria", "Indicador", "Valor", "Exemplo"},
			{"Resumo", "Arquivos", fmt.Sprint(s.Files), ""}, {"Resumo", "Bytes", fmt.Sprint(s.Bytes), ""}, {"Resumo", "Registros", fmt.Sprint(s.Records), ""},
			{"Resumo", "Inválidos", fmt.Sprint(s.Invalid), ""}, {"Resumo", "Sem timestamp", fmt.Sprint(s.WithoutTime), ""},
			{"Desempenho", "Segundos", fmt.Sprint(s.Elapsed.Seconds()), ""}, {"Desempenho", "Registros/s", fmt.Sprint(s.Rate()), ""}}
		for _, level := range parser.Levels {
			rows = append(rows, []string{"Severidade", level, fmt.Sprint(s.Levels[level]), ""})
		}
		for _, p := range recurring {
			rows = append(rows, []string{"Recorrência", protect(p.Key), fmt.Sprint(p.Count), protect(p.Example)})
		}
		cw := csv.NewWriter(w)
		return cw.WriteAll(rows)
	}
	return json.NewEncoder(w).Encode(struct {
		Files                                int
		Bytes, Records, Invalid, WithoutTime int64
		Levels                               map[string]int64
		Recurring                            []analyzer.Pattern
		Seconds, RecordsPerSecond            float64
	}{s.Files, s.Bytes, s.Records, s.Invalid, s.WithoutTime, s.Levels, recurring, s.Elapsed.Seconds(), s.Rate()})
}
