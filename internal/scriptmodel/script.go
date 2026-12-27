// Package scriptmodel is a typed, edit-preserving view of history-shorts script.json files.
package scriptmodel

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Slide is the part of a slide the app shows and edits; Raw keeps everything else.
type Slide struct {
	ID           string
	Title        string
	Subtitle     string
	Narration    string
	Claim        bool
	SceneSummary string
	// Shot is the id of the animated shot (schema 2.6+) the slide belongs to: its "shot" field, or
	// "_<slide id>" for a 2.6 slide without one (its own one-slide shot). Empty before 2.6.
	Shot    string
	Effects Effects
	// Link leads into the next slide of a linked 3D film (schema 3d-2.x); nil for a plain dissolve.
	Link *Link
	Raw  json.RawMessage
}

// Link is what carries the picture from one scene into the next.
type Link struct {
	Type string `json:"type"`
	By   string `json:"by"`
	To   string `json:"to"`
	Why  string `json:"why"`
}

// Shot is one entry of the top-level "shots" object (schema 2.6+), in file order.
type Shot struct {
	ID  string
	Raw json.RawMessage
}

// Script is a parsed script.json.
type Script struct {
	SchemaVersion string
	Title         string
	Sources       []string
	Slides        []Slide
	Shots         []Shot
	top           *object
	slides        []*object
	raw           []byte // the bytes Parse read
}

type slideFields struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Subtitle  string `json:"subtitle"`
	Narration string `json:"narration"`
	Claim     bool   `json:"claim"`
	Shot      string `json:"shot"`
	Scene     *scene `json:"scene"`
}

// linkedFields are the parts of a slide that only linked 3D films have.
type linkedFields struct {
	Place string `json:"place"`
	Cast  []struct {
		Role  string `json:"role"`
		Count int    `json:"count"`
	} `json:"cast"`
	Props []struct {
		Type string `json:"type"`
	} `json:"props"`
	Link *Link `json:"link"`
}

// summary describes a linked scene: "court · king, envoy, soldier ×3 · flag".
func (f linkedFields) summary() string {
	var cast, props []string
	for _, c := range f.Cast {
		for i := 0; i < max(1, c.Count); i++ {
			cast = append(cast, c.Role)
		}
	}
	for _, p := range f.Props {
		props = append(props, p.Type)
	}
	parts := []string{f.Place}
	for _, l := range [][]string{cast, props} {
		if len(l) > 0 {
			parts = append(parts, countTypes(l))
		}
	}
	return strings.Join(parts, " · ")
}

type scene struct {
	Template string `json:"template"`
	Layers   []struct {
		Type string `json:"type"`
	} `json:"layers"`
}

// shotFields is the part of a top-level "shots" entry the app summarises.
type shotFields struct {
	Scene  *scene `json:"scene"`
	Actors []struct {
		Layer struct {
			Type string `json:"type"`
		} `json:"layer"`
	} `json:"actors"`
}

// HasShots reports whether a schema_version such as "2.6" or "2.10" has animated shots (>= 2.6).
func HasShots(version string) bool {
	major, minor, _ := strings.Cut(version, ".")
	ma, err1 := strconv.Atoi(major)
	mi, err2 := strconv.Atoi(minor)
	if err1 != nil || err2 != nil {
		return false
	}
	return ma > 2 || (ma == 2 && mi >= 6)
}

