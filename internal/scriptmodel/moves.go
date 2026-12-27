package scriptmodel

import (
	"encoding/json"
	"fmt"
	"math"
)

// MoveOverlap is one timeline error of an animated script: a move of Actor on an earlier slide of
// Shot is still running on Props when move number Move of slide Slide starts. Earlier and Later
// are the start times of the two moves, in seconds from the video start.
type MoveOverlap struct {
	Slide, Move    int
	Actor, Shot    string
	Props          []string
	Earlier, Later float64
}

const (
	trimGap = 0.05 // seconds left between the two moves: more than a frame of rounding at 24 fps
	minMove = 0.5  // a move cut shorter than this would jump, so it is not trimmed
)

type moveFields struct {
	Actor string                     `json:"actor"`
	For   float64                    `json:"for"`
	To    map[string]json.RawMessage `json:"to"`
	Param map[string]json.RawMessage `json:"param"`
}

func (m moveFields) drives(props []string) bool {
	for _, p := range props {
		if _, ok := m.To[p]; ok {
			return true
		}
		for name := range m.Param {
			if "param."+name == p {
				return true
			}
		}
	}
	return false
}

// WithMovesTrimmed returns the full script JSON with the earlier move of every overlap shortened
// to end just before the later one starts, and the ids of the slides it changed. Only "for" of
// those moves changes. It fails when an overlap cannot be solved that way.
func (s *Script) WithMovesTrimmed(overlaps []MoveOverlap) ([]byte, []string, error) {
	slides := copySlides(s.slides)
	moves := map[int][]*object{} // parsed moves of the slides looked at
	load := func(slide int) ([]*object, error) {
		if ms, ok := moves[slide]; ok {
			return ms, nil
		}
		var list []json.RawMessage
		if raw, ok := slides[slide].vals["moves"]; ok {
			if err := json.Unmarshal(raw, &list); err != nil {
				return nil, fmt.Errorf("slides[%d].moves: %w", slide, err)
			}
		}
		ms := make([]*object, len(list))
		for i, raw := range list {
			o, err := parseObject(raw)
			if err != nil {
				return nil, fmt.Errorf("slides[%d].moves[%d]: %w", slide, i, err)
			}
			ms[i] = o
		}
		moves[slide] = ms
		return ms, nil
	}
	// find is the move that is still running: the nearest earlier slide's last move of the actor
	// on the same property that is longer than the time between the two starts.
	find := func(o MoveOverlap) (*object, int, error) {
		for i := o.Slide - 1; i >= 0 && s.Slides[i].Shot == o.Shot; i-- {
			ms, err := load(i)
			if err != nil {
				return nil, 0, err
			}
			for n := len(ms) - 1; n >= 0; n-- {
				f := fieldsOfMove(ms[n])
				if f.Actor == o.Actor && f.drives(o.Props) && f.For > o.Later-o.Earlier {
					return ms[n], i, nil
				}
			}
		}
		return nil, 0, fmt.Errorf("slides[%d].moves[%d]: không tìm thấy chuyển động bị chồng", o.Slide, o.Move)
	}

	type key struct {
		actor   string
		earlier float64
	}
	done := map[key]*object{} // one long move can run into several later slides
	changed := map[int]bool{}
	for _, o := range overlaps {
		if o.Slide < 0 || o.Slide >= len(s.Slides) || s.Slides[o.Slide].Shot != o.Shot {
			return nil, nil, fmt.Errorf("slides[%d] không thuộc cảnh quay %q", o.Slide, o.Shot)
		}
		length := math.Floor((o.Later-o.Earlier-trimGap)*100+1e-6) / 100
		if length < minMove {
			return nil, nil, fmt.Errorf("slides[%d].moves[%d]: không đủ thời gian để rút ngắn chuyển động", o.Slide, o.Move)
		}
		k := key{o.Actor, o.Earlier}
		move, seen := done[k]
		if !seen {
			m, slide, err := find(o)
			if err != nil {
				return nil, nil, err
			}
			move, done[k], changed[slide] = m, m, true
		}
		if fieldsOfMove(move).For > length {
			if err := move.set("for", length); err != nil {
				return nil, nil, err
			}
		}
	}
	var ids []string
	for i := range slides {
		if !changed[i] {
			continue
		}
		if err := slides[i].set("moves", moves[i]); err != nil {
			return nil, nil, err
		}
		ids = append(ids, s.Slides[i].ID)
	}
	out, err := s.render(slides)
	return out, ids, err
}

func fieldsOfMove(o *object) moveFields {
	var f moveFields
	b, _ := o.MarshalJSON()
	_ = json.Unmarshal(b, &f)
	return f
}
