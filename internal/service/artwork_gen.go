package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"clip-publisher/internal/artgen"
	"clip-publisher/internal/scriptgen"
	"clip-publisher/internal/scriptmodel"
	"clip-publisher/internal/store"
)

// maxInputForArt caps how much of the owner's scene text goes into each drawing prompt.
const maxInputForArt = 4000

func artworkDir(videoDir string) string { return filepath.Join(videoDir, "artwork") }

// drawer builds the artwork drawer for the current settings.
func (s *Service) drawer(onStart func(int)) *artgen.Drawer {
	set := s.d.Settings()
	contract, _ := artgen.LoadContract(set.VideoRepo) // missing: prompts lack the guide, check still guards
	return &artgen.Drawer{Runner: s.d.Runner, Settings: set, AI: s.ai(), Contract: contract,
		Timeout: s.aiTimeout(), MaxRepairs: maxRepairs, OnStart: onStart}
}

// drawnList is the artwork already in a video's folder, for the edit prompt.
func drawnList(dir string) string {
	logged, _ := artgen.ReadLog(dir)
	var lines []string
	for _, r := range logged {
		if r.Failed {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, r.Name+".json")); err == nil {
			lines = append(lines, r.Name+" — "+r.Spec.Title)
		}
	}
	return strings.Join(lines, "\n")
}

// prepareArtwork sets gen.Prepare to draw the artwork Claude declares before each validate.
// Drawings are remembered across the repair rounds of one generation: a spec seen again is
// never drawn twice (a success is a file, a failure keeps its fallback).
func (s *Service) prepareArtwork(gen *scriptgen.Generator, req *scriptgen.Request, v store.Video, videoDir string, onStart func(int)) {
	dir := artworkDir(videoDir)
	req.Drawn = drawnList(dir)
	library := artgen.LibraryDir(gen.Settings.VideoRepo)
	limit := gen.ArtworkLimit // 0 when make-video-free cannot load a video's own artwork
	input := readInput(videoDir)
	if utf8.RuneCountInString(input) > maxInputForArt {
		input = string([]rune(input)[:maxInputForArt]) + "…"
	}
	tried := map[string]artgen.Result{}
	drawnNow := 0
	gen.Prepare = func(ctx context.Context, out *scriptgen.Output) error {
		var todo []artgen.Spec
		var again []artgen.Result
		seen := map[string]bool{}
		for _, sp := range out.NewArtwork {
			name := sp.Name
			switch {
			case !artgen.ValidName(name) || seen[name]:
				continue
			case fileExists(filepath.Join(library, name+".json")):
				continue // a theme name: the layer simply uses the shared drawing
			}
			seen[name] = true
			if r, ok := tried[name]; ok {
				again = append(again, r)
				continue
			}
			if fileExists(filepath.Join(dir, name+".json")) {
				continue // already drawn for this video
			}
			todo = append(todo, sp)
		}
		var results []artgen.Result
		if len(todo) > 0 && limit-drawnNow <= 0 {
			// Nothing may be drawn: every declared drawing falls back without touching the folder.
			for _, sp := range todo {
				r := artgen.Result{Spec: sp, Failed: true, Reason: artgen.ReasonOverLimit}
				tried[sp.Name] = r
				results = append(results, r)
			}
			todo = nil
		}
		if len(todo) > 0 {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return err
			}
			sc, _ := scriptmodel.Parse(out.Script)
			scenes := map[string]string{}
			for _, sp := range todo {
				scenes[sp.Name] = sceneText(sc, sp, input)
			}
			set := func(done, total int) {
				_ = s.d.Store.SetStatus(v.ID, store.StatusDrawingArtwork, fmt.Sprintf("Đang vẽ hình %d/%d", done, total))
				s.changed(v.ID)
			}
			d := s.drawer(onStart)
			results = d.DrawAll(ctx, dir, todo, scenes, max(limit-drawnNow, 0), set)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			for _, r := range results {
				tried[r.Spec.Name] = r
				if !r.Failed {
					drawnNow++
				}
			}
			_ = s.d.Store.SetStatus(v.ID, store.StatusGeneratingScript, "")
			s.changed(v.ID)
		}
		script, notes, err := artgen.ApplyResults(out.Script, out.Notes, append(again, results...))
		if err != nil {
			return err
		}
		out.Script, out.Notes = script, notes
		return nil
	}
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// sceneText is the text of the slides that use a drawing, plus the owner's scene text.
func sceneText(sc *scriptmodel.Script, sp artgen.Spec, input string) string {
	var b strings.Builder
	if sc != nil {
		ids := map[string]bool{}
		for _, id := range sp.Slides {
			ids[id] = true
		}
		for _, id := range sc.ArtworkSlides(sp.Name) {
			ids[id] = true
		}
		for _, sl := range sc.Slides {
			if ids[sl.ID] {
				fmt.Fprintf(&b, "Cảnh %s: %s — %s\nLời đọc: %s\n", sl.ID, sl.Title, sl.Subtitle, sl.Narration)
			}
		}
	}
	if strings.TrimSpace(input) != "" {
		b.WriteString("\nKịch bản gốc của chủ kênh (mục \"Hình ảnh\" mô tả hình):\n" + input + "\n")
	}
	return b.String()
}
