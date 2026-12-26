package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"clip-publisher/internal/config"
	"clip-publisher/internal/runner"
)

// EffectCatalog is the list of effect names make-video-free accepts. It is read from
// history_shorts.script_config at run time, so the contract stays the single source of truth.
type EffectCatalog struct {
	Motions          []string   `json:"MOTION_NAMES"`
	V25Motions       []string   `json:"V25_MOTIONS"`
	Transitions      []string   `json:"TRANSITION_NAMES"`
	V25Transitions   []string   `json:"V25_TRANSITIONS"`
	Tones            []string   `json:"TONE_NAMES"`
	TextIns          []string   `json:"TEXT_IN_NAMES"`
	Particles        []string   `json:"PARTICLE_NAMES"`
	V25Particles     []string   `json:"V25_PARTICLE_NAMES"`
	Sounds           []string   `json:"SOUND_NAMES"`
	BedSounds        []string   `json:"BED_SOUNDS"`
	HitSounds        []string   `json:"HIT_SOUNDS"`
	MaxSfx           int        `json:"MAX_SFX"`
	MaxParticleKinds int        `json:"MAX_PARTICLE_KINDS"`
	GainDB           [2]float64 `json:"SFX_GAIN_DB"`
	BedSeconds       [2]float64 `json:"BED_SECONDS"`
	ImageSchema      string     `json:"IMAGE_SCHEMA_VERSION"`
}

// EffectOptions is what one script may use: the catalog filtered by its schema_version.
type EffectOptions struct {
	Motions          []string   `json:"motions"`
	Transitions      []string   `json:"transitions"`
	Tones            []string   `json:"tones"`
	TextIns          []string   `json:"textIns"`
	Particles        []string   `json:"particles"`
	Sounds           []string   `json:"sounds"`
	BedSounds        []string   `json:"bedSounds"`
	HitSounds        []string   `json:"hitSounds"`
	MaxSfx           int        `json:"maxSfx"`
	MaxParticleKinds int        `json:"maxParticleKinds"`
	GainDB           [2]float64 `json:"gainDb"`
	BedSeconds       [2]float64 `json:"bedSeconds"`
}

const catalogPy = `import json
from history_shorts import script_config as c
keys = ["MOTION_NAMES", "V25_MOTIONS", "TRANSITION_NAMES", "V25_TRANSITIONS", "TONE_NAMES", "TEXT_IN_NAMES",
        "PARTICLE_NAMES", "V25_PARTICLE_NAMES", "SOUND_NAMES", "BED_SOUNDS", "HIT_SOUNDS", "MAX_SFX",
        "MAX_PARTICLE_KINDS", "SFX_GAIN_DB", "BED_SECONDS", "IMAGE_SCHEMA_VERSION"]
print(json.dumps({k: getattr(c, k) for k in keys}))`

// CatalogCmd prints the EffectCatalog as one JSON line.
func CatalogCmd(s config.Settings) runner.Cmd {
	return runner.Cmd{Name: s.VideoPython, Args: []string{"-c", catalogPy}, Dir: s.VideoRepo, Env: env(s),
		Timeout: 30 * time.Second}
}

// LoadEffectCatalog runs CatalogCmd and parses its last output line.
func LoadEffectCatalog(ctx context.Context, r runner.Runner, s config.Settings) (EffectCatalog, error) {
	res, err := r.Run(ctx, CatalogCmd(s), nil)
	if err != nil {
		return EffectCatalog{}, fmt.Errorf("không đọc được danh sách hiệu ứng từ make-video-free: %w", err)
	}
	lines := Tail(res.Output, 1)
	if res.ExitCode != 0 || len(lines) == 0 {
		return EffectCatalog{}, fmt.Errorf("không đọc được danh sách hiệu ứng từ make-video-free: %s",
			strings.Join(Tail(res.Output, 3), " / "))
	}
	var c EffectCatalog
	if err := json.Unmarshal([]byte(lines[0]), &c); err != nil || len(c.Motions) == 0 {
		return EffectCatalog{}, errors.New("danh sách hiệu ứng từ make-video-free không đọc được")
	}
	return c, nil
}

// For returns the options a script with this schema_version may use. "none" is left out: an
// unset field means none (or the renderer default).
func (c EffectCatalog) For(schema string) EffectOptions {
	newer := versionAtLeast(schema, c.ImageSchema)
	pick := func(all, v25 []string) []string {
		out := []string{}
		for _, n := range all {
			if n == "none" || (!newer && contains(v25, n)) {
				continue
			}
			out = append(out, n)
		}
		return out
	}
	kinds := c.MaxParticleKinds
	if !newer {
		kinds = 1 // a pair of particle kinds is new in 2.5
	}
	return EffectOptions{
		Motions: pick(c.Motions, c.V25Motions), Transitions: pick(c.Transitions, c.V25Transitions),
		Tones: pick(c.Tones, nil), TextIns: pick(c.TextIns, nil), Particles: pick(c.Particles, c.V25Particles),
		Sounds: pick(c.Sounds, nil), BedSounds: c.BedSounds, HitSounds: c.HitSounds, MaxSfx: c.MaxSfx,
		MaxParticleKinds: kinds, GainDB: c.GainDB, BedSeconds: c.BedSeconds,
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// versionAtLeast compares "major.minor" versions; an unreadable version counts as older.
func versionAtLeast(have, want string) bool {
	h, okH := parseVersion(have)
	w, okW := parseVersion(want)
	if !okH || !okW {
		return false
	}
	if h[0] != w[0] {
		return h[0] > w[0]
	}
	return h[1] >= w[1]
}

func parseVersion(v string) ([2]int, bool) {
	parts := strings.SplitN(v, ".", 2)
	if len(parts) != 2 {
		return [2]int{}, false
	}
	a, err1 := strconv.Atoi(parts[0])
	b, err2 := strconv.Atoi(parts[1])
	return [2]int{a, b}, err1 == nil && err2 == nil
}
