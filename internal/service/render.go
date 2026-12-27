package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"clip-publisher/internal/config"
	"clip-publisher/internal/pipeline"
	"clip-publisher/internal/runner"
	"clip-publisher/internal/scriptmodel"
	"clip-publisher/internal/store"
	"clip-publisher/internal/workspace"
)

const (
	voiceETA  = 30 // seconds per voice (PRD F5.2)
	renderETA = 60 // seconds for audio mix + encode
)

func (s *Service) setProgress(id int64, p *ProgressDTO) {
	s.mu.Lock()
	s.progress[id] = p
	s.mu.Unlock()
}

func (s *Service) clearProgress(id int64) {
	s.mu.Lock()
	delete(s.progress, id)
	s.mu.Unlock()
}

func (s *Service) emitProgress(id int64) {
	s.mu.Lock()
	p, ok := s.progress[id]
	var snap ProgressDTO
	if ok {
		snap = *p
	}
	s.mu.Unlock()
	if ok {
		s.d.Emit("job:progress", snap.withTimes())
	}
}

func (s *Service) addLog(id int64, line string) {
	s.mu.Lock()
	t := append(s.logTail[id], line)
	if len(t) > liveLogLines {
		t = t[len(t)-liveLogLines:]
	}
	s.logTail[id] = t
	s.mu.Unlock()
	s.d.Emit("job:log", map[string]any{"videoId": id, "line": line})
}

// Preview draws the slide PNGs, or per-shot contact sheets for 2.6, of the current version (PRD F4.3). Status is unchanged.
func (s *Service) Preview(videoID int64) error {
	defer s.lockVideo(videoID)()
	return s.preview(videoID)
}

func (s *Service) preview(videoID int64) error {
	v, err := s.editable(videoID)
	if err != nil {
		return err
	}
	if s.renderQ.Position(renderKey(videoID)) >= 0 {
		return ErrBusy
	}
	ver, err := s.d.Store.GetVersion(videoID, v.CurrentVersion)
	if err != nil {
		return err
	}
	out := workspace.PreviewMP4Path(s.videoDir(v), v.CurrentVersion)
	r := store.Render{VideoID: videoID, Version: v.CurrentVersion, Kind: "preview", MP4Path: out, State: "RUNNING"}
	if err := s.d.Store.AddRender(&r); err != nil {
		return err
	}
	job := store.Job{VideoID: videoID, Kind: "preview", State: "QUEUED"}
	_ = s.d.Store.AddJob(&job)
	s.renderQ.Enqueue(renderKey(videoID), func(ctx context.Context) error {
		defer s.awake.hold()()
		_ = s.d.Store.SetJobState(job.ID, "RUNNING", "")
		start := time.Now()
		_ = os.MkdirAll(filepath.Dir(out), 0o755)
		cmd := pipeline.PreviewCmd(s.d.Settings(), ver.ScriptPath, out)
		cmd.OnStart = s.recordPID(job.ID)
		res, err := s.d.Runner.Run(ctx, cmd, nil)
		state, msg := "DONE", ""
		switch {
		case ctx.Err() != nil:
			state = "CANCELED"
		case err != nil:
			state, msg = "FAILED", err.Error()
		case res.ExitCode != 0:
			state, msg = "FAILED", strings.Join(pipeline.Tail(res.Output, 3), " / ")
		}
		_ = s.d.Store.FinishRender(r.ID, state, msg, time.Since(start).Seconds())
		_ = s.d.Store.SetJobState(job.ID, state, msg)
		s.logJob(videoID, "preview", state, time.Since(start).Seconds(), msg)
		s.changed(videoID)
		return nil
	})
	s.changed(videoID)
	return nil
}

// Render runs the voice + video pipeline on the current version (PRD F5).
func (s *Service) Render(videoID int64) error {
	defer s.lockVideo(videoID)()
	return s.render(videoID)
}

