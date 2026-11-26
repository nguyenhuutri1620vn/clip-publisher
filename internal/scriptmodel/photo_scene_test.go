package scriptmodel

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

const photoScript = `{
  "schema_version": "2.4",
  "title": "T",
  "slides": [
    {
      "id": "a",
      "title": "A",
      "scene": {
        "template": "court"
      },
      "motion": "pan_left",
      "transition": "fade"
    },
    {
      "id": "b",
      "title": "B",
      "scene": {
        "layers": [
          {
            "type": "birds",
            "count": 3
          },
          {
            "type": "clouds"
          },
          {
            "type": "drum",
            "x": 1
          },
          {
            "type": "lanterns"
          }
        ]
      },
      "living": false,
      "claim": true,
      "source": 0
    }
  ]
}
`

func compact(t *testing.T, b []byte) string {
	t.Helper()
	var buf bytes.Buffer
	if err := json.Compact(&buf, b); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestWithSlidePhotoLayers(t *testing.T) {
	s, _ := Parse([]byte(photoScript))
	out, prev, err := s.WithSlidePhoto("a", "photos/x.jpg", "Ảnh: X / Wikimedia, CC BY-SA 4.0")
	if err != nil {
		t.Fatal(err)
	}
	c := compact(t, out)
	if !strings.Contains(c, `"schema_version":"2.5"`) {
		t.Fatal("schema not 2.5")
	}
	if !strings.Contains(c, `"scene":{"layers":[{"type":"image","file":"photos/x.jpg","kind":"photo","fit":"frame","credit":"Ảnh: X / Wikimedia, CC BY-SA 4.0"}]},"motion":"push_in","transition":"fade","living":true,"particles":["dust"]`) {
		t.Fatalf("slide a: %s", c)
	}
	if compact(t, prev) != `{"scene":{"template":"court"},"motion":"pan_left","transition":"fade"}` {
		t.Fatalf("prev %s", prev)
	}
	out2, prev2, err := s.WithSlidePhoto("b", "photos/y.png", "c")
	if err != nil {
		t.Fatal(err)
	}
	c2 := compact(t, out2)
	if !strings.Contains(c2, `"layers":[{"type":"birds","count":3},{"type":"clouds"},{"type":"lanterns"},{"type":"image","file":"photos/y.png","kind":"photo","fit":"frame","credit":"c"}]},"living":true,"claim":true,"source":0,"motion":"push_in","particles":["dust"]`) {
		t.Fatalf("slide b: %s", c2)
	}
	if !strings.Contains(compact(t, prev2), `"living":false`) {
		t.Fatalf("prev2 %s", prev2)
	}
}

func TestWithSlideIllustrationFill(t *testing.T) {
	s, _ := Parse([]byte(photoScript))
	out, _, err := s.WithSlideImage("a", "photos/z.png", "illustration", "fill", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(compact(t, out), `{"type":"image","file":"photos/z.png","kind":"illustration","fit":"fill"}`) {
		t.Fatalf("%s", out)
	}
}

func TestWithSlidePhotoRemovedRoundTrip(t *testing.T) {
	for _, id := range []string{"a", "b"} {
		s, _ := Parse([]byte(photoScript))
		out, prev, err := s.WithSlidePhoto(id, "photos/x.jpg", "c")
		if err != nil {
			t.Fatal(err)
		}
		s2, _ := Parse(out)
		back, err := s2.WithSlidePhotoRemoved(id, prev)
		if err != nil {
			t.Fatal(err)
		}
		want := strings.Replace(photoScript, `"2.4"`, `"2.5"`, 1)
		if string(back) != want {
			t.Fatalf("slide %s round trip:\n%s", id, back)
		}
	}
}
