package slog

import (
	"os"
	"sync"
)

// ReopenWriter - io.Writer, который можно безопасно переоткрыть.
type ReopenWriter struct {
	mu   sync.Mutex
	path string
	f    *os.File
}

func NewReopenWriter(path string) (*ReopenWriter, error) {
	w := &ReopenWriter{path: path}
	if err := w.Reopen(); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *ReopenWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f == nil {
		return 0, os.ErrClosed
	}
	return w.f.Write(p)
}

// Reopen открывает файл заново (после ротации logrotate'ом).
func (w *ReopenWriter) Reopen() error {
	// Сначала открываем новый файл: если не получилось, остаёмся на старом.
	nf, err := os.OpenFile(w.path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0600)
	if err != nil {
		return err
	}

	w.mu.Lock()
	old := w.f
	w.f = nf
	w.mu.Unlock()

	if old != nil {
		return old.Close()
	}
	return nil
}

func (w *ReopenWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f == nil {
		return nil
	}
	err := w.f.Close()
	w.f = nil
	return err
}
