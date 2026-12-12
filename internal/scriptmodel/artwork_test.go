package scriptmodel

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

const artScript = `{
  "schema_version": "2.4",
  "title": "T",
  "slides": [
    {"id": "a", "title": "A", "scene": {"layers": [
      {"type": "clouds", "y": 300},
      {"type": "artwork", "name": "x", "x": 540, "y": 1100, "scale": 2},
      {"type": "artwork", "name": "keep", "x": 1, "y": 2}
    ]}},
    {"id": "b", "title": "B", "scene": {"template": "court"}},
    {"id": "c", "title": "C", "scene": {"layers": [{"name": "x", "type": "artwork", "y": 9}]}}
  ]
}
`

func TestWithArtworkReplaced(t *testing.T) {
	s, err := Parse([]byte(artScript))
	if err != nil {
		t.Fatal(err)
	}
	if got := s.ArtworkSlides("x"); strings.Join(got, ",") != "a,c" {
		t.Fatalf("slides %v", got)
	}
	out, err := s.WithArtworkReplaced("x", "throne")
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	if strings.Contains(text, `"name": "x"`) || strings.Count(text, `"name": "throne"`) != 2 {
		t.Fatalf("not replaced:\n%s", text)
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(compact.String(), `{"name":"throne","type":"artwork","y":9}`) {
		t.Fatalf("key order lost:\n%s", text)
	}
	if strings.Index(text, `"type": "clouds"`) > strings.Index(text, `"name": "throne"`) || !strings.Contains(text, `"name": "keep"`) {
		t.Fatalf("other layers moved:\n%s", text)
	}
	if strings.Index(text, `"schema_version"`) > strings.Index(text, `"title"`) {
		t.Fatal("top key order lost")
	}
	same, _ := s.WithArtworkReplaced("nope", "throne")
	if string(same) != artScript {
		t.Fatal("no layer found must return the input bytes")
	}
}

func TestWithArtworkRemoved(t *testing.T) {
	s, _ := Parse([]byte(artScript))
	out, err := s.WithArtworkReplaced("x", "")
	if err != nil {
		t.Fatal(err)
	}
	again, err := Parse(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.ArtworkSlides("x")) != 0 || again.Slides[0].SceneSummary != "layers: clouds, artwork" {
		t.Fatalf("%q\n%s", again.Slides[0].SceneSummary, out)
	}
	if again.Slides[2].SceneSummary != "" {
		t.Fatalf("slide c: %q", again.Slides[2].SceneSummary)
	}
}
