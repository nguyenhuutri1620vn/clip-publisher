package artgen

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"clip-publisher/internal/config"
	"clip-publisher/internal/runner"
)

func repoRoot() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..")
}

func fake(name string) string { return filepath.Join(repoRoot(), "testdata", "fakes", name) }

type env struct {
	dir   string // videos/<slug>/artwork
	argv  string
	state string
	log   string
}

// setup points the drawer at the fakes; mode is FAKE_ART_MODE.
func setup(t *testing.T, mode string, review bool) (*Drawer, env) {
	t.Helper()
	root := t.TempDir()
	e := env{
		dir:   filepath.Join(root, "videos", "v", "artwork"),
		argv:  filepath.Join(root, "argv.txt"),
		state: filepath.Join(root, "state"),
		log:   filepath.Join(root, "prompts"),
	}
	if err := os.MkdirAll(e.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_ART_MODE", mode)
	t.Setenv("FAKE_ART_ARGV", e.argv)
	t.Setenv("FAKE_ART_STATE", e.state)
	t.Setenv("FAKE_ART_LOG", e.log)
	c, err := LoadContract(filepath.Join(repoRoot(), "testdata", "artrepo"))
	if err != nil {
		t.Fatal(err)
	}
	d := &Drawer{
		Runner: runner.ExecRunner{},
		Settings: config.Settings{
			VideoRepo: root, VideoPython: fake("fake_python.sh"), ClaudeBin: fake("fake_artwork_claude.sh"),
			ArtworkSelfReview: review,
		},
		Contract: c, Timeout: 20 * time.Second, MaxRepairs: 3,
	}
	return d, e
}

func spec() Spec {
	return Spec{Name: "ngai_do", Title: "Ngai đổ", Brief: "A toppled gilded throne", Slides: []string{"s1"}, Fallback: "throne"}
}

func calls(t *testing.T, e env, kind string) []string {
	t.Helper()
	b, _ := os.ReadFile(e.argv)
	var out []string
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if strings.HasPrefix(l, kind+"|") {
			out = append(out, l)
		}
	}
	return out
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestDrawOK(t *testing.T) {
	d, e := setup(t, "ok", false)
	r := d.Draw(context.Background(), e.dir, spec(), "Hình ảnh: ngai vàng đổ", "", nil)
	if r.Failed || r.Name != "ngai_do" || r.Rounds != 0 {
		t.Fatalf("%+v", r)
	}
	if !strings.Contains(read(t, filepath.Join(e.dir, "ngai_do.json")), `"Ngai vang"`) {
		t.Fatal("drawing not saved")
	}
	if read(t, filepath.Join(e.dir, "ngai_do.png")) != "P" {
		t.Fatal("preview not saved")
	}
	logged, err := ReadLog(e.dir)
	if err != nil || len(logged) != 1 || logged[0].Name != "ngai_do" {
		t.Fatalf("log %+v %v", logged, err)
	}
	if left, _ := os.ReadDir(filepath.Join(e.dir, TmpDir)); len(left) != 0 {
		t.Fatalf(".tmp not empty: %v", left)
	}
	prompt := read(t, filepath.Join(e.log, "draw.1"))
	for _, want := range []string{"GUIDE-MARKER", "A6-MARKER", "Script folder first", "gold, vermilion", "APPROVED EXAMPLE throne.json", "A toppled gilded throne", "ngai vàng đổ"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}
	if strings.Contains(prompt, "Not this either") || strings.Contains(prompt, "Not this.") {
		t.Error("prompt has more than A.6")
	}
}

func TestDrawRepairsThenOK(t *testing.T) {
	d, e := setup(t, "bad_then_ok", false)
	r := d.Draw(context.Background(), e.dir, spec(), "", "", nil)
	if r.Failed || r.Rounds != 1 {
		t.Fatalf("%+v", r)
	}
	repair := read(t, filepath.Join(e.log, "draw.2"))
	if !strings.Contains(repair, "CHECK ERRORS") || !strings.Contains(repair, "unknown palette key 'BAD'") || !strings.Contains(repair, "CURRENT DRAWING") {
		t.Fatal("repair prompt lacks the errors")
	}
}

func TestDrawGivesUpAfterThree(t *testing.T) {
	d, e := setup(t, "always_bad", false)
	r := d.Draw(context.Background(), e.dir, spec(), "", "", nil)
	if !r.Failed || r.Reason != "Hình vẫn lỗi sau 3 lần sửa" || r.Name != "" {
		t.Fatalf("%+v", r)
	}
	if _, err := os.Stat(filepath.Join(e.dir, "ngai_do.json")); err == nil {
		t.Fatal("failed drawing saved")
	}
	if n := len(calls(t, e, "draw")); n != 4 {
		t.Fatalf("%d drawing calls", n)
	}
	if left, _ := os.ReadDir(filepath.Join(e.dir, TmpDir)); len(left) != 0 {
		t.Fatalf(".tmp not empty: %v", left)
	}
	logged, _ := ReadLog(e.dir)
	if len(logged) != 1 || !logged[0].Failed {
		t.Fatalf("failure not logged: %+v", logged)
	}
}

func TestSelfReviewFix(t *testing.T) {
	d, e := setup(t, "review_fix", true)
	r := d.Draw(context.Background(), e.dir, spec(), "", "", nil)
	if r.Failed || !r.Reviewed {
		t.Fatalf("%+v", r)
	}
	if !strings.Contains(read(t, filepath.Join(e.dir, "ngai_do.json")), "REVISED") {
		t.Fatal("revision not kept")
	}
	if !strings.Contains(read(t, filepath.Join(e.log, "review.1")), "Open ngai_do.png with the Read tool") {
		t.Fatal("review prompt does not name the PNG")
	}
}

func TestSelfReviewBadKeepsFirst(t *testing.T) {
	d, e := setup(t, "review_bad", true)
	r := d.Draw(context.Background(), e.dir, spec(), "", "", nil)
	if r.Failed || r.Reviewed {
		t.Fatalf("%+v", r)
	}
	if !strings.Contains(read(t, filepath.Join(e.dir, "ngai_do.json")), "Ngai vang") {
		t.Fatal("first drawing not kept")
	}
}

func TestSelfReviewOff(t *testing.T) {
	d, e := setup(t, "review_fix", false)
	if r := d.Draw(context.Background(), e.dir, spec(), "", "", nil); r.Failed || r.Reviewed {
		t.Fatalf("%+v", r)
	}
	if n := len(calls(t, e, "review")); n != 0 {
		t.Fatalf("%d review calls", n)
	}
}

func TestDrawingCallHasNoTools(t *testing.T) {
	d, e := setup(t, "bad_then_ok", true)
	d.Draw(context.Background(), e.dir, spec(), "", "", nil)
	for _, l := range calls(t, e, "draw") {
		if l != "draw|-p|--output-format|json|--tools||--no-session-persistence" {
			t.Fatalf("drawing argv %q", l)
		}
	}
}

func TestReviewCallOnlyRead(t *testing.T) {
	d, e := setup(t, "ok", true)
	d.Draw(context.Background(), e.dir, spec(), "", "", nil)
	got := calls(t, e, "review")
	if len(got) != 1 || got[0] != "review|-p|--output-format|json|--tools|Read|--allowedTools|Read|--no-session-persistence" {
		t.Fatalf("review argv %q", got)
	}
}

func TestNeverOverwrites(t *testing.T) {
	d, e := setup(t, "ok", false)
	target := filepath.Join(e.dir, "ngai_do.json")
	os.WriteFile(target, []byte("OLD"), 0o644)
	r := d.Draw(context.Background(), e.dir, spec(), "", "", nil)
	if !r.Failed || !strings.Contains(r.Reason, "không ghi đè") {
		t.Fatalf("%+v", r)
	}
	if read(t, target) != "OLD" {
		t.Fatal("overwritten")
	}
	if n := len(calls(t, e, "draw")); n != 0 {
		t.Fatalf("%d calls for an existing name", n)
	}
}

func TestCancelLeavesNothing(t *testing.T) {
	d, e := setup(t, "ok", false)
	t.Setenv("FAKE_ART_SLEEP", "5")
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(300*time.Millisecond, cancel)
	start := time.Now()
	r := d.Draw(ctx, e.dir, spec(), "", "", nil)
	if !r.Failed || r.Reason != "Đã huỷ" {
		t.Fatalf("%+v", r)
	}
	if time.Since(start) > 4*time.Second {
		t.Fatal("cancel did not stop Claude")
	}
	entries, _ := os.ReadDir(e.dir)
	for _, en := range entries {
		if en.Name() != TmpDir {
			t.Fatalf("left %s", en.Name())
		}
	}
	if left, _ := os.ReadDir(filepath.Join(e.dir, TmpDir)); len(left) != 0 {
		t.Fatalf(".tmp not empty: %v", left)
	}
}

func TestLoadContract(t *testing.T) {
	c, err := LoadContract(filepath.Join(repoRoot(), "testdata", "artrepo"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(c.Guide, "GUIDE-MARKER") || !strings.HasPrefix(c.FormatA6, "**A.6") || strings.Contains(c.FormatA6, "A.7") {
		t.Fatalf("%q / %q", c.Guide, c.FormatA6)
	}
	if strings.Join(c.Palette, ",") != "deep,gold,vermilion" {
		t.Fatalf("palette %v", c.Palette)
	}
	if _, ok := c.Examples["throne"]; !ok || len(c.Examples) != 2 {
		t.Fatalf("examples %v", c.Examples)
	}
	ex := c.examples("dagger")
	if len(ex) != 3 || ex[2][0] != "dagger" {
		t.Fatalf("fallback example %v", ex)
	}
	if _, err := LoadContract(t.TempDir()); err == nil {
		t.Fatal("missing repo accepted")
	}
}
