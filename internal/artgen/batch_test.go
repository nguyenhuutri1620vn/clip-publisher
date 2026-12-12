package artgen

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"clip-publisher/internal/scriptmodel"
)

func specs(n int) []Spec {
	out := make([]Spec, n)
	for i := range out {
		out[i] = Spec{Name: "hinh_" + strconv.Itoa(i), Title: "Hình " + strconv.Itoa(i), Brief: "b", Slides: []string{"a"}}
	}
	return out
}

func TestDrawAllParallelTwo(t *testing.T) {
	d, e := setup(t, "ok", false)
	running := filepath.Join(t.TempDir(), "running")
	t.Setenv("FAKE_ART_RUNNING", running)
	t.Setenv("FAKE_ART_SLEEP", "0.4")
	var mu sync.Mutex
	var progress []string
	res := d.DrawAll(context.Background(), e.dir, specs(4), nil, 8, func(done, total int) {
		mu.Lock()
		progress = append(progress, strconv.Itoa(done)+"/"+strconv.Itoa(total))
		mu.Unlock()
	})
	for i, r := range res {
		if r.Failed || r.Name != "hinh_"+strconv.Itoa(i) {
			t.Fatalf("result %d: %+v", i, r)
		}
	}
	counts := strings.Fields(read(t, filepath.Join(running, "counts")))
	maxRun := 0
	for _, c := range counts {
		n, _ := strconv.Atoi(c)
		maxRun = max(maxRun, n)
	}
	if maxRun != 2 {
		t.Fatalf("max concurrent %d (%v)", maxRun, counts)
	}
	if len(progress) != 5 || progress[0] != "0/4" || progress[4] != "4/4" {
		t.Fatalf("progress %v", progress)
	}
}

func TestDrawAllLimit(t *testing.T) {
	d, e := setup(t, "ok", false)
	res := d.DrawAll(context.Background(), e.dir, specs(3), nil, 1, nil)
	if res[0].Failed || !res[1].Failed || !res[2].Failed || res[2].Reason != "Vượt số hình tối đa" {
		t.Fatalf("%+v", res)
	}
	if n := len(calls(t, e, "draw")); n != 1 {
		t.Fatalf("%d calls", n)
	}
}

func TestApplyResultsNotes(t *testing.T) {
	script := []byte(`{"schema_version": "2.4", "slides": [
  {"id": "a", "scene": {"layers": [{"type": "artwork", "name": "moi", "x": 1, "y": 2}, {"type": "artwork", "name": "tot", "x": 1, "y": 2}]}},
  {"id": "b", "scene": {"layers": [{"type": "artwork", "name": "moi", "x": 1, "y": 2}]}},
  {"id": "c", "scene": {"layers": [{"type": "artwork", "name": "bo", "x": 1, "y": 2}]}}
]}`)
	notes := scriptmodel.Notes{Slides: map[string]scriptmodel.SlideNote{"a": {Note: "Có sẵn.", TimeHint: "0:00 – 0:05"}}}
	results := []Result{
		{Spec: Spec{Name: "moi", Title: "Ngai đổ", Fallback: "throne"}, Failed: true},
		{Spec: Spec{Name: "tot", Title: "Tốt"}, Name: "tot"},
		{Spec: Spec{Name: "bo", Title: "Cái bỏ"}, Failed: true},
	}
	out, n2, err := ApplyResults(script, notes, results)
	if err != nil {
		t.Fatal(err)
	}
	s, _ := scriptmodel.Parse(out)
	if len(s.ArtworkSlides("moi")) != 0 || strings.Join(s.ArtworkSlides("throne"), ",") != "a,b" ||
		strings.Join(s.ArtworkSlides("tot"), ",") != "a" || len(s.ArtworkSlides("bo")) != 0 {
		t.Fatalf("script:\n%s", out)
	}
	if n2.Slides["a"].Note != `Có sẵn. Không vẽ được hình mới "Ngai đổ", đang dùng throne` || n2.Slides["a"].TimeHint != "0:00 – 0:05" {
		t.Fatalf("a: %+v", n2.Slides["a"])
	}
	if n2.Slides["b"].Note != `Không vẽ được hình mới "Ngai đổ", đang dùng throne` {
		t.Fatalf("b: %+v", n2.Slides["b"])
	}
	if n2.Slides["c"].Note != `Không vẽ được hình mới "Cái bỏ", đã bỏ hình này` {
		t.Fatalf("c: %+v", n2.Slides["c"])
	}
	if notes.Slides["a"].Note != "Có sẵn." {
		t.Fatal("input notes mutated")
	}
	same, _, _ := ApplyResults(script, notes, results[1:2])
	if string(same) != string(script) {
		t.Fatal("success changed the script")
	}
}

var _ = os.Remove
