package service

import (
	"clip-publisher/internal/caption"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"clip-publisher/internal/artgen"
	"clip-publisher/internal/media"
	"clip-publisher/internal/photos"
	"clip-publisher/internal/pipeline"
	"clip-publisher/internal/scriptmodel"
	"clip-publisher/internal/store"
	"clip-publisher/internal/workspace"
)

func (s *Service) summary(v store.Video) VideoSummary {
	out := VideoSummary{ID: v.ID, Title: v.Title, Status: string(v.Status), StatusDetail: v.StatusDetail,
		Origin: v.Origin, Editable: v.Editable, UpdatedAt: v.UpdatedAt.Format(time.RFC3339),
		ThumbURL: media.ThumbURL(v.ID), QueuePos: s.renderQ.Position(renderKey(v.ID)),
		Location: s.trashTarget(v), Cleaned: !v.CleanedAt.IsZero(), Approved: !v.ApprovedAt.IsZero(), Posted: []string{}}
	if r, err := s.d.Store.LatestRender(v.ID, "render"); err == nil && r.State == "DONE" {
		out.Duration = s.renderDuration(r.ReportPath)
	}
	if out.QueuePos < 0 && s.claudeQ.Position(claudeKey(v.ID)) >= 0 {
		out.QueuePos = s.claudeQ.Position(claudeKey(v.ID))
	}
	return out
}

// List returns the library (hidden videos excluded).
func (s *Service) List() ([]VideoSummary, error) {
	vs, err := s.d.Store.ListVideos(false)
	if err != nil {
		return nil, err
	}
	out := make([]VideoSummary, 0, len(vs))
	posted := s.postedOn()
	for _, v := range vs {
		sum := s.summary(v)
		if p := posted[v.ID]; p != nil {
			sum.Posted = p
		}
		out = append(out, sum)
	}
	return out, nil
}

// Detail returns everything the video panel needs.
func (s *Service) Detail(videoID int64) (VideoDetail, error) {
	v, err := s.d.Store.GetVideo(videoID)
	if err != nil {
		return VideoDetail{}, err
	}
	d := VideoDetail{Video: s.summary(v), Voice: v.VoiceProfile, Music: v.Music, CurrentVersion: v.CurrentVersion,
		Versions: []VersionDTO{}, Slides: []SlideDTO{}, Shots: []ShotDTO{}, Sources: []SourceDTO{}, Warnings: []scriptmodel.Warning{},
		Changes: []scriptmodel.SlideChange{}, Renders: []RenderDTO{}, Chat: []workspace.ChatMessage{}, LogTail: []string{}}
	dir := s.videoDir(v)
	d.Caption, d.CaptionMax, d.CaptionTags = caption.Read(dir), caption.MaxChars, caption.Hashtags
	d.Episode, _ = s.d.Store.Episode(videoID)
	d.Posts = s.postDTOs(videoID)
	for _, p := range d.Posts {
		if p.Posted {
			d.Video.Posted = append(d.Video.Posted, p.Key)
		}
	}

	vers, _ := s.d.Store.ListVersions(videoID)
	for _, ver := range vers {
		d.Versions = append(d.Versions, VersionDTO{N: ver.N, Author: ver.Author, Summary: ver.Summary,
			CreatedAt: ver.CreatedAt.Local().Format("02/01 15:04")})
	}
	renders, _ := s.d.Store.ListRenders(videoID)
	for _, r := range renders {
		dto := RenderDTO{ID: r.ID, Version: r.Version, Kind: r.Kind, State: r.State,
			URL: media.RenderURL(r.ID), Error: r.Error, Seconds: r.Seconds, StartedAt: r.StartedAt.Local().Format("02/01 15:04"),
			Checks: r.Checks}
		if r.State == "DONE" {
			_, err := os.Stat(r.MP4Path)
			dto.Missing = err != nil
		}
		d.Renders = append(d.Renders, dto)
	}
	if v.Editable {
		d.Chat, _ = workspace.ReadChat(dir)
	}

	s.mu.Lock()
	if p, ok := s.progress[videoID]; ok {
		snap := p.withTimes()
		d.Progress = &snap
	}
	d.LogTail = append(d.LogTail, s.logTail[videoID]...)
	s.mu.Unlock()
	if len(d.LogTail) == 0 && v.Status == store.StatusFailed {
		if r, err := s.d.Store.LatestRender(videoID, "render"); err == nil && r.LogPath != "" {
			if b, err := os.ReadFile(r.LogPath); err == nil {
				d.LogTail = pipeline.Tail(string(b), 20)
			}
		}
	}

	d.Engine = string(pipeline.Engine2D)
	_, sc, notes, err := s.current(v)
	if err != nil || sc == nil {
		return d, nil
	}
	if pipeline.Is3DVersion(sc.SchemaVersion) {
		d.Engine = string(pipeline.Engine3D)
	}
	shotIDs := map[string]bool{}
	for _, sh := range sc.Shots {
		shotIDs[sh.ID] = true
		d.Shots = append(d.Shots, ShotDTO{ID: sh.ID, RawJSON: string(sh.Raw)})
	}
	for _, src := range sc.Sources {
		d.Sources = append(d.Sources, SourceDTO{Text: src, NeedsCheck: scriptmodel.NeedsCheck(src)})
	}
	var starts []float64
	var report *pipeline.Report
	for _, r := range renders { // newest first
		if r.Kind == "render" && r.State == "DONE" && r.Version == v.CurrentVersion {
			if rep, err := pipeline.ReadReport(r.ReportPath); err == nil {
				report, starts = rep, pipeline.SlideStarts(rep)
			}
			break
		}
	}
	previewDir := filepath.Dir(workspace.PreviewMP4Path(dir, v.CurrentVersion))
	chosen, _ := photos.Index(dir)
	logged, _ := artgen.ReadLog(artworkDir(dir))
	for i, sl := range sc.Slides {
		n := notes.Slides[sl.ID]
		dto := SlideDTO{ID: sl.ID, Title: sl.Title, Subtitle: sl.Subtitle, Narration: sl.Narration,
			SceneSummary: sl.SceneSummary, Note: n.Note, TimeHint: n.TimeHint, Claim: sl.Claim,
			NeedsCheck: scriptmodel.NeedsCheck(sl.Title + sl.Subtitle + sl.Narration),
			EstSeconds: scriptmodel.EstimateNarrationSeconds(sl.Narration), RawJSON: string(sl.Raw)}
		if shotIDs[sl.Shot] {
			dto.Shot = sl.Shot
		}
		if png := previewPNG(previewDir, i, sl.Shot); png != "" {
			rel, _ := filepath.Rel(dir, png)
			dto.PreviewURL = media.FileURL(videoID, filepath.ToSlash(rel))
			dto.PreviewShot = sl.Shot
		}
		if dto.Link = sl.Link; sl.Link != nil {
			if png := filepath.Join(previewDir, "slides", fmt.Sprintf("%02d-link.png", i+1)); fileExists(png) {
				rel, _ := filepath.Rel(dir, png)
				dto.LinkURL = media.FileURL(videoID, filepath.ToSlash(rel))
			}
		}
		if f := sc.PhotoFile(sl.ID); f != "" && filepath.IsLocal(f) {
			dto.PhotoURL = media.FileURL(videoID, filepath.ToSlash(f))
		}
		dto.PhotoQueries = n.PhotoQueries
		dto.Photos = chosen[sl.ID]
		dto.Effects = sl.Effects
		dto.HasVoice = pipeline.HasVoice(workspace.VoiceDir(dir), sl.ID)
		dto.Artwork = slideArtwork(videoID, dir, sc, sl.ID, logged)
		if i < len(starts) {
			dto.StartSec = starts[i]
		}
		d.Slides = append(d.Slides, dto)
	}
	d.Warnings = append(d.Warnings, scriptmodel.ScriptWarnings(sc)...)
	for _, w := range s.validatorWarnings(v) {
		d.Warnings = append(d.Warnings, scriptmodel.Warning{Message: w})
	}
	if report != nil {
		d.Warnings = append(d.Warnings, pipeline.TimingWarnings(sc, notes, report)...)
	}
	if v.CurrentVersion > 1 {
		if prev, err := s.d.Store.GetVersion(videoID, v.CurrentVersion-1); err == nil {
			if b, err := os.ReadFile(prev.ScriptPath); err == nil {
				if ps, err := scriptmodel.Parse(b); err == nil {
					d.Changes = scriptmodel.Diff(ps, sc)
				}
			}
		}
	}
	if v.Editable && v.Status != store.StatusRendering {
		d.MusicOnly = s.remixSource(v, sc, v.Music, s.d.Settings()) != nil
	}
	return d, nil
}

