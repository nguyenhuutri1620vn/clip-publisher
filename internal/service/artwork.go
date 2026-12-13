package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"
	"unicode/utf8"

	"clip-publisher/internal/artgen"
	"clip-publisher/internal/media"
	"clip-publisher/internal/pipeline"
	"clip-publisher/internal/scriptmodel"
	"clip-publisher/internal/store"
)

var errArtworkBusy = errors.New("Video đang bận, thử lại sau")

// redrawSuffix matches the "_N" a redraw adds to a name.
var redrawSuffix = regexp.MustCompile(`^(.+)_\d+$`)

// nextArtworkName is the first free "<base>_N" (N ≥ 2) in dir, base being name without a
// trailing "_<digits>".
func nextArtworkName(dir, name string) string {
	base := name
	if m := redrawSuffix.FindStringSubmatch(name); m != nil {
		base = m[1]
	}
	for n := 2; ; n++ {
		suffix := fmt.Sprintf("_%d", n)
		b := base
		if len(b)+len(suffix) > 40 {
			b = b[:40-len(suffix)]
		}
		cand := b + suffix
		if !fileExists(filepath.Join(dir, cand+".json")) {
			return cand
		}
	}
}

// loggedSpec is the newest logged spec drawn as name, or for its base name, or a minimal one.
func loggedSpec(dir, name string) artgen.Spec {
	logged, _ := artgen.ReadLog(dir)
	byName := map[string]artgen.Spec{}
	for _, r := range logged {
		byName[r.Spec.Name] = r.Spec
	}
	if sp, ok := byName[name]; ok {
		return sp
	}
	if m := redrawSuffix.FindStringSubmatch(name); m != nil {
		if sp, ok := byName[m[1]]; ok {
			return sp
		}
	}
	return artgen.Spec{Name: name, Title: artworkFileTitle(dir, name), Brief: "Redraw this object: " + name}
}

func artworkFileTitle(dir, name string) string {
	b, err := os.ReadFile(filepath.Join(dir, name+".json"))
	if err != nil {
		return name
	}
	var f struct {
		Title string `json:"title"`
	}
	if json.Unmarshal(b, &f) != nil || f.Title == "" {
		return name
	}
	return f.Title
}

// RedrawArtwork has Claude draw one of the video's own artworks again as a new file
// ("<base>_N") and saves a script version that uses it. It runs in the Claude queue.
func (s *Service) RedrawArtwork(videoID int64, name, feedback string) error {
	defer s.lockVideo(videoID)()
	v, err := s.d.Store.GetVideo(videoID)
	if err != nil {
		return err
	}
	if !v.Editable {
		return errNotEditable
	}
	if !slices.Contains([]store.Status{store.StatusScriptReview, store.StatusReady, store.StatusFailed}, v.Status) {
		return errArtworkBusy
	}
	_, sc, _, err := s.current(v)
	if err != nil {
		return err
	}
	if sc == nil {
		return errors.New("Video chưa có script")
	}
	if !pipeline.ArtworkDirSupported(context.Background(), s.d.Settings(), s.d.Runner) {
		return errors.New("make-video-free chưa hỗ trợ hình riêng cho từng video (cần gộp M14 vào develop), nên chưa vẽ lại được")
	}
	slides := sc.ArtworkSlides(name)
	if len(slides) == 0 {
		return fmt.Errorf("Không cảnh nào dùng hình %q", name)
	}
	videoDir := s.videoDir(v)
	dir := artworkDir(videoDir)
	prev, err := os.ReadFile(filepath.Join(dir, name+".json"))
	if err != nil {
		return fmt.Errorf("Hình %q không phải hình vẽ riêng của video này", name)
	}
	spec := loggedSpec(dir, name)
	title := spec.Title
	spec.Name, spec.Slides = nextArtworkName(dir, name), slides
	input := readInput(videoDir)
	if utf8.RuneCountInString(input) > maxInputForArt {
		input = string([]rune(input)[:maxInputForArt]) + "…"
	}
	scenes := sceneText(sc, spec, input)
	before := v.Status
	if err := s.d.Store.SetStatus(videoID, store.StatusDrawingArtwork, "Đang vẽ lại hình "+title); err != nil {
		return err
	}
	job := store.Job{VideoID: videoID, Kind: "artwork", State: "QUEUED"}
	_ = s.d.Store.AddJob(&job)
	s.claudeQ.Enqueue(claudeKey(videoID), func(ctx context.Context) error {
		defer s.awake.hold()()
		_ = s.d.Store.SetJobState(job.ID, "RUNNING", "")
		s.setProgress(videoID, &ProgressDTO{VideoID: videoID, Kind: "artwork"})
		defer s.clearProgress(videoID)
		start := time.Now()
		err := s.redrawJob(ctx, videoID, name, title, spec, scenes, feedback, prev, s.recordPID(job.ID))
		defer func() {
			state, msg := "DONE", ""
			switch {
			case ctx.Err() != nil:
				state = "CANCELED"
			case err != nil:
				state, msg = "FAILED", err.Error()
			}
			s.logJob(videoID, "artwork", state, time.Since(start).Seconds(), msg)
		}()
		switch {
		case ctx.Err() != nil:
			_ = s.d.Store.SetJobState(job.ID, "CANCELED", "")
			_ = s.d.Store.SetStatus(videoID, before, "")
		case err != nil:
			_ = s.d.Store.SetJobState(job.ID, "FAILED", err.Error())
			_ = s.d.Store.SetStatus(videoID, before, "")
		default:
			_ = s.d.Store.SetJobState(job.ID, "DONE", "")
		}
		s.changed(videoID)
		return err
	})
	s.changed(videoID)
	return nil
}

