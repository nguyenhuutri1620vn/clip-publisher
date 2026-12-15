package scriptmodel

import (
	"encoding/json"
	"fmt"
)

// SfxCue is one sound cue of a slide: a synthesized Sound or the owner's File (kept as is).
type SfxCue struct {
	Sound    string   `json:"sound,omitempty"`
	File     string   `json:"file,omitempty"`
	At       float64  `json:"at"`
	GainDB   *float64 `json:"gainDb,omitempty"`
	Duration *float64 `json:"duration,omitempty"`
	Shake    bool     `json:"shake,omitempty"`
}

// Effects are the per-slide effect fields the owner picks directly in the app. An empty string
// or list means "not set", so the renderer's default applies (the key is left out of the slide).
type Effects struct {
	Motion     string   `json:"motion"`
	Transition string   `json:"transition"`
	TextIn     string   `json:"textIn"`
	Tone       string   `json:"tone"`
	Living     bool     `json:"living"`
	Particles  []string `json:"particles"`
	Sfx        []SfxCue `json:"sfx"`
}

type sfxJSON struct {
	Sound    string   `json:"sound,omitempty"`
	File     string   `json:"file,omitempty"`
	At       float64  `json:"at"`
	GainDB   *float64 `json:"gain_db,omitempty"`
	Duration *float64 `json:"duration,omitempty"`
	Shake    bool     `json:"shake,omitempty"`
}

type effectsJSON struct {
	Motion     string          `json:"motion"`
	Transition string          `json:"transition"`
	TextIn     string          `json:"text_in"`
	Tone       string          `json:"tone"`
	Living     bool            `json:"living"`
	Particles  json.RawMessage `json:"particles"`
	Sfx        []sfxJSON       `json:"sfx"`
}

func parseEffects(raw json.RawMessage) Effects {
	var f effectsJSON
	_ = json.Unmarshal(raw, &f)
	e := Effects{Motion: f.Motion, Transition: f.Transition, TextIn: f.TextIn, Tone: f.Tone, Living: f.Living,
		Particles: []string{}, Sfx: []SfxCue{}}
	var one string
	var many []string
	switch {
	case json.Unmarshal(f.Particles, &one) == nil && one != "" && one != "none":
		e.Particles = []string{one}
	case json.Unmarshal(f.Particles, &many) == nil:
		for _, p := range many {
			if p != "" && p != "none" {
				e.Particles = append(e.Particles, p)
			}
		}
	}
	for _, c := range f.Sfx {
		e.Sfx = append(e.Sfx, SfxCue{Sound: c.Sound, File: c.File, At: c.At, GainDB: c.GainDB, Duration: c.Duration, Shake: c.Shake})
	}
	return e
}

// WithSlideEffects returns the full script JSON with one slide's effect fields replaced by e.
// Other fields of the slide keep their value and order.
func (s *Script) WithSlideEffects(id string, e Effects) ([]byte, error) {
	i, err := s.index(id)
	if err != nil {
		return nil, err
	}
	slides := copySlides(s.slides)
	o := slides[i]
	for k, v := range map[string]string{"motion": e.Motion, "transition": e.Transition, "text_in": e.TextIn, "tone": e.Tone} {
		if err := setOrDrop(o, k, v, v == ""); err != nil {
			return nil, err
		}
	}
	if err := setOrDrop(o, "living", true, !e.Living); err != nil {
		return nil, err
	}
	var particles any
	switch len(e.Particles) {
	case 0:
	case 1:
		particles = e.Particles[0]
	default:
		particles = e.Particles
	}
	if err := setOrDrop(o, "particles", particles, particles == nil); err != nil {
		return nil, err
	}
	cues := make([]sfxJSON, 0, len(e.Sfx))
	for n, c := range e.Sfx {
		if (c.Sound == "") == (c.File == "") {
			return nil, fmt.Errorf("âm thanh thứ %d: chọn một âm thanh", n+1)
		}
		cues = append(cues, sfxJSON{Sound: c.Sound, File: c.File, At: c.At, GainDB: c.GainDB, Duration: c.Duration, Shake: c.Shake})
	}
	if err := setOrDrop(o, "sfx", cues, len(cues) == 0); err != nil {
		return nil, err
	}
	return s.render(slides)
}

func setOrDrop(o *object, k string, v any, drop bool) error {
	if drop {
		o.remove(k)
		return nil
	}
	return o.set(k, v)
}
