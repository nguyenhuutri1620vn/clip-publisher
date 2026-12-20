package pipeline

import (
	"bufio"
	"context"
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"clip-publisher/internal/config"
	"clip-publisher/internal/runner"
	"clip-publisher/internal/scriptmodel"
)

var st = config.Settings{
	VideoRepo:   "/r/v",
	VoiceRepo:   "/r/s",
	VideoPython: "/r/v/.venv/bin/python",
	VoiceBin:    "/r/s/.venv/bin/make-voice-free",
	ClaudeBin:   "/n/bin/claude",
	MusicVolume: 0.25,
}

func TestValidateAndPreviewCmd(t *testing.T) {
	c := ValidateCmd(st, "/w/s.json")
	if c.Name != st.VideoPython || c.Dir != "/r/v" ||
		!reflect.DeepEqual(c.Args, []string{"-m", "history_shorts", "validate", "--script", "/w/s.json"}) {
		t.Fatalf("%+v", c)
	}
	p := PreviewCmd(st, "/w/s.json", "/w/p/preview.mp4")
	if !reflect.DeepEqual(p.Args, []string{"-m", "history_shorts", "render", "--script", "/w/s.json", "--out", "/w/p/preview.mp4", "--preview"}) {
		t.Fatalf("%+v", p.Args)
	}
	if len(p.Env) == 0 {
		t.Fatal("env not set")
	}
}

func TestRenderCmd(t *testing.T) {
	c := RenderCmd(st, "/w/s.json", "/w/voice", "/w/r/v1.mp4", "/r/s/voices/narrator_mid.json", "a.mp3")
	want := []string{"tools/make_video.py", "--script", "/w/s.json", "--work", "/w/voice", "--out", "/w/r/v1.mp4",
		"--music", "/r/v/music/a.mp3", "--music-volume", "0.25",
		"--voice-cmd", "/r/s/.venv/bin/make-voice-free voice {text} {wav} --voice /r/s/voices/narrator_mid.json --allow-noncommercial"}
	if c.Name != st.VideoPython || c.Dir != "/r/v" || !reflect.DeepEqual(c.Args, want) {
		t.Fatalf("%+v", c.Args)
	}
	c = RenderCmd(st, "/w/s.json", "/w/voice", "/w/r/v1.mp4", "/p.json", "")
	for _, a := range c.Args {
		if a == "--music" {
			t.Fatal("music flag without music")
		}
	}
}

func shlexSplit(t *testing.T, s string) []string {
	t.Helper()
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 missing")
	}
	out, err := exec.Command(py, "-c", "import shlex,sys\nfor a in shlex.split(sys.argv[1]): print(a)", s).Output()
	if err != nil {
		t.Fatal(err)
	}
	var parts []string
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	for sc.Scan() {
		parts = append(parts, sc.Text())
	}
	return parts
}

func TestVoiceCmdTemplateQuotes(t *testing.T) {
	bin := "/Users/x/My Code/mvf/.venv/bin/make-voice-free"
	got := VoiceCmdTemplate(bin, "/a/voices/narrator_mid.json")
	if got != "'/Users/x/My Code/mvf/.venv/bin/make-voice-free' voice {text} {wav} --voice /a/voices/narrator_mid.json --allow-noncommercial" {
		t.Fatalf("%s", got)
	}
	weird := "/Users/x/Tri's videos/p.json"
	parts := shlexSplit(t, VoiceCmdTemplate(bin, weird))
	want := []string{bin, "voice", "{text}", "{wav}", "--voice", weird, "--allow-noncommercial"}
	if !reflect.DeepEqual(parts, want) {
		t.Fatalf("%q", parts)
	}
}

func TestParseValidate(t *testing.T) {
	out := "WARN script.json › slides[1].subtitle: text auto-shrunk to 42 px\n" +
		"script.json › slides[2].scene.layers[4].x: must be 0–1080\n" +
		"ERROR cannot read theme\n" +
		"1 errors, 1 warnings\n"
	errs, warns := ParseValidate(out)
	if len(errs) != 2 || len(warns) != 1 || !strings.Contains(errs[0], "layers[4].x") {
		t.Fatalf("errs %v warns %v", errs, warns)
	}
	if !strings.HasPrefix(warns[0], "script.json › slides[1]") {
		t.Fatalf("warn prefix kept: %q", warns[0])
	}
}

func TestProgressFromLog(t *testing.T) {
	f, err := os.Open("testdata/make_video.log")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var p Progress
	var steps []Step
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		if p.Feed(sc.Text()) && (len(steps) == 0 || steps[len(steps)-1] != p.Step) {
			steps = append(steps, p.Step)
		}
	}
	want := []Step{StepValidate, StepExport, StepVoice, StepAudio, StepRender}
	if !reflect.DeepEqual(steps, want) {
		t.Fatalf("steps %v", steps)
	}
	if p.VoiceDone != 3 || p.VoiceID != "that-thu" {
		t.Fatalf("voice %d %q", p.VoiceDone, p.VoiceID)
	}
	if (&Progress{}).Feed("Paired 15 voices") {
		t.Fatal("non-command line changed progress")
	}
}

