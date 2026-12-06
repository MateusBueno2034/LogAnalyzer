package storage

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/MateusBueno2034/LogAnalyzer/internal/parser"
)

type Store struct {
	dir                     string
	data, index             *os.File
	count, offset           int64
	dataWriter, indexWriter *bufio.Writer
}

func New() (*Store, error) {
	dir, err := os.MkdirTemp("", "loganalyzer-")
	if err != nil {
		return nil, err
	}
	s := &Store{dir: dir}
	s.data, err = createTemporary(filepath.Join(dir, "records"))
	if err == nil {
		s.index, err = createTemporary(filepath.Join(dir, "offsets"))
	}
	if err != nil {
		return nil, errors.Join(err, s.Close())
	}
	s.dataWriter = bufio.NewWriterSize(s.data, 256<<10)
	s.indexWriter = bufio.NewWriterSize(s.index, 64<<10)
	return s, nil
}

func (s *Store) Seal() error {
	return errors.Join(s.dataWriter.Flush(), s.indexWriter.Flush())
}

func (s *Store) Add(r parser.Record) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	var entry [12]byte
	binary.LittleEndian.PutUint64(entry[:8], uint64(s.offset))
	binary.LittleEndian.PutUint32(entry[8:], uint32(len(b)))
	if _, err = s.dataWriter.Write(b); err != nil {
		return err
	}
	if _, err = s.indexWriter.Write(entry[:]); err != nil {
		return err
	}
	s.offset += int64(len(b))
	s.count++
	return nil
}

func (s *Store) Len() int64 { return s.count }

func (s *Store) At(i int64) (r parser.Record, err error) {
	if i < 0 || i >= s.count {
		return r, io.EOF
	}
	var entry [12]byte
	if _, err = s.index.ReadAt(entry[:], i*12); err != nil {
		return r, err
	}
	b := make([]byte, binary.LittleEndian.Uint32(entry[8:]))
	if _, err = s.data.ReadAt(b, int64(binary.LittleEndian.Uint64(entry[:8]))); err != nil {
		return r, err
	}
	err = json.Unmarshal(b, &r)
	return
}

func (s *Store) Close() error {
	var err error
	if s.data != nil {
		err = s.data.Close()
	}
	if s.index != nil {
		err = errors.Join(err, s.index.Close())
	}
	return errors.Join(err, os.Remove(s.dir))
}
