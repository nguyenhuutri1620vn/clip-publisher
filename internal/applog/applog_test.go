package applog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestWriterRotatesAndKeeps(t *testing.T) {
	dir := t.TempDir()
	w, err := NewWriter(dir, 10, 3)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"aaaaaa\n", "bbbbbb\n", "cccccc\n", "dddddd\n"} {
		if _, err := w.Write([]byte(s)); err != nil {
			t.Fatal(err)
		}
	}
	w.Close()
	if got := read(t, filepath.Join(dir, "app.log")); got != "dddddd\n" {
		t.Fatalf("app.log %q", got)
	}
	if got := read(t, filepath.Join(dir, "app.1.log")); got != "cccccc\n" {
		t.Fatalf("app.1.log %q", got)
	}
	if got := read(t, filepath.Join(dir, "app.2.log")); got != "bbbbbb\n" {
		t.Fatalf("app.2.log %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "app.3.log")); !os.IsNotExist(err) {
		t.Fatal("kept more than 3 files")
	}
}

func TestWriterAppendsAcrossOpens(t *testing.T) {
	dir := t.TempDir()
	w, _ := NewWriter(dir, 100, 2)
	w.Write([]byte("one\n"))
	w.Close()
	w, _ = NewWriter(dir, 100, 2)
	w.Write([]byte("two\n"))
	w.Close()
	if got := read(t, filepath.Join(dir, "app.log")); got != "one\ntwo\n" {
		t.Fatalf("%q", got)
	}
}

func TestNewAndWailsAdapter(t *testing.T) {
	dir := t.TempDir()
	l, c, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	l.Info("render done", "video", 7)
	Wails{L: l}.Error("boom\n")
	c.Close()
	got := read(t, filepath.Join(dir, "app.log"))
	if !strings.Contains(got, `msg="render done" video=7`) || !strings.Contains(got, "level=ERROR msg=boom src=wails") {
		t.Fatalf("%s", got)
	}
}