// renderDuration is a finished render's total seconds, read from its report once.
func (s *Service) renderDuration(reportPath string) float64 {
	s.mu.Lock()
	d, ok := s.durations[reportPath]
	s.mu.Unlock()
	if ok {
		return d
	}
	rep, err := pipeline.ReadReport(reportPath)
	if err != nil {
		return 0 // not cached: the report may still appear
	}
	s.mu.Lock()
	s.durations[reportPath] = rep.TotalDuration
	s.mu.Unlock()
	return rep.TotalDuration
}

// validatorWarnings returns cached validate warnings for the current version. After a restart
// the cache is empty: validation then runs in the background (a Python start takes a second or
// more) and the panel reloads through video:changed when it is done.
func (s *Service) validatorWarnings(v store.Video) []string {
	ver, err := s.d.Store.GetVersion(v.ID, v.CurrentVersion)
	if err != nil {
		return nil
	}
	path := ver.ScriptPath
	s.mu.Lock()
	defer s.mu.Unlock()
	if w, ok := s.warnings[path]; ok {
		return w
	}
	if !s.validating[path] {
		s.validating[path] = true
		go s.validateInBackground(v.ID, s.videoDir(v), path)
	}
	return nil
}

func (s *Service) validateInBackground(videoID int64, dir, path string) {
	defer func() {
		s.mu.Lock()
		delete(s.validating, path)
		s.mu.Unlock()
	}()
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	_, w, err := s.validate(context.Background(), dir, b)
	if err != nil {
		return
	}
	s.mu.Lock()
	s.warnings[path] = w
	s.mu.Unlock()
	s.changed(videoID)
}

// previewPNG returns the preview image of slide i (0-based) if `render --preview` wrote one, else
// "". A 2.0–2.5 script has one PNG per slide (slides/NN.png); a 2.6 script writes one contact
// sheet per animated shot (shots/<shot id>.png), shown for every slide of that shot.
func previewPNG(previewDir string, i int, shot string) string {
	var png string
	if shot != "" {
		if filepath.Base(shot) != shot || strings.HasPrefix(shot, ".") {
			return ""
		}
		png = filepath.Join(previewDir, "shots", shot+".png")
	} else {
		png = filepath.Join(previewDir, "slides", fmt.Sprintf("%02d.png", i+1))
	}
	if _, err := os.Stat(png); err != nil {
		return ""
	}
	return png
}
