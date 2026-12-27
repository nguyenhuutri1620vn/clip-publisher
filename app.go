package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"clip-publisher/internal/applog"
	"clip-publisher/internal/config"
	"clip-publisher/internal/media"
	"clip-publisher/internal/notify"
	"clip-publisher/internal/photos"
	"clip-publisher/internal/pipeline"
	"clip-publisher/internal/runner"
	"clip-publisher/internal/scriptmodel"
	"clip-publisher/internal/service"
	"clip-publisher/internal/social"
	"clip-publisher/internal/store"
	"clip-publisher/internal/workspace"
)

// App is bound to the frontend; every method delegates to the service.
type App struct {
	ctx      context.Context
	mu       sync.RWMutex
	settings config.Settings
	defaults config.Settings
	st       *store.Store
	svc      *service.Service
	startErr error
	log      *slog.Logger
}

// NewApp creates the app; log is the app log (nil = discard).
func NewApp(log *slog.Logger) *App {
	if log == nil {
		log = applog.Discard()
	}
	return &App{log: log}
}

func (a *App) getSettings() config.Settings {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.settings
}

// mediaMiddleware serves /media/* (local videos, PNGs, thumbnails) and passes everything else on.
func (a *App) mediaMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/media/") {
			next.ServeHTTP(w, r)
			return
		}
		// Preview of a listed voice sample or music track (the "Nghe thử" buttons).
		if name, ok := strings.CutPrefix(r.URL.Path, "/media/voice/"); ok {
			a.servePreview(w, r, name, config.VoiceSample)
			return
		}
		if name, ok := strings.CutPrefix(r.URL.Path, "/media/music/"); ok {
			a.servePreview(w, r, name, config.MusicFile)
			return
		}
		if a.svc == nil {
			http.NotFound(w, r)
			return
		}
		media.Handler(a.svc).ServeHTTP(w, r)
	})
}