// Parse reads a script.json.
func Parse(data []byte) (*Script, error) {
	top, err := parseObject(data)
	if err != nil {
		return nil, fmt.Errorf("script.json không hợp lệ: %w", err)
	}
	s := &Script{top: top, raw: append([]byte(nil), data...)}
	if raw, ok := top.vals["schema_version"]; ok {
		_ = json.Unmarshal(raw, &s.SchemaVersion)
	}
	shots := map[string]shotFields{}
	if raw, ok := top.vals["shots"]; ok {
		if err := json.Unmarshal(raw, &shots); err != nil {
			return nil, fmt.Errorf("shots: %w", err)
		}
		ordered, err := parseObject(raw)
		if err != nil {
			return nil, fmt.Errorf("shots: %w", err)
		}
		for _, k := range ordered.keys {
			s.Shots = append(s.Shots, Shot{ID: k, Raw: ordered.vals[k]})
		}
	}
	animated := HasShots(s.SchemaVersion)
	if raw, ok := top.vals["title"]; ok {
		_ = json.Unmarshal(raw, &s.Title)
	}
	if raw, ok := top.vals["sources"]; ok {
		var items []json.RawMessage
		if err := json.Unmarshal(raw, &items); err != nil {
			return nil, fmt.Errorf("sources: %w", err)
		}
		for _, it := range items {
			var str string
			if json.Unmarshal(it, &str) == nil {
				s.Sources = append(s.Sources, str)
				continue
			}
			var obj struct {
				Text string `json:"text"`
			}
			_ = json.Unmarshal(it, &obj)
			s.Sources = append(s.Sources, obj.Text)
		}
	}
	var rawSlides []json.RawMessage
	if err := json.Unmarshal(top.vals["slides"], &rawSlides); err != nil {
		return nil, fmt.Errorf("slides: %w", err)
	}
	for i, rs := range rawSlides {
		obj, err := parseObject(rs)
		if err != nil {
			return nil, fmt.Errorf("slides[%d]: %w", i, err)
		}
		var f slideFields
		if err := json.Unmarshal(rs, &f); err != nil {
			return nil, fmt.Errorf("slides[%d]: %w", i, err)
		}
		s.slides = append(s.slides, obj)
		sl := Slide{
			ID: f.ID, Title: f.Title, Subtitle: f.Subtitle, Narration: f.Narration, Claim: f.Claim,
			SceneSummary: sceneSummary(f.Scene), Effects: parseEffects(rs), Raw: rs,
		}
		if animated {
			sl.Shot = f.Shot
			if sl.Shot == "" {
				sl.Shot = "_" + f.ID
			}
		}
		if f.Shot != "" {
			sl.SceneSummary = shotSummary(f.Shot, shots)
		}
		if strings.HasPrefix(s.SchemaVersion, "3d-2.") {
			var lf linkedFields
			if err := json.Unmarshal(rs, &lf); err != nil {
				return nil, fmt.Errorf("slides[%d]: %w", i, err)
			}
			sl.SceneSummary = lf.summary()
			if lf.Link != nil && lf.Link.Type != "" && lf.Link.Type != "dissolve" {
				sl.Link = lf.Link
			}
		}
		s.Slides = append(s.Slides, sl)
	}
	return s, nil
}

func sceneSummary(sc *scene) string {
	return summarise(sc, nil)
}

// summarise describes a scene plus any extra layer types (a shot's actors).
func summarise(sc *scene, extra []string) string {
	if sc != nil && sc.Template != "" {
		return "template: " + sc.Template
	}
	var types []string
	if sc != nil {
		for _, l := range sc.Layers {
			types = append(types, l.Type)
		}
	}
	types = append(types, extra...)
	if len(types) == 0 {
		return ""
	}
	return "layers: " + countTypes(types)
}

// countTypes joins layer types in first-seen order, folding repeats: "artwork ×3, crossbow".
func countTypes(types []string) string {
	var order []string
	n := map[string]int{}
	for _, t := range types {
		if n[t] == 0 {
			order = append(order, t)
		}
		n[t]++
	}
	parts := make([]string, len(order))
	for i, t := range order {
		parts[i] = t
		if n[t] > 1 {
			parts[i] = fmt.Sprintf("%s ×%d", t, n[t])
		}
	}
	return strings.Join(parts, ", ")
}

// shotSummary describes a slide that belongs to shot id: "shot: id · layers: …".
func shotSummary(id string, shots map[string]shotFields) string {
	sh, ok := shots[id]
	if !ok {
		return "shot: " + id
	}
	var extra []string
	for _, a := range sh.Actors {
		extra = append(extra, a.Layer.Type)
	}
	if rest := summarise(sh.Scene, extra); rest != "" {
		return "shot: " + id + " · " + rest
	}
	return "shot: " + id
}

// Has reports whether the script has a slide with this id.
func (s *Script) Has(id string) bool {
	_, err := s.index(id)
	return err == nil
}

func (s *Script) index(id string) (int, error) {
	for i, sl := range s.Slides {
		if sl.ID == id {
			return i, nil
		}
	}
	return -1, fmt.Errorf("không có cảnh %q", id)
}

func (s *Script) render(slides []*object) ([]byte, error) {
	return s.renderWith(s.top, slides)
}

// renderWith serialises base with its "slides" replaced by slides.
func (s *Script) renderWith(base *object, slides []*object) ([]byte, error) {
	list := make([]json.RawMessage, len(slides))
	for i, o := range slides {
		b, err := o.MarshalJSON()
		if err != nil {
			return nil, err
		}
		list[i] = b
	}
	top := copyObject(base)
	if err := top.set("slides", list); err != nil {
		return nil, err
	}
	b, err := top.MarshalJSON()
	if err != nil {
		return nil, err
	}
	return indent(b)
}

func copySlides(in []*object) []*object {
	out := make([]*object, len(in))
	for i, o := range in {
		c := &object{keys: append([]string(nil), o.keys...), vals: map[string]json.RawMessage{}}
		for k, v := range o.vals {
			c.vals[k] = v
		}
		out[i] = c
	}
	return out
}

