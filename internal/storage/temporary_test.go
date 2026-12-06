package storage

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MateusBueno2034/LogAnalyzer/internal/parser"
)

func TestForcedExit(t *testing.T) {
	if os.Getenv("LOGANALYZER_STORAGE_CHILD") == "1" {
		store, err := New()
		if err != nil {
			t.Fatal(err)
		}
		if err := store.Add(parser.Record{Raw: "synthetic"}); err != nil {
			t.Fatal(err)
		}
		if err := store.Seal(); err != nil {
			t.Fatal(err)
		}
		fmt.Println(store.dir)
		for {
			time.Sleep(time.Hour)
		}
	}

	root := t.TempDir()
	original := filepath.Join(root, "original.log")
	if err := os.WriteFile(original, []byte("synthetic original"), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestForcedExit$", "-test.timeout=20s")
	cmd.Env = append(os.Environ(), "LOGANALYZER_STORAGE_CHILD=1", "TEMP="+root, "TMP="+root, "TMPDIR="+root)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	dir := strings.TrimSpace(line)
	if filepath.Dir(dir) != root || !strings.HasPrefix(filepath.Base(dir), "loganalyzer-") {
		t.Fatalf("diretório inesperado: %s", dir)
	}
	if err = cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err = cmd.Wait(); err == nil {
		t.Fatal("esperado encerramento forçado")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("arquivos residuais: %v %v", entries, err)
	}
	b, err := os.ReadFile(original)
	if err != nil || string(b) != "synthetic original" {
		t.Fatal("arquivo original alterado", err)
	}
}
