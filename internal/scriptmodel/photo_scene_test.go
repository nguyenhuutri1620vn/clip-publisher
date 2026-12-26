package scriptmodel

import (
	"encoding/json"
	"strings"
	"testing"
)

const photoScript = `{
  "schema_version": "2.2",
  "title": "T",
  "sources": ["S0"],
  "slides": [
    {"id": "a", "title": "A", "narration": "n", "scene": {"template": "battle"}, "transition": "fade"},
    {"id": "b", "title": "B", "narration": "n", "living": true, "motion": "pan_left",
     "scene": {"layers": [{"type": "birds"}, {"type": "clouds", "x": 1}, {"type": "drum"}]}}
  ]
}`

func slideOf(t *testing.T, script []byte, id string) map[string]json.RawMessage {
	t.Helper()
	var d struct {
		Slides []map[string]json.RawMessage `json:"slides"`
	}
	if err := json.Unmarshal(script, &d); err != nil {
		t.Fatal(err)
	}
	for _, s := range d.Slides {
		if string(s["id"]) == `"`+id+`"` {
			return s
		}
	}
	t.Fatalf("no slide %s", id)
	return nil
}

func layerTypes(t *testing.T, scene json.RawMessage) []string {
	var sc struct {
		Layers []struct {
			Type string `json:"type"`
		} `json:"layers"`
	}
	if err := json.Unmarshal(scene, &sc); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, l := range sc.Layers {
		out = append(out, l.Type)
	}
	return out
}

func TestWithSlidePhotoLayers(t *testing.T) {
	sc, err := Parse([]byte(photoScript))
	if err != nil {
		t.Fatal(err)
	}
	out, prev, err := sc.WithSlidePhoto("b", "photos/x.jpg", "Ảnh: A / Wikimedia, CC BY 4.0")
	if err != nil {
		t.Fatal(err)
	}
	b := slideOf(t, out, "b")
	if got := strings.Join(layerTypes(t, b["scene"]), ","); got != "birds,clouds,image" {
		t.Fatalf("layers %s", got)
	}
	if !strings.Contains(string(b["scene"]), `"file": "photos/x.jpg"`) || !strings.Contains(string(b["scene"]), `"fit": "frame"`) {
		t.Fatalf("image layer: %s", b["scene"])
	}
	if string(b["living"]) != "true" || string(b["motion"]) != `"push_in"` || string(b["particles"]) != `"dust"` {
		t.Fatalf("living fields: %s %s %s", b["living"], b["motion"], b["particles"])
	}
	if !strings.Contains(string(out), `"schema_version": "2.5"`) {
		t.Fatal("schema not raised to 2.5")
	}
	if !strings.Contains(string(prev), `"pan_left"`) || !strings.Contains(string(prev), `"drum"`) {
		t.Fatalf("prev %s", prev)
	}
	// slide a: a template scene becomes the image alone; other slides are untouched.
	if string(slideOf(t, out, "a")["scene"]) == "" {
		t.Fatal("slide a lost")
	}
	out2, _, err := sc.WithSlidePhoto("a", "photos/y.jpg", "c")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(layerTypes(t, slideOf(t, out2, "a")["scene"]), ","); got != "image" {
		t.Fatalf("template scene layers %s", got)
	}
}

func TestWithSlidePhotoKeepsNewerSchema(t *testing.T) {
	sc, _ := Parse([]byte(strings.Replace(photoScript, `"2.2"`, `"2.6"`, 1)))
	out, _, err := sc.WithSlidePhoto("a", "photos/y.jpg", "c")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"schema_version": "2.6"`) {
		t.Fatal("2.6 must not be lowered")
	}
}

func TestWithSlidePhotoRefusesShotSlide(t *testing.T) {
	src := `{"schema_version":"2.6","title":"T","shots":{"s1":{"scene":{"template":"x"}}},
	  "slides":[{"id":"a","title":"A","narration":"n","shot":"s1"}]}`
	sc, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := sc.WithSlidePhoto("a", "p.jpg", "c"); err == nil || !strings.Contains(err.Error(), "cảnh quay") {
		t.Fatalf("want shot refusal, got %v", err)
	}
}

func TestWithSlidePhotoRemovedRoundTrip(t *testing.T) {
	sc, _ := Parse([]byte(photoScript))
	orig, _ := sc.WithSlideText("b", "B", "", "n") // canonical formatting of the original
	for _, id := range []string{"a", "b"} {
		out, prev, err := sc.WithSlidePhoto(id, "photos/x.jpg", "c")
		if err != nil {
			t.Fatal(err)
		}
		withPhoto, _ := Parse(out)
		if withPhoto.PhotoFile(id) != "photos/x.jpg" {
			t.Fatalf("PhotoFile %q", withPhoto.PhotoFile(id))
		}
		back, err := withPhoto.WithSlidePhotoRemoved(id, prev)
		if err != nil {
			t.Fatal(err)
		}
		want := strings.Replace(string(orig), `"2.2"`, `"2.5"`, 1)
		if string(back) != want {
			t.Fatalf("%s round trip:\n%s\nwant\n%s", id, back, want)
		}
	}
}

func TestWithSlidePhotoRemovedWithoutPrev(t *testing.T) {
	sc, _ := Parse([]byte(photoScript))
	out, _, _ := sc.WithSlidePhoto("b", "photos/x.jpg", "c")
	withPhoto, _ := Parse(out)
	back, err := withPhoto.WithSlidePhotoRemoved("b", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(layerTypes(t, slideOf(t, back, "b")["scene"]), ","); got != "birds,clouds" {
		t.Fatalf("layers %s", got)
	}
}
