// Package applog writes the app's own log to <workspace>/logs/app.log, rotated by size (PRD §8).
package applog

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	// MaxBytes is the size at which app.log is rotated.
	MaxBytes = 5 << 20
	// Keep is how many files are kept in all: app.log plus app.1.log … app.<Keep-1>.log.
	Keep = 5
)

// Writer appends to dir/app.log and rotates it once it would pass max bytes: app.log becomes
// app.1.log, app.1.log becomes app.2.log, and so on; the oldest past keep is removed.
type Writer struct {
	mu   sync.Mutex
	dir  string
	max  int64
	keep int
	f    *os.File
	size int64
}

// NewWriter opens (creating) dir/app.log for appending.
func NewWriter(dir string, max int64, keep int) (*Writer, error) {
	if keep < 1 {
		keep = 1
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	w := &Writer{dir: dir, max: max, keep: keep}
	if err := w.open(); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *Writer) name(i int) string {
	if i == 0 {
		return filepath.Join(w.dir, "app.log")
	}
	return filepath.Join(w.dir, fmt.Sprintf("app.%d.log", i))
}

func (w *Writer) open() error {
	f, err := os.OpenFile(w.name(0), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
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

// Write appends p, rotating first when p would take the file past max (a record is never split).
func (w *Writer) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f == nil {
		return 0, os.ErrClosed
	}
	if w.size > 0 && w.size+int64(len(p)) > w.max {
		if err := w.rotate(); err != nil {
			return 0, err
		}
	}
	n, err := w.f.Write(p)
	w.size += int64(n)
	return n, err
}

func (w *Writer) rotate() error {
	if err := w.f.Close(); err != nil {
		return err
	}
	w.f = nil
	_ = os.Remove(w.name(w.keep - 1))
	for i := w.keep - 2; i >= 0; i-- {
		if _, err := os.Stat(w.name(i)); err == nil {
			if err := os.Rename(w.name(i), w.name(i+1)); err != nil {
				return err
			}
		}
	}
	if w.keep == 1 {
		_ = os.Remove(w.name(0))
	}
	return w.open()
}

// Close closes the current file.
func (w *Writer) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f == nil {
		return nil
	}
	err := w.f.Close()
	w.f = nil
	return err
}

// New returns a text logger writing to dir/app.log with the default rotation.
func New(dir string) (*slog.Logger, io.Closer, error) {
	w, err := NewWriter(dir, MaxBytes, Keep)
	if err != nil {
		return nil, nil, err
	}
	return slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: slog.LevelInfo})), w, nil
}

// Discard is a logger that writes nothing (tests, or when the log file cannot be opened).
func Discard() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// Wails adapts a slog.Logger to the Wails logger (runtime.Log* and Wails' own messages).
type Wails struct{ L *slog.Logger }

func (w Wails) Print(m string)   { w.L.Info(clean(m), "src", "wails") }
func (w Wails) Trace(m string)   { w.L.Debug(clean(m), "src", "wails") }
func (w Wails) Debug(m string)   { w.L.Debug(clean(m), "src", "wails") }
func (w Wails) Info(m string)    { w.L.Info(clean(m), "src", "wails") }
func (w Wails) Warning(m string) { w.L.Warn(clean(m), "src", "wails") }
func (w Wails) Error(m string)   { w.L.Error(clean(m), "src", "wails") }
func (w Wails) Fatal(m string)   { w.L.Error(clean(m), "src", "wails", "fatal", true) }

func clean(m string) string { return strings.TrimRight(m, "\n") }