func (a *App) servePreview(w http.ResponseWriter, r *http.Request, name string, resolve func(config.Settings, string) (string, error)) {
	file, err := resolve(a.getSettings(), name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	media.ServeFile(w, r, file)
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	home, _ := os.UserHomeDir()
	a.defaults = config.Defaults(home, exec.LookPath)
	// The database lives at the default workspace so settings can be read before anything else.
	ws, err := workspace.New(a.defaults.Workspace)
	if err != nil {
		a.startErr = err
		return
	}
	st, err := store.Open(filepath.Join(ws.Root, "app.db"))
	if err != nil {
		a.startErr = err
		return
	}
	a.st = st
	s, err := config.Load(st, a.defaults)
	if err != nil {
		a.startErr = err
		return
	}
	s.Workspace = a.defaults.Workspace
	a.settings = s
	a.svc = service.New(service.Deps{
		Store: st, WS: ws, Settings: a.getSettings, Runner: runner.ExecRunner{},
		Emit:    func(name string, data any) { runtime.EventsEmit(ctx, name, data) },
		Notify:  func(title, body string) { _ = notify.Send(title, body) },
		Trash:   notify.MoveToTrash,
		Log:     a.log,
		Secrets: social.Keychain{Service: "clip-publisher"},
	})
	if err := a.svc.Recover(); err != nil {
		a.startErr = err
		a.log.Error("startup", "error", err)
		return
	}
	a.log.Info("startup", "video_repo", s.VideoRepo, "voice_repo", s.VoiceRepo, "ai_provider", s.AIProvider, "claude_model", s.ClaudeModel)
	go func() {
		a.svc.AutoCleanup()
		if _, err := a.svc.Import(); err != nil {
			runtime.LogErrorf(ctx, "import: %v", err)
		}
	}()
}

func (a *App) beforeClose(ctx context.Context) (prevent bool) {
	if a.svc == nil || !a.svc.Busy() {
		return false
	}
	answer, err := runtime.MessageDialog(ctx, runtime.MessageDialogOptions{
		Type: runtime.QuestionDialog, Title: "Đang render",
		Message: "Đang có việc chạy (render hoặc AI). Thoát sẽ huỷ việc đó. Thoát?",
		Buttons: []string{"Thoát", "Ở lại"}, DefaultButton: "Ở lại", CancelButton: "Ở lại",
	})
	if err != nil || answer != "Thoát" {
		return true
	}
	a.svc.CancelAll()
	done := make(chan struct{})
	go func() { a.svc.WaitIdle(); close(done) }()
	select {
	case <-done:
	case <-time.After(8 * time.Second):
	}
	return false
}

func (a *App) shutdown(context.Context) {
	if a.svc != nil {
		a.svc.CancelAll()
	}
	if a.st != nil {
		a.st.Close()
	}
}

func (a *App) ready() error {
	if a.startErr != nil {
		return a.startErr
	}
	if a.svc == nil {
		return errors.New("App chưa khởi động xong")
	}
	return nil
}

// StartupError returns the error that stopped the app from starting ("" if none).
func (a *App) StartupError() string {
	if a.startErr != nil {
		return a.startErr.Error()
	}
	return ""
}

func (a *App) ListVideos() ([]service.VideoSummary, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	return a.svc.List()
}

func (a *App) GetVideo(id int64) (service.VideoDetail, error) {
	if err := a.ready(); err != nil {
		return service.VideoDetail{}, err
	}
	return a.svc.Detail(id)
}

func (a *App) CreateVideo(input, voice, music string) (int64, error) {
	if err := a.ready(); err != nil {
		return 0, err
	}
	return a.svc.CreateFromText(input, voice, music)
}

// CreateVideo3D starts a 3D video (make-video-3d) from free-form text.
func (a *App) CreateVideo3D(input, voice, music string) (int64, error) {
	if err := a.ready(); err != nil {
		return 0, err
	}
	return a.svc.CreateFromText3D(input, voice, music)
}

// PickScriptFolder asks for a folder of .md/.txt scripts and lists them (empty Dir = cancelled).
func (a *App) PickScriptFolder() (service.FolderScan, error) {
	dir, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Chọn thư mục kịch bản (.md, .txt)"})
	if err != nil || dir == "" {
		return service.FolderScan{Files: []service.ScriptFile{}}, err
	}
	return service.ScanScriptFolder(dir)
}

// CreateVideos makes one video per script file (FR-1.3).
func (a *App) CreateVideos(paths []string, voice, music string, autoRender bool) ([]int64, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	return a.svc.CreateFromFiles(paths, voice, music, autoRender)
}

// SetApproved approves a finished video (on) or takes the approval back.
func (a *App) SetApproved(id int64, on bool) error {
	return a.call(func() error { return a.svc.SetApproved(id, on) })
}

// MarkPosted records that the owner posted the video on a platform (link optional).
func (a *App) MarkPosted(id int64, platform, link string) error {
	return a.call(func() error { return a.svc.MarkPosted(id, platform, link) })
}

// UnmarkPosted takes a "posted" mark back.
func (a *App) UnmarkPosted(id int64, platform string) error {
	return a.call(func() error { return a.svc.UnmarkPosted(id, platform) })
}

// OpenUploadPage opens the platform's upload page in the default browser.
func (a *App) OpenUploadPage(platform string) error {
	u, err := service.UploadURL(platform)
	if err != nil {
		return err
	}
	runtime.BrowserOpenURL(a.ctx, u)
	return nil
}

// RevealVideoFile shows the mp4 to upload, selected in Finder, ready to drag into the upload page.
func (a *App) RevealVideoFile(id int64) error {
	return a.call(func() error {
		path, err := a.svc.PostingFile(id)
		if err != nil {
			return err
		}
		return exec.Command("/usr/bin/open", "-R", path).Run()
	})
}

// SocialStatus reports which posting accounts are connected.
func (a *App) SocialStatus() (service.SocialDTO, error) {
	if err := a.ready(); err != nil {
		return service.SocialDTO{}, err
	}
	return a.svc.SocialStatus(), nil
}

// ConnectYouTube opens the Google login in the browser and waits (up to 5 min) for it to finish.
func (a *App) ConnectYouTube(clientID, clientSecret string) (string, error) {
	if err := a.ready(); err != nil {
		return "", err
	}
	return a.svc.ConnectYouTube(a.ctx, clientID, clientSecret, func(u string) error {
		runtime.BrowserOpenURL(a.ctx, u)
		return nil
	})
}

// CancelConnectYouTube stops waiting for the Google login.
func (a *App) CancelConnectYouTube() error {
	return a.call(func() error { a.svc.CancelConnectYouTube(); return nil })
}

func (a *App) DisconnectYouTube() error {
	return a.call(func() error { return a.svc.DisconnectYouTube() })
}

func (a *App) SetYouTubePrivacy(p string) error {
	return a.call(func() error { return a.svc.SetYouTubePrivacy(p) })
}

// FacebookPages lists the Pages a Graph API Explorer user token can post to.
func (a *App) FacebookPages(appID, appSecret, userToken string) ([]service.FBPageDTO, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	return a.svc.FacebookPages(a.ctx, appID, appSecret, userToken)
}

func (a *App) ConnectFacebook(pageID string) error {
	return a.call(func() error { return a.svc.ConnectFacebook(a.ctx, pageID) })
}

func (a *App) DisconnectFacebook() error {
	return a.call(func() error { return a.svc.DisconnectFacebook() })
}

// AutoPost queues the upload of a finished video to YouTube or Facebook.
func (a *App) AutoPost(id int64, platform string) error {
	return a.call(func() error { return a.svc.AutoPost(id, platform) })
}

// CancelAutoPost stops an upload, or dismisses a failed one.
func (a *App) CancelAutoPost(id int64, platform string) error {
	return a.call(func() error { a.svc.CancelAutoPost(id, platform); return nil })
}

// OpenURL opens a link in the default browser (setup guides).
func (a *App) OpenURL(u string) error {
	if !strings.HasPrefix(u, "https://") {
		return errors.New("Link không hợp lệ")
	}
	runtime.BrowserOpenURL(a.ctx, u)
	return nil
}

func (a *App) Chat(id int64, message string) error {
	return a.call(func() error { return a.svc.Chat(id, message) })
}

func (a *App) EditSlideText(id int64, slideID, title, subtitle, narration string) error {
	return a.call(func() error { return a.svc.EditSlideText(id, slideID, title, subtitle, narration) })
}

func (a *App) EditSlideRaw(id int64, slideID, raw string) error {
	return a.call(func() error { return a.svc.EditSlideRaw(id, slideID, raw) })
}

func (a *App) EditShotRaw(id int64, shotID, raw string) error {
	return a.call(func() error { return a.svc.EditShotRaw(id, shotID, raw) })
}

func (a *App) RestoreVersion(id int64, n int) error {
	return a.call(func() error { return a.svc.RestoreVersion(id, n) })
}

// FindPhotos searches Wikimedia Commons for a slide's photo (licences checked in internal/photos).
func (a *App) FindPhotos(id int64, query string) ([]photos.Candidate, error) {
	var out []photos.Candidate
	err := a.call(func() error {
		var e error
		out, e = a.svc.FindPhotos(id, query)
		return e
	})
	return out, err
}

// PickPhoto downloads the chosen photo, cites it and puts it in the slide's scene.
func (a *App) PickPhoto(id int64, slideID string, cand photos.Candidate) error {
	return a.call(func() error { return a.svc.PickPhoto(id, slideID, cand) })
}

// RedrawArtwork has Claude draw one of the video's own artworks again, with optional feedback.
func (a *App) RedrawArtwork(id int64, name, feedback string) error {
	return a.call(func() error { return a.svc.RedrawArtwork(id, name, feedback) })
}

// RemovePhoto takes the photo out of a slide's scene and restores the drawn scene.
func (a *App) RemovePhoto(id int64, slideID string) error {
	return a.call(func() error { return a.svc.RemovePhoto(id, slideID) })
}

// WriteCaption asks Claude for the video's post caption and saves it.
func (a *App) WriteCaption(id int64) (string, error) {
	var out string
	err := a.call(func() error {
		var err error
		out, err = a.svc.WriteCaption(a.ctx, id)
		return err
	})
	return out, err
}

// SaveCaption stores the caption the owner edited.
func (a *App) SaveCaption(id int64, text string) error {
	return a.call(func() error { return a.svc.SaveCaption(id, text) })
}

// SetEpisode changes the video's episode number (and its caption's "Ep N | ").
func (a *App) SetEpisode(id int64, n int) error {
	return a.call(func() error { return a.svc.SetEpisode(id, n) })
}

func (a *App) SetMusic(id int64, music string) error {
	return a.call(func() error { return a.svc.SetMusic(id, music) })
}

// ClearVoice deletes the recorded voice of one slide ("" = every slide) so the next render records it again.
func (a *App) ClearVoice(id int64, slideID string) error {
	return a.call(func() error { return a.svc.ClearVoice(id, slideID) })
}

// EffectOptions lists the effects the video's script may use (read from make-video-free).
func (a *App) EffectOptions(id int64) (pipeline.EffectOptions, error) {
	var out pipeline.EffectOptions
	err := a.call(func() error {
		var e error
		out, e = a.svc.EffectOptions(id)
		return e
	})
	return out, err
}

// EditSlideEffects sets one slide's motion, transition, text fade, tone, particles and sounds.
func (a *App) EditSlideEffects(id int64, slideID string, e scriptmodel.Effects) error {
	return a.call(func() error { return a.svc.EditSlideEffects(id, slideID, e) })
}

// FixSlide applies the one-click fix a warning offers.
func (a *App) FixSlide(id int64, slideID, fix string) error {
	return a.call(func() error { return a.svc.FixSlide(id, slideID, fix) })
}

// ChooseOwnImage asks for a PNG/JPEG file and places it on a slide as a photo (credit required)
// or an illustration. A cancelled dialog does nothing.
func (a *App) ChooseOwnImage(id int64, slideID, kind, credit string) error {
	if kind == "photo" && strings.TrimSpace(credit) == "" {
		return errors.New("Ảnh thật cần ghi nguồn")
	}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   "Chọn ảnh cho cảnh",
		Filters: []runtime.FileFilter{{DisplayName: "Ảnh (PNG, JPEG)", Pattern: "*.png;*.jpg;*.jpeg"}},
	})
	if err != nil {
		return err
	}
	if path == "" {
		return nil
	}
	return a.call(func() error { return a.svc.UseOwnImage(id, slideID, path, kind, credit) })
}

