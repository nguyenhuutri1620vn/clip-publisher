package pipeline

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"clip-publisher/internal/config"
	"clip-publisher/internal/runner"
)

func write(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "script.json")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func settings3D() config.Settings {
	s := st // the shared 2D test settings, plus make-video-3d
	s.Video3DRepo = "/r/v3"
	s.Video3DPython = "/r/v3/.venv/bin/python"
	return s
}

func TestEngineOf(t *testing.T) {
	cases := map[string]Engine{
		`{"schema_version": "3d-1.0", "slides": []}`: Engine3D,
		`{"schema_version": "2.6"}`:                  Engine2D,
		`{}`:                                         Engine2D,
		`not json`:                                   Engine2D,
	}
	for body, want := range cases {
		if got := EngineOf([]byte(body)); got != want {
			t.Errorf("%s: got %s want %s", body, got, want)
		}
	}
	if EngineOfFile("/no/such/file.json") != Engine2D {
		t.Fatal("missing file must be 2D")
	}
}

func TestCommandsFollowTheScriptEngine(t *testing.T) {
	s := settings3D()
	p3 := write(t, `{"schema_version": "3d-1.0"}`)
	p2 := write(t, `{"schema_version": "2.6"}`)

	v := ValidateCmd(s, p3)
	if v.Name != "/r/v3/.venv/bin/python" || v.Dir != "/r/v3" || strings.Join(v.Args, " ") != "-m scene3d validate --script "+p3 {
		t.Fatalf("3D validate: %+v", v)
	}
	if v := ValidateCmd(s, p2); v.Name != st.VideoPython || v.Args[1] != "history_shorts" {
		t.Fatalf("2D validate: %+v", v)
	}
	pv := PreviewCmd(s, p3, "/w/p.mp4")
	if pv.Dir != "/r/v3" || strings.Join(pv.Args, " ") != "-m scene3d render --script "+p3+" --out /w/p.mp4 --preview" {
		t.Fatalf("3D preview: %+v", pv)
	}
	r := RenderCmd(s, p3, "/w/voice", "/w/r.mp4", "/voices/narrator_mid.json", "")
	if r.Name != "/r/v3/.venv/bin/python" || r.Dir != "/r/v3" || r.Args[0] != "tools/make_video.py" {
		t.Fatalf("3D render: %+v", r)
	}
	if !strings.Contains(strings.Join(r.Args, " "), "--voice-cmd") {
		t.Fatalf("3D render needs the voice command: %v", r.Args)
	}
	if r := RenderCmd(s, p2, "/w/voice", "/w/r.mp4", "/v.json", ""); r.Dir != st.VideoRepo {
		t.Fatalf("2D render: %+v", r)
	}
	m := RemixCmd(s, p3, "/w/voice", "/w/a.mp4", "/w/b.mp4", "")
	if m.Dir != "/r/v3" || m.Args[1] != "scene3d" || m.Args[2] != "remix" {
		t.Fatalf("3D remix: %+v", m)
	}
}

type neverRun struct{}

func (neverRun) Run(context.Context, runner.Cmd, func(string)) (runner.Result, error) {
	panic("must not run a probe for a 3D script")
}

func TestRemixAlwaysSupportedFor3D(t *testing.T) {
	p3 := write(t, `{"schema_version": "3d-1.0"}`)
	if !RemixSupported(context.Background(), settings3D(), neverRun{}, p3) {
		t.Fatal("make-video-3d always has remix")
	}
}

func TestLinkedVersions(t *testing.T) {
	for script, want := range map[string]bool{
		`{"schema_version": "3d-2.0"}`: true, `{"schema_version": "3d-1.0"}`: false, `{"schema_version": "2.6"}`: false, `nonsense`: false,
	} {
		if IsLinked([]byte(script)) != want {
			t.Errorf("IsLinked(%s) != %v", script, want)
		}
	}
	if EngineOf([]byte(`{"schema_version": "3d-2.0"}`)) != Engine3D {
		t.Error("a linked film is rendered by make-video-3d")
	}
}

func TestRenderProgressOfALinkedFilm(t *testing.T) {
	p := Progress{}
	p.Feed("$ /r/v3/.venv/bin/python -m scene3d render --script s.json --out o.mp4")
	steps := []struct {
		line        string
		changed     bool
		part        string
		done, total int
		left        float64
	}{
		{"sculpting 4 figure(s), kept for later films", false, "", 0, 0, -1},
		{"sculpted figure 3/4", true, "figures", 3, 4, -1},
		{"frame 60/2900 (31 min left)", true, "frames", 60, 2900, 1860},
		{"rendered slide 1/15", false, "frames", 60, 2900, 1860},
		{"frame 2900/2900 (0 min left)", true, "frames", 2900, 2900, 0},
	}
	for _, s := range steps {
		if p.Feed(s.line) != s.changed || p.RenderPart != s.part || p.RenderDone != s.done || p.RenderTotal != s.total || p.LeftSec != s.left {
			t.Fatalf("%q: %+v", s.line, p)
		}
	}
	old := Progress{}
	if !old.Feed("rendered slide 2/5") || old.RenderPart != "slides" || old.RenderDone != 2 || old.RenderTotal != 5 {
		t.Fatalf("3d-1.0 progress %+v", old)
	}
}

func TestProgressFrom3DLog(t *testing.T) {
	var p Progress
	lines := []string{
		"$ /r/v3/.venv/bin/python -m scene3d validate --script s.json",
		"$ /r/v3/.venv/bin/python -m scene3d export-narration --script s.json --out w",
		"$ /voice voice w/mo-dau.txt w/mo-dau.wav --voice v.json --allow-noncommercial",
		"$ /r/v3/.venv/bin/python -m scene3d audio-manifest --script s.json --dir w",
		"$ /r/v3/.venv/bin/python -m scene3d render --script s.json --out o.mp4 --audio w/audio_manifest.json",
	}
	want := []Step{StepValidate, StepExport, StepVoice, StepAudio, StepRender}
	for i, l := range lines {
		if !p.Feed(l) || p.Step != want[i] {
			t.Fatalf("line %d: step %s want %s", i, p.Step, want[i])
		}
	}
	if p.VoiceDone != 1 || p.VoiceID != "mo-dau" {
		t.Fatalf("voice progress %+v", p)
	}
}