func (s *Service) redrawJob(ctx context.Context, videoID int64, name, title string, spec artgen.Spec, scenes, feedback string, prev []byte, onStart func(int)) error {
	v, err := s.d.Store.GetVideo(videoID)
	if err != nil {
		return err
	}
	dir := artworkDir(s.videoDir(v))
	r := s.drawer(onStart).Draw(ctx, dir, spec, scenes, feedback, prev)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if r.Failed {
		return errors.New("Vẽ lại không được: " + r.Reason)
	}
	unlock := s.lockVideo(videoID)
	defer unlock()
	v, err = s.d.Store.GetVideo(videoID) // re-read under the lock
	if err != nil {
		return err
	}
	_, sc, _, err := s.current(v)
	if err != nil {
		return err
	}
	out, err := sc.WithArtworkReplaced(name, r.Name)
	if err != nil {
		return err
	}
	return s.saveManual(v, out, "manual", "Vẽ lại hình "+title)
}

// slideArtwork is the card view of the video's own drawings a slide uses, plus drawings
// declared for it that failed (and so are not in the script).
func slideArtwork(videoID int64, videoDir string, sc *scriptmodel.Script, slideID string, logged []artgen.Result) []ArtworkDTO {
	dir := artworkDir(videoDir)
	titles := map[string]string{}
	for _, r := range logged {
		titles[r.Spec.Name] = r.Spec.Title
	}
	out := []ArtworkDTO{}
	for _, name := range sc.SlideArtwork(slideID) {
		if !fileExists(filepath.Join(dir, name+".json")) {
			continue // a theme drawing
		}
		a := ArtworkDTO{Name: name, Title: titles[name]}
		if a.Title == "" {
			a.Title = artworkFileTitle(dir, name)
		}
		if fileExists(filepath.Join(dir, name+".png")) {
			a.PreviewURL = media.FileURL(videoID, "artwork/"+name+".png")
		}
		out = append(out, a)
	}
	for _, r := range logged {
		if !r.Failed || !slices.Contains(r.Spec.Slides, slideID) || fileExists(filepath.Join(dir, r.Spec.Name+".json")) {
			continue
		}
		out = append(out, ArtworkDTO{Name: r.Spec.Name, Title: r.Spec.Title, Failed: true, Reason: r.Reason})
	}
	return out
}
