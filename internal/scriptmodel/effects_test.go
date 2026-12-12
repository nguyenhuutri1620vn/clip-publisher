package scriptmodel

import (
	"reflect"
	"strings"
	"testing"
)

const effectsScript = `{"schema_version":"2.4","title":"t","slides":[
 {"id":"a","title":"x","narration":"n","motion":"zoom_in","text_in":"fade","living":true,"particles":"embers",
  "scene":{"layers":[]},"sfx":[{"sound":"gong","at":0.3,"gain_db":-4,"shake":true},{"file":"sfx/x.wav","at":1}]},
 {"id":"b","title":"y","particles":["dust","petals"]}]}`

func TestParseEffects(t *testing.T) {
	s, err := Parse([]byte(effectsScript))
	if err != nil {
		t.Fatal(err)
	}
	if s.SchemaVersion != "2.4" {
		t.Fatalf("schema %q", s.SchemaVersion)
	}
	e := s.Slides[0].Effects
	if e.Motion != "zoom_in" || e.TextIn != "fade" || !e.Living || !reflect.DeepEqual(e.Particles, []string{"embers"}) {
		t.Fatalf("effects %+v", e)
	}
	if len(e.Sfx) != 2 || e.Sfx[0].Sound != "gong" || *e.Sfx[0].GainDB != -4 || !e.Sfx[0].Shake || e.Sfx[1].File != "sfx/x.wav" {
		t.Fatalf("sfx %+v", e.Sfx)
	}
	if !reflect.DeepEqual(s.Slides[1].Effects.Particles, []string{"dust", "petals"}) {
		t.Fatalf("particles %+v", s.Slides[1].Effects.Particles)
	}
}

func TestWithSlideEffects(t *testing.T) {
	s, _ := Parse([]byte(effectsScript))
	e := s.Slides[0].Effects
	e.Motion, e.Transition, e.TextIn, e.Living = "pan_left", "fadeblack", "", false
	e.Particles = nil
	e.Sfx = []SfxCue{{Sound: "wind", At: 0, Duration: ptr(3)}, e.Sfx[1]}
	out, err := s.WithSlideEffects("a", e)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	g := got.Slides[0].Effects
	if g.Motion != "pan_left" || g.Transition != "fadeblack" || g.TextIn != "" || g.Living || len(g.Particles) != 0 {
		t.Fatalf("effects %+v", g)
	}
	str := string(out)
	for _, gone := range []string{`"text_in"`, `"living"`, `"particles": "embers"`, `"gong"`} {
		if strings.Contains(str, gone) {
			t.Errorf("%s should be gone:\n%s", gone, str)
		}
	}
	if !strings.Contains(str, `"sound": "wind"`) || !strings.Contains(str, `"file": "sfx/x.wav"`) || !strings.Contains(str, `"scene"`) {
		t.Fatalf("missing cue or scene:\n%s", str)
	}
	// Key order of untouched fields is kept: id, title, narration still come first.
	if strings.Index(str, `"id": "a"`) > strings.Index(str, `"narration"`) {
		t.Fatal("key order changed")
	}

	two, err := s.WithSlideEffects("b", Effects{Particles: []string{"dust", "embers"}})
	if err != nil || !strings.Contains(string(two), "\"embers\"\n") {
		t.Fatalf("pair of particles: %v\n%s", err, two)
	}
	if _, err := s.WithSlideEffects("a", Effects{Sfx: []SfxCue{{At: 1}}}); err == nil {
		t.Fatal("a cue with no sound must fail")
	}
}

func ptr(f float64) *float64 { return &f }
