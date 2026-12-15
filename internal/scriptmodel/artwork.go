package scriptmodel

import (
	"encoding/json"
	"fmt"
)

// artworkLayer reports whether raw is {"type": "artwork", "name": name}.
func artworkLayer(raw json.RawMessage, name string) bool {
	var l struct {
		Type string `json:"type"`
		Name string `json:"name"`
	}
	return json.Unmarshal(raw, &l) == nil && l.Type == "artwork" && l.Name == name
}

// sceneLayers returns a slide's scene object and its layers, or nils when it has none.
func sceneLayers(slide *object) (*object, []json.RawMessage, error) {
	raw, ok := slide.vals["scene"]
	if !ok || string(raw) == "null" {
		return nil, nil, nil
	}
	scene, err := parseObject(raw)
	if err != nil {
		return nil, nil, nil // not an object: nothing of ours to edit
	}
	lr, ok := scene.vals["layers"]
	if !ok {
		return scene, nil, nil
	}
	var layers []json.RawMessage
	if err := json.Unmarshal(lr, &layers); err != nil {
		return nil, nil, fmt.Errorf("scene.layers: %w", err)
	}
	return scene, layers, nil
}

// ArtworkSlides lists the ids of the slides with an artwork layer named name.
func (s *Script) ArtworkSlides(name string) []string {
	var out []string
	for i, o := range s.slides {
		_, layers, _ := sceneLayers(o)
		for _, l := range layers {
			if artworkLayer(l, name) {
				out = append(out, s.Slides[i].ID)
				break
			}
		}
	}
	return out
}

// WithArtworkReplaced points every artwork layer named name at replacement, or removes those
// layers when replacement is "". Key order and every other field are kept; when no layer uses
// name the bytes Parse read are returned unchanged.
func (s *Script) WithArtworkReplaced(name, replacement string) ([]byte, error) {
	slides := copySlides(s.slides)
	changed := false
	for _, o := range slides {
		scene, layers, err := sceneLayers(o)
		if err != nil {
			return nil, err
		}
		out := make([]json.RawMessage, 0, len(layers))
		hit := false
		for _, l := range layers {
			if !artworkLayer(l, name) {
				out = append(out, l)
				continue
			}
			hit = true
			if replacement == "" {
				continue
			}
			lo, err := parseObject(l)
			if err != nil {
				return nil, err
			}
			if err := lo.set("name", replacement); err != nil {
				return nil, err
			}
			b, err := lo.MarshalJSON()
			if err != nil {
				return nil, err
			}
			out = append(out, b)
		}
		if !hit {
			continue
		}
		changed = true
		if err := scene.set("layers", out); err != nil {
			return nil, err
		}
		b, err := scene.MarshalJSON()
		if err != nil {
			return nil, err
		}
		o.vals["scene"] = b
	}
	if !changed {
		return append([]byte(nil), s.raw...), nil
	}
	return s.render(slides)
}

// SlideArtwork lists the artwork names one slide's layers use, in order, each once.
func (s *Script) SlideArtwork(id string) []string {
	i, err := s.index(id)
	if err != nil {
		return nil
	}
	_, layers, _ := sceneLayers(s.slides[i])
	var out []string
	seen := map[string]bool{}
	for _, l := range layers {
		var v struct {
			Type string `json:"type"`
			Name string `json:"name"`
		}
		if json.Unmarshal(l, &v) == nil && v.Type == "artwork" && v.Name != "" && !seen[v.Name] {
			seen[v.Name] = true
			out = append(out, v.Name)
		}
	}
	return out
}