// WithSlideText returns the full script JSON with one slide's title, subtitle and narration replaced.
func (s *Script) WithSlideText(id, title, subtitle, narration string) ([]byte, error) {
	i, err := s.index(id)
	if err != nil {
		return nil, err
	}
	slides := copySlides(s.slides)
	for k, v := range map[string]string{"title": title, "subtitle": subtitle, "narration": narration} {
		_, exists := slides[i].vals[k]
		if v == "" && !exists {
			continue
		}
		if err := slides[i].set(k, v); err != nil {
			return nil, err
		}
	}
	return s.render(slides)
}

func copyObject(o *object) *object {
	c := &object{keys: append([]string(nil), o.keys...), vals: map[string]json.RawMessage{}}
	for k, v := range o.vals {
		c.vals[k] = v
	}
	return c
}

// WithSlideSource appends credit to the top-level sources (once) and, if the slide has no
// source yet, marks it as a claim citing that entry. Existing sources and other slides are kept.
func (s *Script) WithSlideSource(id, credit string) ([]byte, error) {
	i, err := s.index(id)
	if err != nil {
		return nil, err
	}
	var items []json.RawMessage
	if raw, ok := s.top.vals["sources"]; ok {
		if err := json.Unmarshal(raw, &items); err != nil {
			return nil, fmt.Errorf("sources: %w", err)
		}
	}
	idx := -1
	for k, src := range s.Sources {
		if src == credit {
			idx = k
			break
		}
	}
	if idx < 0 {
		b, err := json.Marshal(credit)
		if err != nil {
			return nil, err
		}
		items = append(items, b)
		idx = len(items) - 1
	}
	top := copyObject(s.top)
	if err := top.set("sources", items); err != nil {
		return nil, err
	}
	slides := copySlides(s.slides)
	if err := citeSource(slides[i], idx); err != nil {
		return nil, err
	}
	return s.renderWith(top, slides)
}

// citeSource makes slide o cite sources[idx] too: a missing source becomes claim + source=idx, an
// existing integer or array source gains idx (a scene may cite several sources).
func citeSource(o *object, idx int) error {
	raw, has := o.vals["source"]
	if !has || string(raw) == "null" {
		if err := o.set("claim", true); err != nil {
			return err
		}
		return o.set("source", idx)
	}
	var one int
	if json.Unmarshal(raw, &one) == nil {
		if one == idx {
			return nil
		}
		return o.set("source", []int{one, idx})
	}
	var many []int
	if err := json.Unmarshal(raw, &many); err != nil {
		return fmt.Errorf("source của cảnh không hợp lệ: %w", err)
	}
	for _, v := range many {
		if v == idx {
			return nil
		}
	}
	return o.set("source", append(many, idx))
}

// WithSlideRaw returns the full script JSON with one slide object replaced by raw.
func (s *Script) WithSlideRaw(id string, raw []byte) ([]byte, error) {
	i, err := s.index(id)
	if err != nil {
		return nil, err
	}
	obj, err := parseObject(bytes.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("JSON của cảnh phải là một object: %w", err)
	}
	var f struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(raw, &f)
	if f.ID != id {
		return nil, errors.New("không được đổi id của cảnh")
	}
	slides := copySlides(s.slides)
	slides[i] = obj
	return s.render(slides)
}

// WithShotRaw returns the full script JSON with the top-level shot id replaced by raw.
// The other shots keep their content and order.
func (s *Script) WithShotRaw(id string, raw []byte) ([]byte, error) {
	shots, err := parseObject(s.top.vals["shots"])
	if err != nil {
		return nil, fmt.Errorf("script không có cảnh quay (shots): %w", err)
	}
	if _, ok := shots.vals[id]; !ok {
		return nil, fmt.Errorf("không có cảnh quay %q", id)
	}
	obj, err := parseObject(bytes.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("JSON của cảnh quay phải là một object: %w", err)
	}
	b, err := obj.MarshalJSON()
	if err != nil {
		return nil, err
	}
	shots.vals[id] = b
	top := copyObject(s.top)
	sb, err := shots.MarshalJSON()
	if err != nil {
		return nil, err
	}
	top.vals["shots"] = sb
	return s.renderWith(top, s.slides)
}

// NeedsCheck reports whether text carries an unverified-fact marker such as
// "[CẦN KIỂM TRA: …]" or "[CẦN BỔ SUNG NGUỒN: …]" (any case).
func NeedsCheck(text string) bool {
	return checkMarker.MatchString(text)
}

var checkMarker = regexp.MustCompile(`(?i)\[\s*cần (kiểm tra|bổ sung)`)
