// Package service orchestrates videos: script generation, edits, versions, renders and imports.
// It is the only package the Wails bindings talk to.
package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"clip-publisher/internal/applog"
	"clip-publisher/internal/config"
	"clip-publisher/internal/jobs"
	"clip-publisher/internal/photos"
	"clip-publisher/internal/pipeline"
	"clip-publisher/internal/runner"
	"clip-publisher/internal/scriptmodel"
	"clip-publisher/internal/social"
	"clip-publisher/internal/store"
	"clip-publisher/internal/workspace"
)

// ErrBusy is returned when a video is being generated or rendered.
var ErrBusy = errors.New("Video đang được xử lý, hãy đợi hoặc huỷ")

// Deps are the service's collaborators.
type Deps struct {
	Store         *store.Store
	WS            *workspace.Workspace
	Settings      func() config.Settings
	Runner        runner.Runner
	ClaudeTimeout time.Duration // default 5 min
	Emit          func(event string, data any)
	Notify        func(title, body string)
	Trash         func(path string) error
	Photos        *photos.Client // Wikimedia Commons; nil = default client
	Log           *slog.Logger   // the app log (logs/app.log); nil = discard
	// Probe checks a finished mp4 for posting (ffprobe); nil = pipeline.ProbeCmd + CheckVideo.
	Probe func(ctx context.Context, mp4 string) ([]string, error)
	// KeepAwake stops idle sleep until the returned stop is called; nil = caffeinate.
	KeepAwake func() (stop func())
	// Automatic posting. Secrets nil = in-memory (tests); YouTube/Facebook nil = real endpoints.
	Secrets  social.Secrets
	YouTube  *social.YouTube
	Facebook *social.Facebook
	// VideoSeconds is the length of an mp4; nil = ffprobe.
	VideoSeconds func(ctx context.Context, mp4 string) (float64, error)
}

// Service is the orchestrator.
type Service struct {
	d       Deps
	renderQ *jobs.Queue
	awake   *awake // keeps the Mac awake while any job runs
	claudeQ *jobs.Queue
	postQ   *jobs.Queue // automatic posts, one at a time, apart from renders
	// autoposts are queued, running or failed automatic posts by postKey.
	autoposts map[string]*AutoPostDTO
	fbPending map[string]social.FBPage // Pages listed while connecting Facebook
	ytCancel  context.CancelFunc       // stops a YouTube login that is still waiting
	mu        sync.Mutex
	progress  map[int64]*ProgressDTO
	logTail   map[int64][]string
	warnings  map[string][]string // validator warnings by script path
	// validating holds script paths whose warnings are being computed in the background.
	validating map[string]bool
	// durations caches a finished render's total seconds by report path; reports are never
	// rewritten (a re-render gets a new file), so entries never go stale.
	durations map[string]float64
	vlocks    map[int64]*sync.Mutex
	catalogs  map[string]pipeline.EffectCatalog // effect names by make-video-free repo
	// ownedProcess reports whether a process group left by a crashed run is ours to kill.
	ownedProcess func(pgid int) bool
	now          func() time.Time // clock for cleanup ages (tests move it)
}

const (
	claudeTimeoutDefault = 5 * time.Minute
	maxRepairs           = 3
	liveLogLines         = 200
)

// New creates the service.
func New(d Deps) *Service {
	if d.ClaudeTimeout == 0 {
		d.ClaudeTimeout = claudeTimeoutDefault
	}
	if d.KeepAwake == nil {
		d.KeepAwake = caffeinate
	}
	if d.Log == nil {
		d.Log = applog.Discard()
	}
	if d.Probe == nil {
		r, set := d.Runner, d.Settings
		d.Probe = func(ctx context.Context, mp4 string) ([]string, error) {
			res, err := r.Run(ctx, pipeline.ProbeCmd(set(), mp4), nil)
			if err != nil {
				return nil, err
			}
			if res.ExitCode != 0 {
				return nil, fmt.Errorf("ffprobe thoát với mã %d: %s", res.ExitCode, strings.TrimSpace(res.Output))
			}
			return pipeline.CheckVideo(res.Output)
		}
	}
	if d.VideoSeconds == nil {
		r, set := d.Runner, d.Settings
		d.VideoSeconds = func(ctx context.Context, mp4 string) (float64, error) {
			res, err := r.Run(ctx, pipeline.ProbeCmd(set(), mp4), nil)
			if err != nil {
				return 0, err
			}
			if res.ExitCode != 0 {
				return 0, fmt.Errorf("ffprobe thoát với mã %d", res.ExitCode)
			}
			return pipeline.ProbeSeconds(res.Output)
		}
	}
	if d.Secrets == nil {
		d.Secrets = &social.MemSecrets{}
	}
	d.Secrets = social.Cached(d.Secrets) // the Keychain is read on every video detail
	if d.YouTube == nil {
		d.YouTube = &social.YouTube{}
	}
	if d.Facebook == nil {
		d.Facebook = &social.Facebook{}
	}
	if d.Photos == nil {
		d.Photos = &photos.Client{HTTP: &http.Client{Timeout: photoTimeout}}
	}
	if d.Emit == nil {
		d.Emit = func(string, any) {}
	}
	if d.Notify == nil {
		d.Notify = func(string, string) {}
	}
	return &Service{
		d: d, renderQ: jobs.NewQueue(), claudeQ: jobs.NewQueue(), postQ: jobs.NewQueue(), autoposts: map[string]*AutoPostDTO{}, awake: newAwake(d.KeepAwake),
		progress: map[int64]*ProgressDTO{}, logTail: map[int64][]string{}, warnings: map[string][]string{},
		validating: map[string]bool{}, durations: map[string]float64{}, vlocks: map[int64]*sync.Mutex{},
		catalogs: map[string]pipeline.EffectCatalog{}, ownedProcess: isPipelineGroup, now: time.Now,
	}
}

