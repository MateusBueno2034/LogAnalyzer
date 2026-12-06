package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"runtime"
	"time"

	"github.com/MateusBueno2034/LogAnalyzer/internal/parser"
	"github.com/MateusBueno2034/LogAnalyzer/internal/pipeline"
)

func main() {
	path := flag.String("file", "sample.txt", "arquivo de entrada ou geração")
	size := flag.Int64("generate", 0, "bytes mínimos a gerar")
	workers := flag.Int("workers", 1, "workers de parsing")
	flag.Parse()
	var err error
	if *size > 0 {
		err = generate(*path, *size)
	} else {
		err = measure(*path, *workers)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func generate(path string, target int64) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer file.Close()
	out := bufio.NewWriterSize(file, 256<<10)
	base := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	for i, total := 0, int64(0); total < target; i++ {
		stamp := base.Add(time.Duration(i/1000)*time.Minute + time.Duration(i%60)*time.Second).Format(time.RFC3339)
		var line string
		switch {
		case i%17 == 0:
			line = fmt.Sprintf("{\"time\":%q,\"level\":\"ERROR\",\"msg\":\"timeout no serviço interno\"}\n", stamp)
		case i%11 == 0:
			line = fmt.Sprintf("192.0.2.10 - - [%s] \"GET /status HTTP/1.1\" 503 256\n", base.Add(time.Duration(i%120)*time.Second).Format("02/Jan/2006:15:04:05 -0700"))
		case i%7 == 0:
			line = stamp + " WARN connection refused\n"
		case i%53 == 0:
			line = "linha fictícia sem timestamp\n"
		default:
			line = stamp + " INFO tarefa agendada concluída com sucesso\n"
		}
		n, err := out.WriteString(line)
		if err != nil {
			return err
		}
		total += int64(n)
	}
	if err := out.Flush(); err != nil {
		return err
	}
	return file.Sync()
}

func measure(path string, workers int) error {
	r, err := pipeline.Run(context.Background(), []string{path}, parser.Auto, workers, nil)
	if err != nil {
		return err
	}
	if err = r.Store.Close(); err != nil {
		return err
	}
	peak, err := peakWorkingSet()
	if err != nil {
		return err
	}
	s := r.Stats
	return json.NewEncoder(os.Stdout).Encode(struct {
		Bytes, Records            int64
		Workers, LogicalCPUs      int
		Seconds, RecordsPerSecond float64
		PeakWorkingSetBytes       uint64
	}{s.Bytes, s.Records, workers, runtime.GOMAXPROCS(0), s.Elapsed.Seconds(), s.Rate(), peak})
}
