package pipeline

import (
	"reflect"
	"testing"

	"clip-publisher/internal/scriptmodel"
)

const overlapOut = `$ python -m history_shorts render --script script.v1.json
WARN script.v1.json › slides[4].title: text auto-shrunk to 76 px
0 errors, 3 warnings
ERROR script.v1.json › slides[7].moves[0]: moves of "camera" in shot "canh5" overlap on scale, x, y: starts at 39.9333s and 44.8667s
ERROR script.v1.json › slides[16].moves[1]: moves of "vua1" in shot "canh9" overlap on opacity: starts at 87.4667s and 93.5667s
WARN script.v1.json › slides[9].moves[0]: move of "camera" ends at 58.9333s, after shot "canh6" ends at 58.5333s; clamped
2 errors, 1 warnings
`

func TestMoveOverlaps(t *testing.T) {
	want := []scriptmodel.MoveOverlap{
		{Slide: 7, Actor: "camera", Shot: "canh5", Props: []string{"scale", "x", "y"}, Earlier: 39.9333, Later: 44.8667},
		{Slide: 16, Move: 1, Actor: "vua1", Shot: "canh9", Props: []string{"opacity"}, Earlier: 87.4667, Later: 93.5667},
	}
	if got := MoveOverlaps(overlapOut); !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
}

func TestMoveOverlapsOnlyWhenNothingElseIsWrong(t *testing.T) {
	for _, extra := range []string{
		"ERROR ffmpeg failed: boom\n",
		"ERROR script.v1.json › slides[2].moves[0]: character actor \"a\" has its head cut off\n",
	} {
		if got := MoveOverlaps(overlapOut + extra); got != nil {
			t.Fatalf("%q: %+v", extra, got)
		}
	}
	if got := MoveOverlaps("Slides: 2\n"); got != nil {
		t.Fatalf("%+v", got)
	}
}