// lockVideo serialises state changes of one video (check-then-act across concurrent UI calls).
func (s *Service) lockVideo(id int64) func() {
	s.mu.Lock()
	m, ok := s.vlocks[id]
	if !ok {
		m = &sync.Mutex{}
		s.vlocks[id] = m
	}
	s.mu.Unlock()
	m.Lock()
	return m.Unlock
}

func (s *Service) recordPID(jobID int64) func(int) {
	return func(pgid int) { _ = s.d.Store.SetJobPID(jobID, pgid) }
}

// WaitIdle blocks until no job is queued or running (tests, shutdown).
func (s *Service) WaitIdle() {
	s.claudeQ.Wait()
	s.renderQ.Wait()
	s.postQ.Wait()
}

// Busy reports whether any render or Claude job is running.
func (s *Service) Busy() bool { return s.renderQ.Busy() || s.claudeQ.Busy() || s.postQ.Busy() }

// CancelAll stops all jobs (app quit).
func (s *Service) CancelAll() {
	s.claudeQ.CancelAll()
	s.renderQ.CancelAll()
	s.postQ.CancelAll()
}

func (s *Service) changed(id int64) {
	s.d.Emit("video:changed", map[string]int64{"id": id})
}

func renderKey(id int64) string { return fmt.Sprintf("render:%d", id) }
func claudeKey(id int64) string { return fmt.Sprintf("claude:%d", id) }

func isBusy(v store.Video) bool {
	return v.Status == store.StatusRendering || v.Status == store.StatusGeneratingScript ||
		v.Status == store.StatusDrawingArtwork
}

func (s *Service) videoDir(v store.Video) string { return s.d.WS.VideoDir(v.Slug) }

// current loads the current script version of a video.
func (s *Service) current(v store.Video) ([]byte, *scriptmodel.Script, scriptmodel.Notes, error) {
	if v.CurrentVersion == 0 {
		return nil, nil, scriptmodel.Notes{}, errors.New("video chưa có script")
	}
	ver, err := s.d.Store.GetVersion(v.ID, v.CurrentVersion)
	if err != nil {
		return nil, nil, scriptmodel.Notes{}, err
	}
	raw, err := os.ReadFile(ver.ScriptPath)
	if err != nil {
		return nil, nil, scriptmodel.Notes{}, err
	}
	sc, err := scriptmodel.Parse(raw)
	if err != nil {
		return raw, nil, scriptmodel.Notes{}, err
	}
	nb, _ := os.ReadFile(ver.NotesPath)
	notes, _ := scriptmodel.ParseNotes(nb)
	return raw, sc, notes, nil
}

var validateSeq atomic.Int64