func TestPendingVoices(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("Lời A\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "a.wav"), nil, 0o644)
	os.WriteFile(filepath.Join(dir, "b.txt"), []byte("Lời cũ\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "b.wav"), nil, 0o644)
	os.WriteFile(filepath.Join(dir, "d.txt"), []byte("Lời D\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "d.flac"), nil, 0o644)
	s := &scriptmodel.Script{Slides: []scriptmodel.Slide{
		{ID: "a", Narration: "Lời A"},
		{ID: "b", Narration: "Lời mới"},
		{ID: "c", Narration: "Lời C"},
		{ID: "d", Narration: "Lời D"},
		{ID: "e"},
	}}
	if n := PendingVoices(dir, s); n != 2 {
		t.Fatalf("pending %d", n)
	}
}

// A voice older than its .txt is re-recorded by make_video.py even though the text matches, and
// the .txt is compared the way export-narration normalises it.
func TestPendingVoicesFollowsMakeVideo(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	write := func(name, body string, mod time.Time) {
		p := filepath.Join(dir, name)
		os.WriteFile(p, []byte(body), 0o644)
		os.Chtimes(p, mod, mod)
	}
	write("stale.txt", "Lời\n", now)
	write("stale.wav", "", now.Add(-time.Minute)) // recording failed after the text changed
	write("tidy.txt", "Dòng một\nDòng hai\n", now.Add(-time.Minute))
	write("tidy.wav", "", now)
	s := &scriptmodel.Script{Slides: []scriptmodel.Slide{
		{ID: "stale", Narration: "Lời"},
		{ID: "tidy", Narration: "\nDòng một  \r\nDòng hai\t\n\n"},
	}}
	if n := PendingVoices(dir, s); n != 1 {
		t.Fatalf("pending %d, want 1 (only stale)", n)
	}
}

func TestReportAndStarts(t *testing.T) {
	r, err := ReadReport("testdata/report.json")
	if err != nil {
		t.Fatal(err)
	}
	starts := SlideStarts(r)
	for i, w := range []float64{0, 4.867, 9.8} {
		if math.Abs(starts[i]-w) > 1e-9 {
			t.Fatalf("starts %v", starts[:3])
		}
	}
	if ReportPath("/a/v1.mp4") != "/a/v1.report.json" {
		t.Fatal("ReportPath")
	}
	s := &scriptmodel.Script{Slides: []scriptmodel.Slide{{ID: "one"}, {ID: "two"}}}
	n := scriptmodel.Notes{Slides: map[string]scriptmodel.SlideNote{
		"one": {TimeHint: "0:00 – 0:08"},
		"two": {TimeHint: "0:08 – 0:13"},
	}}
	w := TimingWarnings(s, n, r)
	if len(w) != 1 || w[0].SlideID != "one" || !strings.Contains(w[0].Message, "4.9s") {
		t.Fatalf("%+v", w)
	}
}

func TestTail(t *testing.T) {
	if got := Tail("a\nb\nc\n", 2); !reflect.DeepEqual(got, []string{"b", "c"}) {
		t.Fatalf("%v", got)
	}
	if got := Tail("", 3); len(got) != 0 {
		t.Fatalf("%v", got)
	}
}

type failClaude struct{}

func (failClaude) Run(_ context.Context, c runner.Cmd, _ func(string)) (runner.Result, error) {
	if c.Name == "/n/bin/claude" {
		return runner.Result{}, errors.New("no such file")
	}
	return runner.Result{Output: "ok 1.0\n"}, nil
}

func TestDoctorReportsFailure(t *testing.T) {
	checks := Doctor(context.Background(), st, failClaude{})
	if len(checks) != 6 {
		t.Fatalf("%d checks", len(checks))
	}
	for _, c := range checks {
		if strings.Contains(c.Name, "artwork --dir") {
			continue // see TestDoctorArtworkDir
		}
		isClaude := strings.Contains(strings.ToLower(c.Name), "claude")
		if isClaude && (c.OK || !strings.HasPrefix(c.Detail, "Không chạy được")) {
			t.Fatalf("claude check %+v", c)
		}
		if !isClaude && (!c.OK || c.Detail != "ok 1.0") {
			t.Fatalf("check %+v", c)
		}
	}
}

func TestShotErrorsKeepsCharacterRules(t *testing.T) {
	out := strings.Join([]string{
		"0 errors, 2 warnings",
		`ERROR s.json › slides[2].moves[0]: moves of "camera" in shot "x" overlap on scale, x, y: starts at 1s and 2s`,
		`ERROR s.json › slides[5].moves[0]: character actor "le_loi" reaches the head of "tuong_3" while it moves`,
		`ERROR s.json › slides[6].moves[1]: character actor "a" overlaps the title during shot "x" (union box …)`,
		`ERROR s.json › slides[7].moves[0]: character actor "b" stands in a formation: it cannot move`,
		"4 errors, 0 warnings",
	}, "\n")
	got := ShotErrors(out)
	if len(got) != 3 || !strings.Contains(got[0], "reaches the head") {
		t.Fatalf("%q", got)
	}
	if !ShotCheckStarted("history-shorts-preview-abc123") || ShotCheckStarted("history-shorts-living-1") {
		t.Fatal("ShotCheckStarted")
	}
}

func TestArtworkCmds(t *testing.T) {
	c := ArtworkCheckCmd(st, "/w/v/artwork/.tmp", "ngai")
	want := []string{"-m", "history_shorts", "artwork", "check", "--dir", "/w/v/artwork/.tmp", "--name", "ngai"}
	if c.Name != st.VideoPython || c.Dir != "/r/v" || !reflect.DeepEqual(c.Args, want) {
		t.Fatalf("%+v", c)
	}
	p := ArtworkPreviewCmd(st, "/w/a", "ngai", "/w/a/ngai.png")
	want = []string{"-m", "history_shorts", "artwork", "preview", "--dir", "/w/a", "--name", "ngai", "--out", "/w/a/ngai.png", "--phases", "1"}
	if !reflect.DeepEqual(p.Args, want) || len(p.Env) == 0 {
		t.Fatalf("%+v", p)
	}
}

func TestParseArtworkCheck(t *testing.T) {
	ok, errs := ParseArtworkCheck("ngai: ok\n", "ngai")
	if !ok || len(errs) != 0 {
		t.Fatalf("ok: %v %v", ok, errs)
	}
	ok, errs = ParseArtworkCheck("ERROR artwork/ngai.json › parts[0].fill.color: unknown palette key 'x'\nERROR artwork/ngai.json › parts[1].d: bad\n", "ngai")
	if ok || len(errs) != 2 || errs[0] != "artwork/ngai.json › parts[0].fill.color: unknown palette key 'x'" {
		t.Fatalf("errors: %v %q", ok, errs)
	}
	ok, errs = ParseArtworkCheck("ERROR unknown artwork 'ngai' (in /w/a)\n", "ngai")
	if ok || len(errs) != 1 || !strings.HasPrefix(errs[0], "unknown artwork") {
		t.Fatalf("unknown: %v %q", ok, errs)
	}
	if ok, _ := ParseArtworkCheck("other: ok\n", "ngai"); ok {
		t.Fatal("ok for another name")
	}
}

type helpRunner struct{ help string }

func (h helpRunner) Run(_ context.Context, c runner.Cmd, _ func(string)) (runner.Result, error) {
	if len(c.Args) >= 4 && c.Args[2] == "artwork" {
		return runner.Result{Output: h.help}, nil
	}
	return runner.Result{Output: "ok 1.0\n"}, nil
}

func TestDoctorArtworkDir(t *testing.T) {
	find := func(cs []Check) Check {
		for _, c := range cs {
			if strings.Contains(c.Name, "artwork --dir") {
				return c
			}
		}
		t.Fatal("no artwork check")
		return Check{}
	}
	good := find(Doctor(context.Background(), st, helpRunner{"usage: check [--name NAME] [--dir DIR]\n"}))
	if !good.OK {
		t.Fatalf("%+v", good)
	}
	bad := find(Doctor(context.Background(), st, helpRunner{"usage: check [--name NAME]\n"}))
	if bad.OK || bad.Detail != "make-video-free chưa hỗ trợ hình riêng cho từng video (cần gộp M14 vào develop)" {
		t.Fatalf("%+v", bad)
	}
}

func TestRemixCmd(t *testing.T) {
	work := t.TempDir()
	os.WriteFile(filepath.Join(work, "audio_manifest.json"), []byte("{}"), 0o644)
	s := st
	s.MusicVolume = 0.3
	c := RemixCmd(s, "/w/script.v2.json", work, "/w/renders/v2-r5.mp4", "/w/renders/v2-r6.mp4", "nen.mp3")
	got := strings.Join(c.Args, " ")
	for _, want := range []string{"-m history_shorts remix --script /w/script.v2.json --video /w/renders/v2-r5.mp4 --out /w/renders/v2-r6.mp4",
		"--audio " + filepath.Join(work, "audio_manifest.json"), "--music ", "nen.mp3 --music-volume 0.30"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %q", want, got)
		}
	}
	if c.Name != s.VideoPython || c.Dir != s.VideoRepo {
		t.Fatalf("%+v", c)
	}
	quiet := strings.Join(RemixCmd(s, "/w/s.json", t.TempDir(), "/a.mp4", "/b.mp4", "").Args, " ")
	if strings.Contains(quiet, "--music") || strings.Contains(quiet, "--audio") {
		t.Fatalf("%q", quiet)
	}
}

func TestShotErrorsKeepsCutOffHeads(t *testing.T) {
	out := `ERROR s.json › slides[2].moves[0]: character "due" has its head cut off at the top of the picture in shot "k" (head top at screen y -85, the picture starts at 290, 5.7 s into the shot): lower the camera "y", zoom in less, or make the figure shorter
1 errors, 0 warnings`
	if got := ShotErrors(out); len(got) != 1 || !strings.Contains(got[0], "head cut off") {
		t.Fatalf("%q", got)
	}
}
