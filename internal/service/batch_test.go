package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"clip-publisher/internal/store"
)

func scriptFolder(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestScanScriptFolder(t *testing.T) {
	dir := scriptFolder(t, map[string]string{
		"02-b.txt":   "CẢNH 1\nChữ trên hình: Bạch Đằng\nLời đọc: B",
		"01-a.md":    "\uFEFFChữ trên hình: Nỏ thần\nLời đọc: A",
		"03-c.md":    "   \n",
		".hidden.md": "x",
		"notes.json": "{}",
	})
	os.Mkdir(filepath.Join(dir, "sub.md"), 0o755)
	scan, err := ScanScriptFolder(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(scan.Files) != 3 {
		t.Fatalf("%+v", scan.Files)
	}
	a, b, c := scan.Files[0], scan.Files[1], scan.Files[2]
	if a.Name != "01-a.md" || a.Title != "Nỏ thần" || a.Problem != "" || !strings.HasPrefix(a.Preview, "Chữ trên hình") {
		t.Fatalf("%+v", a)
	}
	if b.Title != "Bạch Đằng" || b.Problem != "" {
		t.Fatalf("%+v", b)
	}
	if c.Problem != "File trống" {
		t.Fatalf("%+v", c)
	}
	if _, err := ScanScriptFolder(t.TempDir()); err == nil {
		t.Fatal("empty folder accepted")
	}
}

func TestCreateFromFilesQueuesScriptsAndRenders(t *testing.T) {
	e := setup(t)
	dir := scriptFolder(t, map[string]string{
		"a.md":  "CẢNH 1\nChữ trên hình: Nỏ thần Cổ Loa\nLời đọc: Lời A",
		"b.txt": "CẢNH 1\nChữ trên hình: Nỏ thần Cổ Loa\nLời đọc: Lời B",
	})
	ids, err := e.svc.CreateFromFiles([]string{filepath.Join(dir, "a.md"), filepath.Join(dir, "b.txt")}, "", "", true)
	if err != nil || len(ids) != 2 {
		t.Fatalf("%v %v", ids, err)
	}
	e.svc.WaitIdle()
	for _, id := range ids {
		v, _ := e.st.GetVideo(id)
		if v.Status != store.StatusReady || v.CurrentVersion != 1 {
			t.Fatalf("video %d: %s %q", id, v.Status, v.StatusDetail)
		}
		if on, _ := e.st.TakeAutoRender(id); on {
			t.Fatal("auto-render mark left behind")
		}
	}
}

func TestCreateFromFilesWithoutRenderStopsAtReview(t *testing.T) {
	e := setup(t)
	dir := scriptFolder(t, map[string]string{"a.md": "CẢNH 1\nChữ trên hình: Nỏ thần\nLời đọc: Lời A"})
	ids, err := e.svc.CreateFromFiles([]string{filepath.Join(dir, "a.md")}, "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	if v, _ := e.st.GetVideo(ids[0]); v.Status != store.StatusScriptReview {
		t.Fatalf("%s %q", v.Status, v.StatusDetail)
	}
}

func TestCreateFromFilesRejectsBadFilesBeforeCreating(t *testing.T) {
	e := setup(t)
	dir := scriptFolder(t, map[string]string{"a.md": "Lời A", "b.md": "", "c.json": "{}"})
	for _, bad := range []string{"b.md", "c.json", "missing.md"} {
		_, err := e.svc.CreateFromFiles([]string{filepath.Join(dir, "a.md"), filepath.Join(dir, bad)}, "", "", false)
		if err == nil || !strings.Contains(err.Error(), bad) {
			t.Fatalf("%s: %v", bad, err)
		}
	}
	if vs, _ := e.svc.List(); len(vs) != 0 {
		t.Fatalf("videos created: %d", len(vs))
	}
}
