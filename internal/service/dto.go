package service

import (
	"time"

	"clip-publisher/internal/photos"
	"clip-publisher/internal/pipeline"
	"clip-publisher/internal/scriptmodel"
	"clip-publisher/internal/workspace"
)

// ProgressDTO is the live state of a running job, sent as "job:progress".
type ProgressDTO struct {
	pipeline.Progress
	VideoID    int64     `json:"videoId"`
	Kind       string    `json:"kind"` // "script" | "chat" | "render"
	VoiceTotal int       `json:"voiceTotal"`
	QueuePos   int       `json:"queuePos"`
	StartedAt  time.Time `json:"-"`
	ElapsedSec float64   `json:"elapsedSec"`
	EtaSec     float64   `json:"etaSec"`
}

func (p ProgressDTO) withTimes() ProgressDTO {
	if !p.StartedAt.IsZero() {
		p.ElapsedSec = time.Since(p.StartedAt).Seconds()
	}
	if p.Kind == "render" {
		left := p.VoiceTotal - p.VoiceDone
		if left < 0 {
			left = 0
		}
		p.EtaSec = float64(left*voiceETA + renderETA)
		if p.Step == pipeline.StepRender || p.Step == pipeline.StepAudio {
			p.EtaSec = renderETA
			if p.RenderTotal > 0 { // the renderer reports its own pace
				p.EtaSec = max(0, p.LeftSec)
			}
		}
	}
	return p
}

// VideoSummary is one row of the library.
type VideoSummary struct {
	ID           int64    `json:"id"`
	Title        string   `json:"title"`
	Status       string   `json:"status"`
	StatusDetail string   `json:"statusDetail"`
	Origin       string   `json:"origin"`
	Editable     bool     `json:"editable"`
	Duration     float64  `json:"duration"`
	UpdatedAt    string   `json:"updatedAt"`
	ThumbURL     string   `json:"thumbUrl"`
	QueuePos     int      `json:"queuePos"` // -1 = not queued, 0 = running, n = waiting
	Location     string   `json:"location"` // folder that "Xoá" moves to the Trash ("" = nothing on disk)
	Cleaned      bool     `json:"cleaned"`  // heavy files cleaned up; render again to get the video back
	Approved     bool     `json:"approved"` // the owner approved the finished video (FR-4.5)
	Posted       []string `json:"posted"`   // platform keys it was posted on (FR-5.6)
}

// SlideDTO is one slide card.
type SlideDTO struct {
	ID           string              `json:"id"`
	Title        string              `json:"title"`
	Subtitle     string              `json:"subtitle"`
	Narration    string              `json:"narration"`
	SceneSummary string              `json:"sceneSummary"`
	Note         string              `json:"note"`
	TimeHint     string              `json:"timeHint"`
	Claim        bool                `json:"claim"`
	NeedsCheck   bool                `json:"needsCheck"`
	EstSeconds   float64             `json:"estSeconds"`
	PreviewURL   string              `json:"previewUrl"`
	PreviewShot  string              `json:"previewShot"` // set when PreviewURL is a 2.6 shot contact sheet
	Link         *scriptmodel.Link   `json:"link"`        // how the scene leads into the next one (linked 3D films), nil when it does not
	LinkURL      string              `json:"linkUrl"`     // preview of that passage
	StartSec     float64             `json:"startSec"`
	RawJSON      string              `json:"rawJson"`
	Shot         string              `json:"shot"`     // top-level shot id (schema 2.6+), "" when the slide has none
	PhotoURL     string              `json:"photoUrl"` // the photo shown in the slide's scene, "" when none
	PhotoQueries []string            `json:"photoQueries"`
	Photos       []photos.Ref        `json:"photos"`
	Effects      scriptmodel.Effects `json:"effects"`
	HasVoice     bool                `json:"hasVoice"` // a recorded voice exists (Xoá giọng đọc can delete it)
	Artwork      []ArtworkDTO        `json:"artwork"`
}

// ShotDTO is one top-level shot (schema 2.6+) and its JSON.
type ShotDTO struct {
	ID      string `json:"id"`
	RawJSON string `json:"rawJson"`
}

// ArtworkDTO is one of the video's own drawings shown on a slide card.
type ArtworkDTO struct {
	Name       string `json:"name"`
	Title      string `json:"title"`
	PreviewURL string `json:"previewUrl"`
	Failed     bool   `json:"failed"`
	Reason     string `json:"reason"`
}

// VersionDTO is one script version.
type VersionDTO struct {
	N         int    `json:"n"`
	Author    string `json:"author"`
	Summary   string `json:"summary"`
	CreatedAt string `json:"createdAt"`
}

// RenderDTO is one render or preview.
type RenderDTO struct {
	ID        int64    `json:"id"`
	Version   int      `json:"version"`
	Kind      string   `json:"kind"`
	State     string   `json:"state"`
	URL       string   `json:"url"`
	Error     string   `json:"error"`
	Seconds   float64  `json:"seconds"`
	StartedAt string   `json:"startedAt"`
	Missing   bool     `json:"missing"` // finished, but its mp4 is gone (cleaned up)
	Checks    []string `json:"checks"`  // what the posting check (ffprobe) found; empty = fine
}

// SourceDTO is one citation.
type SourceDTO struct {
	Text       string `json:"text"`
	NeedsCheck bool   `json:"needsCheck"`
}

// VideoDetail is everything the video panel shows.
type VideoDetail struct {
	Video          VideoSummary              `json:"video"`
	Voice          string                    `json:"voice"`
	Music          string                    `json:"music"`
	CurrentVersion int                       `json:"currentVersion"`
	Versions       []VersionDTO              `json:"versions"`
	Slides         []SlideDTO                `json:"slides"`
	Shots          []ShotDTO                 `json:"shots"`
	Sources        []SourceDTO               `json:"sources"`
	Warnings       []scriptmodel.Warning     `json:"warnings"`
	Changes        []scriptmodel.SlideChange `json:"changes"`
	Renders        []RenderDTO               `json:"renders"`
	Chat           []workspace.ChatMessage   `json:"chat"`
	LogTail        []string                  `json:"logTail"`
	Progress       *ProgressDTO              `json:"progress"`
	// MusicOnly: since the last render only the music (or its volume) changed, so Render mixes
	// the audio again in seconds instead of rendering.
	MusicOnly bool `json:"musicOnly"`
	// Caption is the saved post caption ("" = none yet); CaptionMax and CaptionTags are its rules.
	Caption     string    `json:"caption"`
	Episode     int       `json:"episode"` // 0 = none yet (given on the first caption)
	Posts       []PostDTO `json:"posts"`   // the posting pack, one entry per platform
	CaptionMax  int       `json:"captionMax"`
	CaptionTags []string  `json:"captionTags"`
	// Engine is the renderer of the current version: "2d" (make-video-free) or "3d" (make-video-3d).
	Engine string `json:"engine"`
}