func (s *Service) render(videoID int64) error {
	v, err := s.editable(videoID)
	if err != nil {
		return err
	}
	if s.renderQ.Position(renderKey(videoID)) >= 0 {
		return ErrBusy
	}
	ver, err := s.d.Store.GetVersion(videoID, v.CurrentVersion)
	if err != nil {
		return err
	}
	_, sc, _, err := s.current(v)
	if err != nil {
		return err
	}
	set := s.d.Settings()
	dir := s.videoDir(v)
	voice, music := v.VoiceProfile, v.Music
	rendered, err := s.hasDoneRender(videoID)
	if err != nil {
		return err
	}
	if rendered {
		// A re-render follows the current default voice. Music stays per video: the picker in the
		// video header (SetMusic) chooses it.
		voice = set.DefaultVoice
		if voice != v.VoiceProfile {
			if err := dropVoiceCache(workspace.VoiceDir(dir)); err != nil {
				return err
			}
		}
		if err := s.d.Store.SetVoiceMusic(videoID, voice, music); err != nil {
			return err
		}
	}
	// A change of music (or music volume) only needs the audio mixed again on the last render.
	from := s.remixSource(v, sc, music, set)
	if from != nil && !pipeline.RemixSupported(context.Background(), set, s.d.Runner, ver.ScriptPath) {
		from = nil
	}
	m, vol := musicKey(music, set.MusicVolume)
	r := store.Render{VideoID: videoID, Version: v.CurrentVersion, Kind: "render", State: "RUNNING", Music: m, MusicVolume: vol}
	if err := s.d.Store.AddRender(&r); err != nil {
		return err
	}
	// Files are named after the render ID, so a re-render never overwrites an earlier one.
	r.MP4Path = workspace.RenderMP4Path(dir, v.CurrentVersion, r.ID)
	r.LogPath = workspace.RenderLogPath(dir, v.CurrentVersion, r.ID)
	r.ReportPath = pipeline.ReportPath(r.MP4Path)
	if err := s.d.Store.SetRenderPaths(r.ID, r.MP4Path, r.ReportPath, r.LogPath); err != nil {
		return err
	}
	job := store.Job{VideoID: videoID, Kind: "render", State: "QUEUED"}
	_ = s.d.Store.AddJob(&job)
	if err := s.d.Store.SetStatus(videoID, store.StatusRendering, ""); err != nil {
		return err
	}
	_ = s.d.Store.SetApproved(videoID, false) // a new render needs a new look
	voiceDir := workspace.VoiceDir(dir)
	p := &ProgressDTO{VideoID: videoID, Kind: "render", VoiceTotal: pipeline.PendingVoices(voiceDir, sc)}
	s.setProgress(videoID, p)
	s.mu.Lock()
	s.logTail[videoID] = nil
	s.mu.Unlock()

	pos := s.renderQ.Enqueue(renderKey(videoID), func(ctx context.Context) error {
		defer s.awake.hold()()
		_ = s.d.Store.SetJobState(job.ID, "RUNNING", "")
		s.mu.Lock()
		p.QueuePos, p.StartedAt = 0, time.Now()
		s.mu.Unlock()
		s.emitProgress(videoID)
		s.changed(videoID)
		s.renderJob(ctx, videoID, v.Title, r, job, ver.ScriptPath, voiceDir, voice, music, set, p, from, true)
		s.clearProgress(videoID)
		s.changed(videoID)
		return nil
	})
	s.mu.Lock()
	p.QueuePos = pos
	s.mu.Unlock()
	s.changed(videoID)
	return nil
}