func (a *App) Preview(id int64) error { return a.call(func() error { return a.svc.Preview(id) }) }
func (a *App) Render(id int64) error  { return a.call(func() error { return a.svc.Render(id) }) }
func (a *App) Retry(id int64) error   { return a.call(func() error { return a.svc.Retry(id) }) }
func (a *App) Cancel(id int64) error  { return a.call(func() error { return a.svc.Cancel(id) }) }
func (a *App) Hide(id int64) error    { return a.call(func() error { return a.svc.Hide(id) }) }
func (a *App) Delete(id int64) error  { return a.call(func() error { return a.svc.Delete(id) }) }

func (a *App) ImportExisting() (int, error) {
	if err := a.ready(); err != nil {
		return 0, err
	}
	return a.svc.Import()
}

func (a *App) OpenFolder(id int64) error {
	return a.call(func() error {
		dir, err := a.svc.VideoDir(id)
		if err != nil {
			return err
		}
		return exec.Command("/usr/bin/open", dir).Run()
	})
}

func (a *App) GetSettings() config.Settings { return a.getSettings() }

func (a *App) SaveSettings(s config.Settings) error {
	if err := a.ready(); err != nil {
		return err
	}
	s.Workspace = a.defaults.Workspace // fixed in the MVP (the database lives there)
	if err := config.Save(a.st, s); err != nil {
		return err
	}
	a.mu.Lock()
	a.settings = s
	a.mu.Unlock()
	return nil
}

