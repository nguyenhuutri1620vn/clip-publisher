package artgen

import (
	"context"
	"fmt"
	"sync"

	"clip-publisher/internal/scriptmodel"
)

// Parallel is how many drawings run at once.
const Parallel = 2

// ReasonOverLimit is the failure reason of a drawing past the per-video limit.
const ReasonOverLimit = "Vượt số hình tối đa"

// DrawAll draws specs, at most Parallel at once; specs past limit fail without calling Claude.
// scenes maps a spec name to the text of its slides. Results come back in spec order.
func (d *Drawer) DrawAll(ctx context.Context, dir string, specs []Spec, scenes map[string]string, limit int, onProgress func(done, total int)) []Result {
	out := make([]Result, len(specs))
	total := min(max(limit, 0), len(specs))
	for i := total; i < len(specs); i++ {
		out[i] = Result{Spec: specs[i], Failed: true, Reason: ReasonOverLimit}
	}
	var mu sync.Mutex
	done := 0
	report := func() {
		if onProgress != nil {
			onProgress(done, total)
		}
	}
	report()
	sem := make(chan struct{}, Parallel)
	var wg sync.WaitGroup
	for i := 0; i < total; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			var r Result
			if ctx.Err() != nil {
				r = Result{Spec: specs[i], Failed: true, Reason: reasonCanceled}
			} else {
				r = d.Draw(ctx, dir, specs[i], scenes[specs[i].Name], "", nil)
			}
			mu.Lock()
			out[i] = r
			done++
			report()
			mu.Unlock()
		}(i)
	}
	wg.Wait()
	return out
}

// FallbackNote is the slide-note text for an artwork that could not be drawn.
func FallbackNote(s Spec) string {
	if s.Fallback == "" {
		return fmt.Sprintf("Không vẽ được hình mới %q, đã bỏ hình này", s.Title)
	}
	return fmt.Sprintf("Không vẽ được hình mới %q, đang dùng %s", s.Title, s.Fallback)
}

// ApplyResults replaces every failed drawing by its fallback (or removes its layers) and appends
// the fallback note to each affected slide's note. notes is not modified.
func ApplyResults(script []byte, notes scriptmodel.Notes, results []Result) ([]byte, scriptmodel.Notes, error) {
	out := scriptmodel.Notes{Slides: map[string]scriptmodel.SlideNote{}}
	for k, v := range notes.Slides {
		out.Slides[k] = v
	}
	for _, r := range results {
		if !r.Failed {
			continue
		}
		s, err := scriptmodel.Parse(script)
		if err != nil {
			return nil, notes, err
		}
		slides := s.ArtworkSlides(r.Spec.Name)
		if len(slides) == 0 {
			continue
		}
		if script, err = s.WithArtworkReplaced(r.Spec.Name, r.Spec.Fallback); err != nil {
			return nil, notes, err
		}
		text := FallbackNote(r.Spec)
		for _, id := range slides {
			n := out.Slides[id]
			if n.Note != "" {
				n.Note += " "
			}
			n.Note += text
			out.Slides[id] = n
		}
	}
	return script, out, nil
}
