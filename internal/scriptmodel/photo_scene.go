package scriptmodel

import (
	"encoding/json"
	"fmt"
)

// ImageSchema is the schema that has the "image" layer (make-video-free M13).
const ImageSchema = "2.5"

// sceneFields are the slide keys a photo scene changes; prev keeps their earlier values.
var sceneFields = []string{"scene", "living", "motion", "particles", "transition"}

// keptWithPhoto are the atmosphere layers a photo scene keeps.
var keptWithPhoto = map[string]bool{"birds": true, "clouds": true, "lanterns": true}

// WithSlidePhoto puts a real photo in its frame on a slide (WithSlideImage, kind photo, fit frame).
func (s *Script) WithSlidePhoto(id, file, credit string) ([]byte, json.RawMessage, error) {
	return s.WithSlideImage(id, file, "photo", "frame", credit)
}

// WithSlideImage makes a slide's scene one "image" layer over its birds/clouds/lanterns layers,
// turns the slide living with a push_in and dust, and sets schema 2.5. prev holds the slide's
// earlier scene, living, motion, particles and transition (absent keys left out).
func (s *Script) WithSlideImage(id, file, kind, fit, credit string) ([]byte, json.RawMessage, error) {
	i, err := s.index(id)
	if err != nil {
		return nil, nil, err
	}
	slides := copySlides(s.slides)
	o := slides[i]
	prevObj := &object{vals: map[string]json.RawMessage{}}
	for _, k := range sceneFields {
		if v, ok := o.vals[k]; ok {
			prevObj.keys = append(prevObj.keys, k)
			prevObj.vals[k] = v
		}
	}
	prev, err := prevObj.MarshalJSON()
	if err != nil {
		return nil, nil, err
	}
	_, layers, err := sceneLayers(o)
	if err != nil {
		return nil, nil, err
	}
	kept := []json.RawMessage{}
	for _, l := range layers {
		var t struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(l, &t) == nil && keptWithPhoto[t.Type] {
			kept = append(kept, l)
		}
	}
	img := &object{vals: map[string]json.RawMessage{}}
	for _, kv := range [][2]string{{"type", "image"}, {"file", file}, {"kind", kind}, {"fit", fit}, {"credit", credit}} {
		if kv[1] == "" {
			continue
		}
		if err := img.set(kv[0], kv[1]); err != nil {
			return nil, nil, err
		}
	}
	ib, _ := img.MarshalJSON()
	scene := &object{vals: map[string]json.RawMessage{}}
	if err := scene.set("layers", append(kept, ib)); err != nil {
		return nil, nil, err
	}
	sb, _ := scene.MarshalJSON()
	// Existing keys keep their place; new ones go last, in this order.
	for _, kv := range []struct {
		k string
		v any
	}{{"scene", json.RawMessage(sb)}, {"living", true}, {"motion", "push_in"}, {"particles", []string{"dust"}}} {
		if err := o.set(kv.k, kv.v); err != nil {
			return nil, nil, err
		}
	}
	top := copyObject(s.top)
	if err := top.set("schema_version", ImageSchema); err != nil {
		return nil, nil, err
	}
	out, err := s.renderWith(top, slides)
	return out, prev, err
}

// WithSlidePhotoRemoved puts back the fields WithSlideImage saved in prev (a field absent from
// prev is removed). Text, sources and claim are left alone; schema_version stays.
func (s *Script) WithSlidePhotoRemoved(id string, prev json.RawMessage) ([]byte, error) {
	i, err := s.index(id)
	if err != nil {
		return nil, err
	}
	p, err := parseObject(prev)
	if err != nil {
		return nil, fmt.Errorf("không đọc được cảnh trước khi thêm ảnh: %w", err)
	}
	slides := copySlides(s.slides)
	o := slides[i]
	for _, k := range sceneFields {
		if v, ok := p.vals[k]; ok {
			if err := o.set(k, v); err != nil {
				return nil, err
			}
		} else {
			o.del(k)
		}
	}
	return s.render(slides)
}
