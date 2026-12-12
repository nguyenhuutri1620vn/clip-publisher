package pipeline

import (
	"context"
	"reflect"
	"testing"

	"clip-publisher/internal/config"
	"clip-publisher/internal/runner"
)

type stubRunner struct {
	out  string
	code int
	got  runner.Cmd
}

func (s *stubRunner) Run(_ context.Context, c runner.Cmd, _ func(string)) (runner.Result, error) {
	s.got = c
	return runner.Result{ExitCode: s.code, Output: s.out}, nil
}

const catalogOut = `some warning line
{"MOTION_NAMES": ["none", "zoom_in", "pan_left", "push_in"], "V25_MOTIONS": ["push_in"], "TRANSITION_NAMES": ["cut", "fade", "zoomthrough"], "V25_TRANSITIONS": ["zoomthrough"], "TONE_NAMES": ["none", "warm"], "TEXT_IN_NAMES": ["none", "fade"], "PARTICLE_NAMES": ["none", "dust", "mist"], "V25_PARTICLE_NAMES": ["mist"], "SOUND_NAMES": ["gong", "wind"], "BED_SOUNDS": ["wind"], "HIT_SOUNDS": ["gong"], "MAX_SFX": 4, "MAX_PARTICLE_KINDS": 2, "SFX_GAIN_DB": [-24.0, 12.0], "BED_SECONDS": [0.5, 14.0], "IMAGE_SCHEMA_VERSION": "2.5"}
`

func TestLoadEffectCatalogFiltersBySchema(t *testing.T) {
	r := &stubRunner{out: catalogOut}
	c, err := LoadEffectCatalog(context.Background(), r, config.Settings{VideoPython: "py", VideoRepo: "/repo"})
	if err != nil {
		t.Fatal(err)
	}
	if r.got.Name != "py" || r.got.Dir != "/repo" || r.got.Args[0] != "-c" {
		t.Fatalf("cmd %+v", r.got)
	}
	o24 := c.For("2.4")
	if !reflect.DeepEqual(o24.Motions, []string{"zoom_in", "pan_left"}) || !reflect.DeepEqual(o24.Transitions, []string{"cut", "fade"}) ||
		!reflect.DeepEqual(o24.Particles, []string{"dust"}) || o24.MaxParticleKinds != 1 || !reflect.DeepEqual(o24.Tones, []string{"warm"}) {
		t.Fatalf("2.4 options %+v", o24)
	}
	o25 := c.For("2.5")
	if !reflect.DeepEqual(o25.Motions, []string{"zoom_in", "pan_left", "push_in"}) || o25.MaxParticleKinds != 2 {
		t.Fatalf("2.5 options %+v", o25)
	}
	if got := c.For("2.10"); len(got.Motions) != 3 {
		t.Fatalf("2.10 is newer than 2.5: %+v", got.Motions)
	}
}

func TestLoadEffectCatalogFails(t *testing.T) {
	if _, err := LoadEffectCatalog(context.Background(), &stubRunner{out: "ModuleNotFoundError", code: 1}, config.Settings{}); err == nil {
		t.Fatal("want error")
	}
}