// renderJob runs one queued render. With trim, a render that stops only on overlapping moves is
// repaired (trimMoves) and rendered again, once, as part of the same job.
func (s *Service) renderJob(ctx context.Context, videoID int64, title string, r store.Render, job store.Job,
	script, voiceDir, voice, music string, set config.Settings, p *ProgressDTO, from *store.Render, trim bool) {
	start := time.Now()
	var logMu sync.Mutex
	_ = os.MkdirAll(filepath.Dir(r.LogPath), 0o755)
	logf, _ := os.OpenFile(r.LogPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	// An animated script can still hold moving-character errors (e.g. a version Claude could not
	// repair): render would find them only after recording every voice. Check first.
	if errs := s.renderShotErrors(ctx, script); len(errs) > 0 {
		if logf != nil {
			fmt.Fprintln(logf, strings.Join(errs, "\n"))
			logf.Close()
		}
		secs := time.Since(start).Seconds()
		msg := "Cảnh quay còn lỗi, sửa script rồi render lại: " + errs[0]
		_ = s.d.Store.FinishRender(r.ID, "FAILED", msg, secs)
		_ = s.d.Store.SetJobState(job.ID, "FAILED", msg)
		_ = s.d.Store.SetStatus(videoID, store.StatusFailed, fmt.Sprintf("Render (%s): %s", pipeline.StepValidate, msg))
		s.logJob(videoID, "render", "FAILED", secs, msg)
		return
	}
	feed := func(line string) {
		logMu.Lock()
		if logf != nil {
			fmt.Fprintln(logf, line)
		}
		logMu.Unlock()
		s.mu.Lock()
		changed := (&p.Progress).Feed(line)
		s.mu.Unlock()
		s.addLog(videoID, line)
		if changed {
			s.emitProgress(videoID)
		}
	}
	kind := "render"
	var res runner.Result
	var err error
	remixed := false
	if from != nil {
		// Only the music changed: mix the audio again on the last render's picture (seconds).
		feed("Chỉ đổi nhạc: giữ nguyên hình của " + filepath.Base(from.MP4Path) + ", trộn lại tiếng")
		rc := pipeline.RemixCmd(set, script, voiceDir, from.MP4Path, r.MP4Path, music)
		rc.OnStart = s.recordPID(job.ID)
		res, err = s.d.Runner.Run(ctx, rc, feed)
		_, statErr := os.Stat(r.MP4Path)
		switch {
		case ctx.Err() != nil:
		case err == nil && res.ExitCode == 0 && statErr == nil:
			remixed, kind = true, "remix"
		default:
			why := lastMeaningful(res.Output)
			if err != nil {
				why = err.Error()
			}
			s.d.Log.Warn("remix failed, rendering in full", "video", videoID, "error", why)
			feed("Không trộn lại được tiếng (" + why + "), render đầy đủ")
		}
	}
	if !remixed && ctx.Err() == nil {
		cmd := pipeline.RenderCmd(set, script, voiceDir, r.MP4Path, config.VoiceProfilePath(set, voice), music)
		cmd.OnStart = s.recordPID(job.ID)
		res, err = s.d.Runner.Run(ctx, cmd, feed)
	}
	if logf != nil {
		logf.Close()
	}
	secs := time.Since(start).Seconds()
	s.mu.Lock()
	step := string(p.Step)
	s.mu.Unlock()
	_, statErr := os.Stat(r.MP4Path)
	switch {
	case ctx.Err() != nil || errors.Is(err, context.Canceled):
		_ = s.d.Store.FinishRender(r.ID, "CANCELED", "", secs)
		_ = s.d.Store.SetJobState(job.ID, "CANCELED", "")
		_ = s.d.Store.SetStatus(videoID, store.StatusScriptReview, "Đã huỷ render")
		s.logJob(videoID, kind, "CANCELED", secs, "")
	case err != nil || res.ExitCode != 0 || statErr != nil:
		msg := lastMeaningful(res.Output)
		if err != nil {
			msg = err.Error()
		}
		if step == "" {
			step = string(pipeline.StepValidate)
		}
		_ = s.d.Store.FinishRender(r.ID, "FAILED", msg, secs)
		if overlaps := pipeline.MoveOverlaps(res.Output); trim && err == nil && len(overlaps) > 0 {
			next, nextScript, terr := s.trimMoves(ctx, videoID, r, overlaps)
			if terr == nil {
				s.logJob(videoID, kind, "FAILED", secs, fmt.Sprintf("%s: %s (moves trimmed in v%d, rendering again)", step, msg, next.Version))
				s.changed(videoID)
				s.renderJob(ctx, videoID, title, next, job, nextScript, voiceDir, voice, music, set, p, nil, false)
				return
			}
			s.d.Log.Warn("cannot trim overlapping moves", "video", videoID, "error", terr)
		}
		_ = s.d.Store.SetJobState(job.ID, "FAILED", msg)
		_ = s.d.Store.SetStatus(videoID, store.StatusFailed, fmt.Sprintf("Render (%s): %s", step, msg))
		s.logJob(videoID, kind, "FAILED", secs, fmt.Sprintf("%s: %s", step, msg))
	default:
		_ = s.d.Store.FinishRender(r.ID, "DONE", "", secs)
		s.logJob(videoID, kind, "DONE", secs, "")
		checks := s.checkVideo(videoID, r)
		_ = s.d.Store.SetJobState(job.ID, "DONE", "")
		_ = s.d.Store.SetStatus(videoID, store.StatusReady, "")
		_ = s.d.Store.SetCleaned(videoID, time.Time{}) // it has a playable video again
		if len(checks) > 0 {
			s.d.Notify("Video đã render xong, có cảnh báo", fmt.Sprintf("%s: %s", title, checks[0]))
		} else {
			s.d.Notify("Video đã render xong", title)
		}
	}
}

// trimMoves repairs a render that stopped on overlapping moves. The script's moves are timed before
// any voice exists, so a move longer than its spoken narration runs into the next slide's move; the
// error carries the real start times, and the earlier move is shortened to fit them. The result is
// a new script version and a new render row for it; the failed version and render are kept.
func (s *Service) trimMoves(ctx context.Context, videoID int64, r store.Render, overlaps []scriptmodel.MoveOverlap) (store.Render, string, error) {
	defer s.lockVideo(videoID)()
	v, err := s.d.Store.GetVideo(videoID)
	if err != nil {
		return r, "", err
	}
	if v.CurrentVersion != r.Version {
		return r, "", fmt.Errorf("current version is v%d, not the rendered v%d", v.CurrentVersion, r.Version)
	}
	_, sc, notes, err := s.current(v)
	if err != nil {
		return r, "", err
	}
	script, ids, err := sc.WithMovesTrimmed(overlaps)
	if err != nil {
		return r, "", err
	}
	dir := s.videoDir(v)
	errs, warns, err := s.validate(ctx, dir, script)
	if err != nil {
		return r, "", err
	}
	if len(errs) > 0 {
		return r, "", errors.New(strings.Join(errs, "; "))
	}
	summary := "Rút ngắn chuyển động cho khớp giọng đọc: cảnh " + strings.Join(ids, ", ")
	if err := s.saveVersion(&v, script, notes, "auto", summary, warns); err != nil {
		return r, "", err
	}
	next := store.Render{VideoID: videoID, Version: v.CurrentVersion, Kind: r.Kind, State: "RUNNING", Music: r.Music, MusicVolume: r.MusicVolume}
	if err := s.d.Store.AddRender(&next); err != nil {
		return r, "", err
	}
	next.MP4Path = workspace.RenderMP4Path(dir, next.Version, next.ID)
	next.LogPath = workspace.RenderLogPath(dir, next.Version, next.ID)
	next.ReportPath = pipeline.ReportPath(next.MP4Path)
	if err := s.d.Store.SetRenderPaths(next.ID, next.MP4Path, next.ReportPath, next.LogPath); err != nil {
		return r, "", err
	}
	return next, workspace.ScriptPath(dir, next.Version), nil
}

// hasDoneRender reports whether the video already has a finished full render (so this one is a re-render).
func (s *Service) hasDoneRender(videoID int64) (bool, error) {
	rs, err := s.d.Store.ListRenders(videoID)
	if err != nil {
		return false, err
	}
	for _, r := range rs {
		if r.Kind == "render" && r.State == "DONE" {
			return true, nil
		}
	}
	return false, nil
}

// dropVoiceCache removes recorded narration so the next render re-records it with the new voice.
// The pipeline only re-records a voice whose text changed, so a voice change needs this.
func dropVoiceCache(voiceDir string) error {
	for _, ext := range []string{"*.wav", "*.flac"} {
		files, err := filepath.Glob(filepath.Join(voiceDir, ext))
		if err != nil {
			return err
		}
		for _, f := range files {
			if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	return nil
}

var (
	// make_video.py's wrapper line after a failed voice command; the reason is the ERROR line before it.
	voiceFailedRe = regexp.MustCompile(`^ERROR voice command failed for (\S+) \(exit \d+\)$`)
	// make-voice-free's duration check, e.g. "ERROR ket: voice is 15.22 s, outside 0.3-14.0 s; ...".
	voiceLengthRe = regexp.MustCompile(`^ERROR (\S+): voice is ([\d.]+) s, outside ([\d.]+)-([\d.]+) s`)
)

// lastMeaningful prefers the last ERROR line, else the last line. When that line is make_video.py's
// generic "voice command failed", the voice tool's own ERROR line before it is used instead, and a
// voice that is too long is explained in Vietnamese.
func lastMeaningful(out string) string {
	tail := pipeline.Tail(out, 20)
	for i := len(tail) - 1; i >= 0; i-- {
		line := strings.TrimSpace(tail[i])
		if !strings.HasPrefix(line, "ERROR") {
			continue
		}
		if voiceFailedRe.MatchString(line) && i > 0 {
			if prev := strings.TrimSpace(tail[i-1]); strings.HasPrefix(prev, "ERROR") {
				line = prev
			}
		}
		if m := voiceLengthRe.FindStringSubmatch(line); m != nil {
			return fmt.Sprintf("Lời đọc cảnh %q dài %s s, vượt giới hạn %s–%s s. Rút gọn lời đọc cảnh này (hoặc tách thành 2 cảnh) rồi render lại.",
				m[1], m[2], m[3], m[4])
		}
		return line
	}
	if len(tail) == 0 {
		return "không có output"
	}
	return strings.TrimSpace(tail[len(tail)-1])
}

// Cancel stops (or un-queues) whatever job the video has.
func (s *Service) Cancel(videoID int64) error {
	if pos := s.renderQ.Position(renderKey(videoID)); pos >= 0 {
		s.renderQ.Cancel(renderKey(videoID))
		if pos > 0 { // never started: settle its rows here
			s.settleCanceledRender(videoID)
		}
		return nil
	}
	if pos := s.claudeQ.Position(claudeKey(videoID)); pos >= 0 {
		s.claudeQ.Cancel(claudeKey(videoID))
		if pos > 0 {
			if j, err := s.d.Store.LastJob(videoID); err == nil {
				_ = s.d.Store.SetJobState(j.ID, "CANCELED", "")
			}
			_ = s.d.Store.SetStatus(videoID, store.StatusFailed, "Đã huỷ")
			s.changed(videoID)
		}
		return nil
	}
	return errors.New("Video không có việc nào đang chạy")
}

func (s *Service) settleCanceledRender(videoID int64) {
	if r, err := s.d.Store.LatestRender(videoID, "render"); err == nil && r.State == "RUNNING" {
		_ = s.d.Store.FinishRender(r.ID, "CANCELED", "", 0)
	}
	if r, err := s.d.Store.LatestRender(videoID, "preview"); err == nil && r.State == "RUNNING" {
		_ = s.d.Store.FinishRender(r.ID, "CANCELED", "", 0)
	}
	if j, err := s.d.Store.LastJob(videoID); err == nil {
		_ = s.d.Store.SetJobState(j.ID, "CANCELED", "")
	}
	if v, err := s.d.Store.GetVideo(videoID); err == nil && v.Status == store.StatusRendering {
		_ = s.d.Store.SetStatus(videoID, store.StatusScriptReview, "Đã huỷ render")
	}
	s.clearProgress(videoID)
	s.changed(videoID)
}

// Retry re-runs the last job of a video (PRD F3.6, F5.4, F5.6).
func (s *Service) Retry(videoID int64) error {
	defer s.lockVideo(videoID)()
	v, err := s.d.Store.GetVideo(videoID)
	if err != nil {
		return err
	}
	if isBusy(v) && s.hasActiveJob(videoID) {
		return ErrBusy
	}
	if isBusy(v) {
		_ = s.d.Store.SetStatus(videoID, store.StatusFailed, v.StatusDetail)
	}
	j, err := s.d.Store.LastJob(videoID)
	if err != nil {
		return errors.New("không có việc nào để chạy lại")
	}
	dir := s.videoDir(v)
	switch j.Kind {
	case "script":
		input := readInput(dir)
		if strings.TrimSpace(input) == "" {
			return errors.New("không tìm thấy kịch bản gốc (input.md)")
		}
		if err := s.d.Store.SetStatus(videoID, store.StatusGeneratingScript, ""); err != nil {
			return err
		}
		s.runClaude(videoID, "script", scriptgenRequestNew(input), store.StatusFailed)
		s.changed(videoID)
		return nil
	case "chat":
		msg := lastUserMessage(dir)
		if msg == "" {
			return errors.New("không có yêu cầu nào để gửi lại")
		}
		_ = s.d.Store.SetStatus(videoID, store.StatusScriptReview, "")
		raw, _, notes, err := s.current(v)
		if err != nil {
			return err
		}
		chat, _ := workspace.ReadChat(dir)
		_ = s.d.Store.SetStatus(videoID, store.StatusGeneratingScript, "")
		s.runClaude(videoID, "chat", scriptgenRequestEdit(raw, notes, chat, msg), store.StatusScriptReview)
		s.changed(videoID)
		return nil
	case "preview":
		return s.preview(videoID)
	default:
		_ = s.d.Store.SetStatus(videoID, store.StatusScriptReview, "")
		return s.render(videoID)
	}
}

func (s *Service) hasActiveJob(id int64) bool {
	return s.renderQ.Position(renderKey(id)) >= 0 || s.claudeQ.Position(claudeKey(id)) >= 0
}

// checkVideo runs the posting check (ffprobe) on a finished render, stores and logs what it
// found, and returns it. A check that cannot run is itself a warning; it never fails the render.
func (s *Service) checkVideo(videoID int64, r store.Render) []string {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	checks, err := s.d.Probe(ctx, r.MP4Path)
	if err != nil {
		checks = []string{"Không kiểm tra được video bằng ffprobe: " + err.Error()}
	}
	_ = s.d.Store.SetRenderChecks(r.ID, checks)
	if len(checks) > 0 {
		s.d.Log.Warn("video check", "video", videoID, "render", r.ID, "warnings", strings.Join(checks, "; "))
	}
	return checks
}

// renderShotErrors is the moving-character check of an animated (2.6+) script before rendering;
// none for older scripts, or when the check cannot run (render checks again anyway).
func (s *Service) renderShotErrors(ctx context.Context, script string) []string {
	b, err := os.ReadFile(script)
	if err != nil {
		return nil
	}
	sc, err := scriptmodel.Parse(b)
	if err != nil || !scriptmodel.HasShots(sc.SchemaVersion) {
		return nil
	}
	errs, err := s.shotCheck(ctx, script)
	if err != nil {
		s.d.Log.Warn("shot check before render", "error", err)
		return nil
	}
	return errs
}

// musicKey is what a render's audio depends on of the music: the file name and, with music, the
// volume (rounded as it is passed to make_video.py). No music has no volume.
func musicKey(music string, volume float64) (string, float64) {
	if music == "" {
		return "", 0
	}
	return music, math.Round(volume*100) / 100
}

// remixSource is the finished render that a music-only change can reuse (make-video-free
// `remix`), or nil: the newest done render of the current version, whose mp4 and report are
// still there, with every voice already recorded, and made with other music or another volume.
// Renders from before store v5 did not record their music: their report's music hash is used.
func (s *Service) remixSource(v store.Video, sc *scriptmodel.Script, music string, set config.Settings) *store.Render {
	rs, err := s.d.Store.ListRenders(v.ID)
	if err != nil {
		return nil
	}
	var last *store.Render
	for i := range rs {
		if rs[i].Kind == "render" && rs[i].State == "DONE" {
			last = &rs[i]
			break
		}
	}
	if last == nil || last.Version != v.CurrentVersion || sc == nil {
		return nil
	}
	for _, p := range []string{last.MP4Path, last.ReportPath} {
		if _, err := os.Stat(p); err != nil {
			return nil
		}
	}
	if pipeline.PendingVoices(workspace.VoiceDir(s.videoDir(v)), sc) != 0 {
		return nil
	}
	m, vol := musicKey(music, set.MusicVolume)
	if last.MusicVolume == 0 && last.Music == "" { // not recorded: compare the music file only
		if sameMusicFile(last.ReportPath, config.MusicPath(set, music)) {
			return nil
		}
		return last
	}
	if last.Music == m && last.MusicVolume == vol {
		return nil // nothing about the music changed: a full render was asked for
	}
	return last
}

// sameMusicFile reports whether the render behind report used the music file path ("" = none),
// by the report's music_sha256. Unknown counts as the same (no shortcut).
func sameMusicFile(report, path string) bool {
	b, err := os.ReadFile(report)
	if err != nil {
		return true
	}
	var rep struct {
		MusicSHA *string `json:"music_sha256"`
	}
	if json.Unmarshal(b, &rep) != nil {
		return true
	}
	if path == "" {
		return rep.MusicSHA == nil
	}
	data, err := os.ReadFile(path)
	if err != nil || rep.MusicSHA == nil {
		return rep.MusicSHA == nil && err != nil
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]) == *rep.MusicSHA
}
