package service

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"time"

	"clip-publisher/internal/pipeline"
	"clip-publisher/internal/scriptgen"
	"clip-publisher/internal/scriptmodel"
	"clip-publisher/internal/store"
	"clip-publisher/internal/workspace"
)

func jsonIndent(v any) ([]byte, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	return append(b, '\n'), err
}

// titleHint picks a folder name from the owner's text: the first "Chữ trên hình:" value, else the
// first non-empty line.
func titleHint(input string) string {
	first := ""
	for _, l := range strings.Split(input, "\n") {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		if first == "" {
			first = l
		}
		if i := strings.Index(l, "Chữ trên hình:"); i >= 0 {
			if v := strings.TrimSpace(l[i+len("Chữ trên hình:"):]); v != "" {
				return v
			}
		}
	}
	return first
}

// CreateFromText starts a new video from free-form text (PRD F3.1).
func (s *Service) CreateFromText(input, voice, music string) (int64, error) {
	return s.createFromText(input, voice, music, false, false)
}

// CreateFromText3D is CreateFromText for a 3D video: Claude writes a make-video-3d script
// (a linked film, "3d-2.0", when the installed make-video-3d knows it) and every later step (preview, render, remix) runs make-video-3d.
func (s *Service) CreateFromText3D(input, voice, music string) (int64, error) {
	return s.createFromText(input, voice, music, false, true)
}

func (s *Service) createFromText(input, voice, music string, autoRender, engine3D bool) (int64, error) {
	if strings.TrimSpace(input) == "" {
		return 0, errors.New("Hãy dán kịch bản trước")
	}
	set := s.d.Settings()
	if voice == "" {
		voice = set.DefaultVoice
	}
	slug, dir, err := s.d.WS.NewVideoDir(titleHint(input))
	if err != nil {
		return 0, err
	}
	if err := workspace.WriteFileAtomic(workspace.InputPath(dir), []byte(input)); err != nil {
		return 0, err
	}
	v := store.Video{Slug: slug, Title: titleHint(input), Origin: "app", Status: store.StatusGeneratingScript,
		VoiceProfile: voice, Music: music, Editable: true}
	if err := s.d.Store.CreateVideo(&v); err != nil {
		return 0, err
	}
	if autoRender {
		if err := s.d.Store.SetAutoRender(v.ID, true); err != nil {
			return 0, err
		}
	}
	s.runClaude(v.ID, "script", scriptgen.Request{Input: input, Engine3D: engine3D}, store.StatusFailed)
	s.changed(v.ID)
	return v.ID, nil
}

func (s *Service) generator(engine3D, linked bool) (*scriptgen.Generator, error) {
	set := s.d.Settings()
	if engine3D {
		contract, err := scriptgen.LoadContract3D(set.Video3DRepo, linked)
		if err != nil {
			return nil, err
		}
		examples, err := scriptgen.LoadExamples3D(set.Video3DRepo, linked)
		if err != nil {
			return nil, err
		}
		return &scriptgen.Generator{Runner: s.d.Runner, Settings: set, AI: s.ai(), Contract: contract, Examples: examples,
			Timeout: s.aiTimeout(), MaxRepairs: maxRepairs}, nil
	}
	contract, err := scriptgen.LoadContract(set.VideoRepo)
	if err != nil {
		return nil, err
	}
	examples, err := scriptgen.LoadExamples(set.VideoRepo)
	if err != nil {
		return nil, err
	}
	catalog, _ := scriptgen.LoadArtworkCatalog(set.VideoRepo) // no library: no catalog, nothing to draw from
	limit := set.MaxNewArtwork
	if limit > 0 && catalog != "" && !pipeline.ArtworkDirSupported(context.Background(), set, s.d.Runner) {
		limit = 0 // make-video-free cannot load a video's own drawings yet: catalog only
	}
	return &scriptgen.Generator{Runner: s.d.Runner, Settings: set, AI: s.ai(), Contract: contract, Examples: examples,
		Timeout: s.aiTimeout(), MaxRepairs: maxRepairs, Catalog: catalog, ArtworkLimit: limit}, nil
}

var stepLabel = map[string]string{"script": "Tạo script", "chat": "Sửa bằng AI", "artwork": "Vẽ lại hình"}

