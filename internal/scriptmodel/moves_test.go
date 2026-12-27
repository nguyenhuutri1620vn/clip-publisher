package scriptmodel

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

const movesScript = `{"schema_version":"2.6","title":"T","shots":{"s1":{},"s2":{}},"slides":[
{"id":"a","shot":"s1","moves":[
  {"actor":"camera","at":0.2,"for":6.2,"ease":"in_out","to":{"x":540,"y":720,"scale":0.9}},
  {"actor":"vua","at":2,"for":3,"to":{"opacity":0.6}}]},
{"id":"b","shot":"s1","moves":[{"actor":"camera","at":0.3,"for":3,"to":{"x":540,"y":720,"scale":1}}]},
{"id":"c","shot":"s2","moves":[{"actor":"camera","at":0,"for":9,"to":{"scale":1}}]}]}`

func moveFor(t *testing.T, script []byte, slide, move int) float64 {
	t.Helper()
	var d struct {
		Slides []struct {
			Moves []struct {
				For float64 `json:"for"`
			} `json:"moves"`
		} `json:"slides"`
	}
	if err := json.Unmarshal(script, &d); err != nil {
		t.Fatal(err)
	}
	return d.Slides[slide].Moves[move].For
}

func overlap(slide int, shot string, earlier, later float64, props ...string) MoveOverlap {
	return MoveOverlap{Slide: slide, Actor: "camera", Shot: shot, Props: props, Earlier: earlier, Later: later}
}

func TestWithMovesTrimmedShortensTheEarlierMove(t *testing.T) {
	s, err := Parse([]byte(movesScript))
	if err != nil {
		t.Fatal(err)
	}
	out, ids, err := s.WithMovesTrimmed([]MoveOverlap{overlap(1, "s1", 87.4667, 93.5667, "scale", "x", "y")})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ids, []string{"a"}) {
		t.Fatalf("ids %v", ids)
	}
	// 6.1 s apart: the move must end before the next one starts, frame rounding included.
	if got := moveFor(t, out, 0, 0); got != 6.05 {
		t.Fatalf("for = %v", got)
	}
	for _, m := range [][3]float64{{0, 1, 3}, {1, 0, 3}, {2, 0, 9}} {
		if got := moveFor(t, out, int(m[0]), int(m[1])); got != m[2] {
			t.Errorf("slide %v move %v changed to %v", m[0], m[1], got)
		}
	}
	if !strings.Contains(string(out), `"ease": "in_out"`) {
		t.Error("other fields of the move were lost")
	}
}

func TestWithMovesTrimmedSameMoveTwice(t *testing.T) {
	// One long move running into two later slides: it is cut to the nearest one, and the second
	// error must not pick another move.
	src := strings.Replace(movesScript, `"id":"c","shot":"s2"`, `"id":"c","shot":"s1"`, 1)
	s, _ := Parse([]byte(src))
	out, ids, err := s.WithMovesTrimmed([]MoveOverlap{
		overlap(1, "s1", 10, 12, "scale"), overlap(2, "s1", 10, 15, "scale"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := moveFor(t, out, 0, 0); got != 1.95 || len(ids) != 1 {
		t.Fatalf("for = %v, ids %v", got, ids)
	}
	if got := moveFor(t, out, 1, 0); got != 3 {
		t.Fatalf("the wrong move was cut: %v", got)
	}
}

func TestWithMovesTrimmedRefusesWhatItCannotFix(t *testing.T) {
	s, _ := Parse([]byte(movesScript))
	for name, o := range map[string]MoveOverlap{
		"too little time left": overlap(1, "s1", 10, 10.3, "scale"),
		"later starts first":   overlap(1, "s1", 10, 9, "scale"),
		"other shot":           overlap(2, "s2", 10, 12, "scale"),
		"no shared property":   overlap(1, "s1", 10, 12, "rotate"),
		"slide out of range":   overlap(9, "s1", 10, 12, "scale"),
	} {
		if out, _, err := s.WithMovesTrimmed([]MoveOverlap{o}); err == nil {
			t.Errorf("%s: want an error, got %s", name, out)
		}
	}
}