// CleanupPreview counts the videos and bytes Cleanup(days) would free, deleting nothing.
func (a *App) CleanupPreview(days int) (service.CleanupResult, error) {
	if err := a.ready(); err != nil {
		return service.CleanupResult{}, err
	}
	return a.svc.CleanupPreview(days)
}

// Cleanup permanently removes the regenerable heavy files of videos untouched for days.
func (a *App) Cleanup(days int) (service.CleanupResult, error) {
	if err := a.ready(); err != nil {
		return service.CleanupResult{}, err
	}
	return a.svc.Cleanup(days)
}

func (a *App) ListVoices() ([]string, error) { return config.ListVoices(a.getSettings()) }
func (a *App) ListMusic() ([]string, error)  { return config.ListMusic(a.getSettings()) }

func (a *App) RunDoctor() []pipeline.Check {
	if a.svc == nil {
		return pipeline.Doctor(a.ctx, a.getSettings(), runner.ExecRunner{})
	}
	return a.svc.Doctor(a.ctx)
}

// SetAIKey saves the API key of a model provider in the Keychain ("" removes it).
func (a *App) SetAIKey(provider, key string) error {
	return a.call(func() error { return a.svc.SetAIKey(provider, key) })
}

// HasAIKey tells whether a provider's API key is saved.
func (a *App) HasAIKey(provider string) (bool, error) {
	if err := a.ready(); err != nil {
		return false, err
	}
	return a.svc.HasAIKey(provider)
}

// ListAIModels connects with the settings on screen and lists the provider's models.
func (a *App) ListAIModels(s config.Settings) ([]string, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	return a.svc.AIModels(a.ctx, s)
}

func (a *App) call(fn func() error) error {
	if err := a.ready(); err != nil {
		return err
	}
	return fn()
}
