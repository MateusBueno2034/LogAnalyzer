package pipeline

import (
	"bufio"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/MateusBueno2034/LogAnalyzer/internal/analyzer"
	"github.com/MateusBueno2034/LogAnalyzer/internal/parser"
	"github.com/MateusBueno2034/LogAnalyzer/internal/storage"
)

const MaxLine = 1 << 20

type Progress struct{ Bytes, Total, Records int64 }
type Result struct {
	Store   *storage.Store
	Stats   *analyzer.Stats
	Sources []string
}
type line struct {
	raw, problem  string
	number, bytes int64
}
type parsed struct {
	line   line
	record parser.Record
}

func read(ctx context.Context, r *bufio.Reader) (l line, err error) {
	var b []byte
	for {
		chunk, e := r.ReadSlice('\n')
		l.bytes += int64(len(chunk))
		if len(b) < MaxLine+2 {
			b = append(b, chunk[:min(len(chunk), MaxLine+2-len(b))]...)
		}
		if e == bufio.ErrBufferFull {
			if err := ctx.Err(); err != nil {
				return line{}, err
			}
			continue
		}
		err = e
		break
	}
	if l.bytes <= int64(len(b)) {
		b = []byte(strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r"))
	}
	if len(b) > MaxLine || l.bytes > MaxLine+2 {
		b = b[:min(len(b), MaxLine)]
		l.problem = "Linha acima de 1 MiB. Prévia truncada; consulte o original."
	}
	if !utf8.Valid(b) {
		l.problem = strings.TrimSpace(l.problem + " Codificação UTF-8 inválida. Bytes apresentados em hexadecimal.")
		l.raw = hex.EncodeToString(b)
	} else {
		l.raw = string(b)
	}
	return
}

func Run(ctx context.Context, paths []string, format parser.Format, workers int, progress func(Progress)) (*Result, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	start := time.Now()
	var total int64
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("arquivo não regular: %s", p)
		}
		total += info.Size()
	}
	store, err := storage.New()
	if err != nil {
		return nil, err
	}
	result := &Result{Store: store, Stats: analyzer.New(len(paths)), Sources: append([]string(nil), paths...)}
	workers = min(max(workers, 1), 8, max(runtime.GOMAXPROCS(0), 1))
	last := time.Time{}
	notify := func(force bool) {
		if progress != nil && (force || result.Stats.Records == 1 || time.Since(last) >= 100*time.Millisecond) {
			progress(Progress{result.Stats.Bytes, total, result.Stats.Records})
			last = time.Now()
		}
	}
	notify(true)
	for _, path := range paths {
		err = process(ctx, path, format, workers, func(p parsed) error {
			if err := store.Add(p.record); err != nil {
				return err
			}
			result.Stats.Bytes += p.line.bytes
			result.Stats.Add(p.record)
			notify(false)
			return nil
		})
		if err != nil {
			return nil, errors.Join(fmt.Errorf("%s: %w", path, err), store.Close())
		}
	}
	if err = ctx.Err(); err != nil {
		return nil, errors.Join(err, store.Close())
	}
	if err = store.Seal(); err != nil {
		return nil, errors.Join(err, store.Close())
	}
	result.Stats.Elapsed = time.Since(start)
	notify(true)
	return result, nil
}

func process(ctx context.Context, path string, format parser.Format, workers int, emit func(parsed) error) (err error) {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	reader := bufio.NewReaderSize(file, 64<<10)
	if workers == 1 {
		for number := int64(1); ; number++ {
			if err := ctx.Err(); err != nil {
				return err
			}
			l, err := read(ctx, reader)
			if l.bytes > 0 {
				l.number = number
				if emitErr := emit(parseLine(l, path, format)); emitErr != nil {
					return emitErr
				}
			}
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return err
			}
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	jobs := make(chan line, workers)
	output := make(chan parsed, workers)
	window := make(chan struct{}, workers*2)
	readErr := make(chan error, 1)
	go func() {
		defer close(jobs)
		for number := int64(1); ; number++ {
			select {
			case window <- struct{}{}:
			case <-ctx.Done():
				readErr <- ctx.Err()
				return
			}
			l, e := read(ctx, reader)
			if l.bytes > 0 {
				l.number = number
				select {
				case jobs <- l:
				case <-ctx.Done():
					readErr <- ctx.Err()
					return
				}
			}
			if e != nil {
				if e == io.EOF {
					e = nil
				}
				readErr <- e
				return
			}
		}
	}()
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for l := range jobs {
				select {
				case output <- parseLine(l, path, format):
				case <-ctx.Done():
					return
				}
			}
		})
	}
	go func() { wg.Wait(); close(output) }()
	pending := make(map[int64]parsed, workers*2)
	next := int64(1)
	for p := range output {
		if err != nil {
			continue
		}
		pending[p.line.number] = p
		for {
			item, ok := pending[next]
			if !ok {
				break
			}
			delete(pending, next)
			<-window
			next++
			if err = emit(item); err != nil {
				cancel()
				break
			}
		}
	}
	return errors.Join(err, <-readErr, ctx.Err())
}

func parseLine(l line, path string, format parser.Format) parsed {
	raw := l.raw
	if l.number == 1 {
		raw = strings.TrimPrefix(raw, "\uFEFF")
	}
	r := parser.Parse(raw, format)
	r.Raw, r.Source, r.Line = l.raw, path, l.number
	if l.problem != "" {
		r.Problem = l.problem
	}
	return parsed{l, r}
}
