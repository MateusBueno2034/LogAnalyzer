package export

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"

	"github.com/MateusBueno2034/LogAnalyzer/internal/analyzer"
	"github.com/MateusBueno2034/LogAnalyzer/internal/parser"
)

func TestSummaryCSV(t *testing.T) {
	stats := analyzer.New(1)
	record := parser.Record{Level: "ERROR", Message: " =HYPERLINK(\"ana@example.test\", \"ns\")"}
	stats.Add(record)
	stats.Add(record)
	var report bytes.Buffer
	if err := Summary(&report, stats, "CSV", true); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&report).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, row := range rows {
		if row[0] == "Recorrência" {
			found = true
			if row[2] != "2" || !strings.HasPrefix(row[1], "'=") || !strings.Contains(row[3], "[oculto]") || strings.Contains(row[3], "@example.test") {
				t.Fatal(row)
			}
		}
	}
	if !found {
		t.Fatal("recorrência ausente")
	}
}

func TestFormulaPrefixes(t *testing.T) {
	for _, value := range []string{"=1", " +2", "\ufeff@A", "\rtest", "\ttest", "－1", " \n =1"} {
		if protect(value) != "'"+value {
			t.Errorf("prefixo sem proteção: %q", value)
		}
	}
	if protect("normal, valor") != "normal, valor" {
		t.Fatal("texto alterado")
	}
}