// validate runs `history_shorts validate` on script bytes (written next to the video's scripts so
// relative sfx paths resolve) and caches the warnings under cacheKey.
func (s *Service) validate(ctx context.Context, dir string, script []byte) (errs, warns []string, err error) {
	// A name per call: a background validate can run while a chat edit validates.
	name := fmt.Sprintf(".validate-%d.json", validateSeq.Add(1))
	tmp := filepath.Join(dir, name)
	if err := workspace.WriteFileAtomic(tmp, script); err != nil {
		return nil, nil, err
	}
	defer os.Remove(tmp)
	res, err := s.d.Runner.Run(ctx, pipeline.ValidateCmd(s.d.Settings(), tmp), nil)
	if err != nil {
		return nil, nil, fmt.Errorf("không chạy được history_shorts validate: %w", err)
	}
	errs, rawWarns := pipeline.ParseValidate(res.Output)
	for _, w := range rawWarns {
		// The app validates without --audio on purpose; that warning is always true and only noise.
		if strings.Contains(w, "no --audio") {
			continue
		}
		warns = append(warns, strings.ReplaceAll(w, name, "script.json"))
	}
	for i, e := range errs {
		errs[i] = strings.ReplaceAll(e, name, "script.json")
	}
	if res.ExitCode != 0 && len(errs) == 0 {
		errs = []string{"validate thoát với mã " + fmt.Sprint(res.ExitCode) + ": " + strings.Join(pipeline.Tail(res.Output, 3), " / ")}
	}
	if len(errs) == 0 {
		if sc, perr := scriptmodel.Parse(script); perr == nil && scriptmodel.HasShots(sc.SchemaVersion) {
			shotErrs, err := s.shotCheck(ctx, tmp)
			if err != nil {
				return nil, nil, err
			}
			for _, e := range shotErrs {
				errs = append(errs, strings.ReplaceAll(e, name, "script.json"))
			}
		}
	}
	return errs, warns, nil
}

// shotCheckLimit bounds one shot check; past it the check is skipped (render still checks).
const shotCheckLimit = 90 * time.Second

// shotCheck finds the moving-character errors of an animated script that `validate` misses and
// render would stop on (pipeline.ShotCheckCmd). It returns no error when the check cannot finish
// in time: render checks again anyway.
func (s *Service) shotCheck(ctx context.Context, script string) ([]string, error) {
	work, err := os.MkdirTemp("", "clip-shotcheck-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	tmpDir := filepath.Join(work, "tmp")
	if err := os.Mkdir(tmpDir, 0o755); err != nil {
		return nil, err
	}
	run, cancel := context.WithTimeout(ctx, shotCheckLimit)
	defer cancel()
	var passed atomic.Bool
	go func() { // the preview's work folder appears once its checks passed: stop the drawing
		tick := time.NewTicker(100 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-run.Done():
				return
			case <-tick.C:
				entries, _ := os.ReadDir(tmpDir)
				for _, e := range entries {
					if pipeline.ShotCheckStarted(e.Name()) {
						passed.Store(true)
						cancel()
						return
					}
				}
			}
		}
	}()
	cmd := pipeline.ShotCheckCmd(s.d.Settings(), script, filepath.Join(work, "out", "check.mp4"), tmpDir)
	res, err := s.d.Runner.Run(run, cmd, nil)
	switch {
	case passed.Load():
		return nil, nil
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case errors.Is(err, runner.ErrCanceled), errors.Is(err, runner.ErrTimeout):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("không chạy được bước kiểm tra cảnh quay: %w", err)
	}
	return pipeline.ShotErrors(res.Output), nil
}

// saveVersion writes script+notes as version N+1 and makes it current.
func (s *Service) saveVersion(v *store.Video, script []byte, notes scriptmodel.Notes, author, summary string, warns []string) error {
	vs, err := s.d.Store.ListVersions(v.ID)
	if err != nil {
		return err
	}
	n := 1
	if len(vs) > 0 {
		n = vs[len(vs)-1].N + 1
	}
	dir := s.videoDir(*v)
	sp, np := workspace.ScriptPath(dir, n), workspace.NotesPath(dir, n)
	if err := workspace.WriteFileAtomic(sp, script); err != nil {
		return err
	}
	nb, _ := jsonIndent(notes)
	if err := workspace.WriteFileAtomic(np, nb); err != nil {
		return err
	}
	if err := s.d.Store.AddVersion(store.Version{VideoID: v.ID, N: n, ScriptPath: sp, NotesPath: np, Author: author, Summary: summary}); err != nil {
		return err
	}
	s.mu.Lock()
	s.warnings[sp] = warns
	s.mu.Unlock()
	v.CurrentVersion = n
	if sc, err := scriptmodel.Parse(script); err == nil && sc.Title != "" {
		v.Title = sc.Title
	}
	return s.d.Store.UpdateVideo(*v)
}

// logJob writes one finished job (render, preview, Claude, artwork) to the app log.
func (s *Service) logJob(videoID int64, kind, state string, secs float64, msg string) {
	args := []any{"video", videoID, "kind", kind, "state", state, "seconds", fmt.Sprintf("%.1f", secs)}
	if msg != "" {
		args = append(args, "error", msg)
	}
	if state == "FAILED" {
		s.d.Log.Error("job", args...)
		return
	}
	s.d.Log.Info("job", args...)
}
