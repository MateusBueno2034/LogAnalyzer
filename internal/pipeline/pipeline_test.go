package pipeline

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/MateusBueno2034/LogAnalyzer/internal/analyzer"
	"github.com/MateusBueno2034/LogAnalyzer/internal/export"
	"github.com/MateusBueno2034/LogAnalyzer/internal/parser"
	"github.com/MateusBueno2034/LogAnalyzer/internal/search"
)

func TestImportSearchExport(t *testing.T) {
	dir := t.TempDir()
	file, empty := filepath.Join(dir, "a.log"), filepath.Join(dir, "b.txt")
	const event = "2026-12-06T12:00:00Z ERROR timeout"
	text := event + "\n" + event + "\n2026-12-06 12:01:00 WARN retry\n{\"message\":\"=1+1\", \"level\":\"info\"}\n{\n" + strings.Repeat("X", MaxLine+3) + "\n\xff"
	for path, content := range map[string]string{file: text, empty: ""} {
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, workers := range []int{1, 4} {
		var progress Progress
		result, err := Run(t.Context(), []string{file, empty}, parser.Auto, workers, func(p Progress) { progress = p })
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := result.Store.Close(); err != nil {
				t.Error(err)
			}
		})
		s := result.Stats
		if s.Files != 2 || s.Records != 7 || s.Invalid != 3 || s.WithoutTime != 4 || s.Levels["WARN"] != 1 || s.Levels["ERROR"] != 2 || progress.Bytes != int64(len(text)) || progress.Total != progress.Bytes {
			t.Fatalf("%+v %+v", s, progress)
		}
		if s.Network["Timeout"].Count != 2 || len(analyzer.Ranked(s.Errors, 2)) != 1 || len(s.Minutes) != 2 {
			t.Fatal(s)
		}
		if s.LevelExamples["ERROR"] != "timeout" || len(s.MinuteExamples) != 2 {
			t.Fatal("exemplos não associados aos grupos")
		}
		f := search.Filter{Text: "time.*out", Regex: true, Level: "ERROR", Source: file, Reverse: true}
		var lines []int64
		if err := search.Walk(t.Context(), result.Store, f, 0, func(_ int64, r parser.Record) (bool, error) { lines = append(lines, r.Line); return true, nil }); err != nil || !reflect.DeepEqual(lines, []int64{2, 1}) {
			t.Fatal(lines, err)
		}
		if _, err := (search.Filter{Text: "[", Regex: true}).Compile(); err == nil {
			t.Fatal("regex inválida aceita")
		}
		var out bytes.Buffer
		if err := export.Records(t.Context(), &out, result.Store, search.Filter{Level: "INFO"}, "CSV", true); err != nil || !strings.Contains(out.String(), "'=1+1") || strings.Contains(out.String(), file) {
			t.Fatal(out.String(), err)
		}
		out.Reset()
		if err := export.Records(t.Context(), &out, result.Store, f, "JSON", false); err != nil || !json.Valid(out.Bytes()) {
			t.Fatal(out.String(), err)
		}
		out.Reset()
		if err := export.Summary(&out, s, "JSON", true); err != nil || !json.Valid(out.Bytes()) {
			t.Fatal(out.String(), err)
		}
		start, _ := time.Parse(time.RFC3339, "2026-12-06T12:00:30Z")
		count := 0
		if err := search.Walk(t.Context(), result.Store, search.Filter{From: start}, 0, func(_ int64, _ parser.Record) (bool, error) {
			count++
			return true, nil
		}); err != nil || count != 1 {
			t.Fatal(count, err)
		}
	}
}

func TestCancelAndCleanup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cancel.txt")
	if err := os.WriteFile(path, []byte(strings.Repeat("timeout\n", 10000)), 0600); err != nil {
		t.Fatal(err)
	}
	workspace := t.TempDir()
	t.Setenv("TMP", workspace)
	t.Setenv("TEMP", workspace)
	t.Setenv("TMPDIR", workspace)
	if os.TempDir() != workspace {
		t.Fatalf("diretório temporário selecionado: %s", os.TempDir())
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var records int64
	result, err := Run(ctx, []string{path}, parser.Auto, 8, func(p Progress) {
		records = p.Records
		if records > 0 {
			cancel()
		}
	})
	if result != nil || !errors.Is(err, context.Canceled) {
		t.Fatal(result, err)
	}
	if records < 1 || records >= 10000 {
		t.Fatalf("cancelamento após %d registros", records)
	}
	entries, err := os.ReadDir(workspace)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatal("armazenamento temporário não removido")
	}
}