// runClaude queues a Claude job; onCancel is the status the video returns to when canceled.
func (s *Service) runClaude(videoID int64, kind string, req scriptgen.Request, onCancel store.Status) {
	job := store.Job{VideoID: videoID, Kind: kind, State: "QUEUED"}
	_ = s.d.Store.AddJob(&job)
	s.claudeQ.Enqueue(claudeKey(videoID), func(ctx context.Context) error {
		defer s.awake.hold()()
		_ = s.d.Store.SetJobState(job.ID, "RUNNING", "")
		s.setProgress(videoID, &ProgressDTO{VideoID: videoID, Kind: kind, StartedAt: time.Now()})
		defer s.clearProgress(videoID)
		start := time.Now()
		err := s.claudeJob(ctx, videoID, kind, req, s.recordPID(job.ID))
		defer func() {
			state, msg := "DONE", ""
			switch {
			case ctx.Err() != nil:
				state = "CANCELED"
			case err != nil:
				state, msg = "FAILED", err.Error()
			}
			s.logJob(videoID, kind, state, time.Since(start).Seconds(), msg)
		}()
		switch {
		case ctx.Err() != nil:
			_ = s.d.Store.SetJobState(job.ID, "CANCELED", "")
			_ = s.d.Store.SetStatus(videoID, onCancel, "Đã huỷ: "+stepLabel[kind])
		case err != nil && kind == "chat":
			// A failed edit never takes over a working video: keep the current version and say why in the chat.
			_ = s.d.Store.SetJobState(job.ID, "FAILED", err.Error())
			_ = s.d.Store.SetStatus(videoID, onCancel, "")
			if v, gerr := s.d.Store.GetVideo(videoID); gerr == nil {
				_ = workspace.AppendChat(s.videoDir(v), workspace.ChatMessage{Role: "assistant",
					Text: "Không sửa được: " + err.Error(), At: time.Now()})
			}
		case err != nil:
			_ = s.d.Store.SetJobState(job.ID, "FAILED", err.Error())
			_ = s.d.Store.SetStatus(videoID, store.StatusFailed, stepLabel[kind]+": "+err.Error())
		default:
			_ = s.d.Store.SetJobState(job.ID, "DONE", "")
		}
		s.changed(videoID)
		if err == nil && ctx.Err() == nil && kind == "script" {
			s.autoRenderAfterScript(videoID)
		}
		return err
	})
}

func (s *Service) claudeJob(ctx context.Context, videoID int64, kind string, req scriptgen.Request, onStart func(int)) error {
	v, err := s.d.Store.GetVideo(videoID)
	if err != nil {
		return err
	}
	if req.Current != nil && pipeline.EngineOf(req.Current) == pipeline.Engine3D {
		req.Engine3D = true // chat edits keep the engine of the current version
	}
	if req.Engine3D {
		if req.Linked = scriptgen.HasLinked(s.d.Settings().Video3DRepo); req.Current != nil {
			req.Linked = pipeline.IsLinked(req.Current)
		}
	}
	gen, err := s.generator(req.Engine3D, req.Linked)
	if err != nil {
		return err
	}
	gen.OnStart = onStart
	dir := s.videoDir(v)
	if !req.Engine3D { // 3D scripts have no artwork layers
		s.prepareArtwork(gen, &req, v, dir, onStart)
	}
	var warns []string
	out, err := gen.Generate(ctx, req, func(ctx context.Context, script []byte) ([]string, error) {
		errs, w, err := s.validate(ctx, dir, script)
		warns = w
		return errs, err
	})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	unlock := s.lockVideo(videoID)
	defer unlock()
	fresh, gerr := s.d.Store.GetVideo(videoID) // re-read under the lock
	if gerr != nil {
		return gerr
	}
	v = fresh
	var inv *scriptgen.InvalidScriptError
	if errors.As(err, &inv) && inv.Last != nil && kind == "chat" {
		return errors.New(inv.Error() + ":\n" + strings.Join(inv.Errors, "\n"))
	}
	if errors.As(err, &inv) && inv.Last != nil {
		// Keep Claude's last attempt so the owner can fix it by hand (PRD F3.6).
		if serr := s.saveVersion(&v, inv.Last.Script, inv.Last.Notes, "claude", inv.Last.Summary, warns); serr != nil {
			return serr
		}
		return errors.New(inv.Error() + ":\n" + strings.Join(inv.Errors, "\n"))
	}
	if err != nil {
		return err
	}
	if out.Notes.Slides == nil {
		out.Notes.Slides = map[string]scriptmodel.SlideNote{}
	}
	if err := s.saveVersion(&v, out.Script, out.Notes, "claude", out.Summary, warns); err != nil {
		return err
	}
	if kind == "chat" && out.Summary != "" {
		_ = workspace.AppendChat(dir, workspace.ChatMessage{Role: "assistant", Text: out.Summary, At: time.Now()})
	}
	return s.d.Store.SetStatus(videoID, store.StatusScriptReview, "")
}

// lastUserMessage returns the newest owner message of a video's chat.
func lastUserMessage(dir string) string {
	msgs, _ := workspace.ReadChat(dir)
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == "user" {
			return msgs[i].Text
		}
	}
	return ""
}

func readInput(dir string) string {
	b, _ := os.ReadFile(workspace.InputPath(dir))
	return string(b)
}

func scriptgenRequestNew(input string) scriptgen.Request { return scriptgen.Request{Input: input} }

func scriptgenRequestEdit(raw []byte, notes scriptmodel.Notes, chat []workspace.ChatMessage, msg string) scriptgen.Request {
	return scriptgen.Request{Current: raw, Notes: &notes, Chat: chat, Instruction: msg}
}
