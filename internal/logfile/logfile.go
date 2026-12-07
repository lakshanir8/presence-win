// Package logfile is a log file that rotates at 1 MB (SPEC 7.4: "logs rotated at 1 MB"), keeping a few old ones.
package logfile

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

const MaxBytes = 1 << 20
const keep = 3

type Writer struct {
	mu   sync.Mutex
	path string
	f    *os.File
	size int64
	max  int64
}

func Open(path string, max int64) (*Writer, error) {
	if max <= 0 {
		max = MaxBytes
	}
	w := &Writer{path: path, max: max}
	return w, w.open()
}

func (w *Writer) open() error {
	if err := os.MkdirAll(filepath.Dir(w.path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(w.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	w.f, w.size = f, st.Size()
	return nil
}

func (w *Writer) rotate() error {
	w.f.Close()
	for i := keep; i >= 1; i-- {
		from := w.path
		if i > 1 {
			from = fmt.Sprintf("%s.%d", w.path, i-1)
		}
		to := fmt.Sprintf("%s.%d", w.path, i)
		if i == keep {
			os.Remove(to)
		}
		if _, err := os.Stat(from); err == nil {
			os.Rename(from, to)
		}
	}
	return w.open()
}

func (w *Writer) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.size > 0 && w.size+int64(len(p)) > w.max {
		if err := w.rotate(); err != nil {
			return 0, err
		}
	}
	n, err := w.f.Write(p)
	w.size += int64(n)
	return n, err
}

func (w *Writer) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.f.Close()
}
