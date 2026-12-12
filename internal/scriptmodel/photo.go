package scriptmodel

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// photoKeys are the slide fields a photo scene sets; WithSlidePhoto returns their old values so
// WithSlidePhotoRemoved can put the drawn scene back.
var photoKeys = []string{"scene", "living", "motion", "particles", "transition"}

// keptWithPhoto are the drawn layers that stay over a photo (sky life); the rest is replaced.
var keptWithPhoto = map[string]bool{"birds": true, "clouds": true, "lanterns": true}

// photoSchema is the first schema_version with image layers (make-video-free M13).
const photoSchema = "2.5"

// CanHoldPhoto reports why slide id cannot show a photo, or nil. A slide inside a declared
// animated shot (schema 2.6+) cannot: image layers are not supported in shots yet.
func (s *Script) CanHoldPhoto(id string) error {
	i, err := s.index(id)
	if err != nil {
		return err
	}
	var f struct {
		Shot string `json:"shot"`
	}
	_ = json.Unmarshal(s.Slides[i].Raw, &f)
	if f.Shot != "" {
		return fmt.Errorf("Cảnh %s nằm trong cảnh quay hoạt hình %q: make-video-free chưa cho đặt ảnh trong cảnh quay. Ảnh đã được tải và ghi nguồn nhưng chưa hiện trong video", id, f.Shot)
	}
	return nil
}

// WithSlidePhoto returns the script with slide id showing the photo file (relative to the script
// folder) in a frame with caption credit: the scene keeps only its birds, clouds and lanterns, the
// slide becomes living with a push-in and dust, and schema_version is raised to 2.5 when older.
// prev holds the slide's previous scene, living, motion, particles and transition (absent keys
// are left out), for WithSlidePhotoRemoved.
func (s *Script) WithSlidePhoto(id, file, credit string) (out []byte, prev json.RawMessage, err error) {
	return s.WithSlideImage(id, file, "photo", "frame", credit)
}

// WithSlideImage is WithSlidePhoto for any image layer: kind is "photo" or "illustration", fit is
// how make-video-free places it ("frame", "cover", ...). Empty kind, fit or credit are left out.
func (s *Script) WithSlideImage(id, file, kind, fit, credit string) (out []byte, prev json.RawMessage, err error) {
	if err := s.CanHoldPhoto(id); err != nil {
		return nil, nil, err
	}
	i, _ := s.index(id)
	slides := copySlides(s.slides)
	sl := slides[i]

	old := &object{vals: map[string]json.RawMessage{}}
	for _, k := range photoKeys {
		if v, ok := sl.vals[k]; ok {
			old.keys = append(old.keys, k)
			old.vals[k] = v
		}
	}
	if prev, err = old.MarshalJSON(); err != nil {
		return nil, nil, err
	}

	var layers []json.RawMessage
	if raw, ok := sl.vals["scene"]; ok {
		var sc struct {
			Layers []json.RawMessage `json:"layers"`
		}
		_ = json.Unmarshal(raw, &sc)
		for _, l := range sc.Layers {
			var t struct {
				Type string `json:"type"`
			}
			if json.Unmarshal(l, &t) == nil && keptWithPhoto[t.Type] {
				layers = append(layers, l)
			}
		}
	}
	imgObj := &object{vals: map[string]json.RawMessage{}}
	for _, kv := range [][2]string{{"type", "image"}, {"file", file}, {"kind", kind}, {"fit", fit}, {"credit", credit}} {
		if kv[1] == "" {
			continue
		}
		if err := imgObj.set(kv[0], kv[1]); err != nil {
			return nil, nil, err
		}
	}
	ib, _ := imgObj.MarshalJSON()
	layers = append(layers, ib)

	scene := &object{vals: map[string]json.RawMessage{}}
	if err := scene.set("layers", layers); err != nil {
		return nil, nil, err
	}
	sb, _ := scene.MarshalJSON()
	if err := setRaw(sl, "scene", sb); err != nil {
		return nil, nil, err
	}
	for k, v := range map[string]any{"living": true, "motion": "push_in", "particles": "dust"} {
		if err := sl.set(k, v); err != nil {
			return nil, nil, err
		}
	}

	top := copyObject(s.top)
	if versionLess(s.SchemaVersion, photoSchema) {
		if err := top.set("schema_version", photoSchema); err != nil {
			return nil, nil, err
		}
	}
	out, err = s.renderWith(top, slides)
	return out, prev, err
}

// WithSlidePhotoRemoved puts back the fields prev recorded (a key absent from prev is removed).
// An empty prev (photo added by hand) only drops the slide's image layers. Text, sources, claim
// and schema_version are left alone.
func (s *Script) WithSlidePhotoRemoved(id string, prev json.RawMessage) ([]byte, error) {
	i, err := s.index(id)
	if err != nil {
		return nil, err
	}
	slides := copySlides(s.slides)
	sl := slides[i]
	if len(strings.TrimSpace(string(prev))) == 0 {
		raw, ok := sl.vals["scene"]
		if !ok {
			return s.render(slides)
		}
		sc, err := parseObject(raw)
		if err != nil {
			return nil, fmt.Errorf("scene của cảnh không hợp lệ: %w", err)
		}
		var layers []json.RawMessage
		_ = json.Unmarshal(sc.vals["layers"], &layers)
		kept := []json.RawMessage{}
		for _, l := range layers {
			var t struct {
				Type string `json:"type"`
			}
			if json.Unmarshal(l, &t) == nil && t.Type == "image" {
				continue
			}
			kept = append(kept, l)
		}
		if err := sc.set("layers", kept); err != nil {
			return nil, err
		}
		b, _ := sc.MarshalJSON()
		if err := setRaw(sl, "scene", b); err != nil {
			return nil, err
		}
		return s.render(slides)
	}
	old, err := parseObject(prev)
	if err != nil {
		return nil, fmt.Errorf("dữ liệu cảnh cũ không đọc được: %w", err)
	}
	for _, k := range photoKeys {
		if v, ok := old.vals[k]; ok {
			if err := setRaw(sl, k, v); err != nil {
				return nil, err
			}
		} else {
			sl.remove(k)
		}
	}
	return s.render(slides)
}

// PhotoFile is the file of slide id's first image layer, "" when it has none.
func (s *Script) PhotoFile(id string) string {
	i, err := s.index(id)
	if err != nil {
		return ""
	}
	var f struct {
		Scene struct {
			Layers []struct {
				Type string `json:"type"`
				File string `json:"file"`
			} `json:"layers"`
		} `json:"scene"`
	}
	_ = json.Unmarshal(s.Slides[i].Raw, &f)
	for _, l := range f.Scene.Layers {
		if l.Type == "image" {
			return l.File
		}
	}
	return ""
}

func setRaw(o *object, k string, v json.RawMessage) error {
	if !json.Valid(v) {
		return fmt.Errorf("%s: JSON không hợp lệ", k)
	}
	if _, ok := o.vals[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.vals[k] = v
	return nil
}

// versionLess compares "major.minor" schema versions; an unreadable a counts as older.
func versionLess(a, b string) bool {
	pa, okA := splitVersion(a)
	pb, _ := splitVersion(b)
	if !okA {
		return true
	}
	if pa[0] != pb[0] {
		return pa[0] < pb[0]
	}
	return pa[1] < pb[1]
}

func splitVersion(v string) ([2]int, bool) {
	ma, mi, _ := strings.Cut(v, ".")
	x, err1 := strconv.Atoi(ma)
	y, err2 := strconv.Atoi(mi)
	return [2]int{x, y}, err1 == nil && err2 == nil
}
