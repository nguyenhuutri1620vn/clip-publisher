package pipeline

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"clip-publisher/internal/config"
	"clip-publisher/internal/runner"
)

// Check is the result of probing one external tool.
type Check struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

const claudeCheckName = "Claude Code CLI"

// Doctor probes every tool the app needs (PRD F1.3).
func Doctor(ctx context.Context, s config.Settings, r runner.Runner) []Check {
	e := env(s)
	probes := []struct {
		name string
		cmd  runner.Cmd
	}{
		{"make-video-free (history-shorts)", runner.Cmd{Name: s.VideoPython, Args: []string{"-m", "history_shorts", "--version"}, Dir: s.VideoRepo, Env: e}},
		{"make-voice-free", runner.Cmd{Name: s.VoiceBin, Args: []string{"--help"}, Env: e}},
		{claudeCheckName, runner.Cmd{Name: s.ClaudeBin, Args: []string{"--version"}, Env: e}},
		{"FFmpeg", runner.Cmd{Name: "ffmpeg", Args: []string{"-version"}, Env: e}},
		{"make-video-3d (video 3D)", runner.Cmd{Name: s.Video3DPython, Args: []string{"-m", "scene3d", "--version"}, Dir: s.Video3DRepo, Env: e}},
	}
	out := make([]Check, 0, len(probes))
	for _, p := range probes {
		if p.name == claudeCheckName && !s.UsesClaude() {
			continue // another model writes: service.Doctor asks that one
		}
		p.cmd.Timeout = 10 * time.Second
		if p.cmd.Name == "ffmpeg" {
			p.cmd.Name = LookIn(e, "ffmpeg")
		}
		res, err := r.Run(ctx, p.cmd, nil)
		c := Check{Name: p.name}
		switch {
		case err != nil:
			c.Detail = fmt.Sprintf("Không chạy được: %v", err)
		case res.ExitCode != 0:
			c.Detail = fmt.Sprintf("Không chạy được: thoát với mã %d — %s", res.ExitCode, firstLine(res.Output))
		default:
			c.OK, c.Detail = true, firstLine(res.Output)
		}
		out = append(out, c)
	}
	out = append(out, artworkDirCheck(ctx, s, r))
	if _, err := os.Stat(filepath.Join(s.Video3DRepo, "blender", "film.py")); err == nil {
		out = append(out, blenderCheck(ctx, r, e))
	}
	return out
}

const blenderName = "Blender (video 3D liên cảnh)"

// BlenderApp is where make-video-3d looks for Blender first.
const BlenderApp = "/Applications/Blender.app/Contents/MacOS/Blender"

// blenderCheck probes the program that draws linked 3D films.
func blenderCheck(ctx context.Context, r runner.Runner, e []string) Check {
	c := Check{Name: blenderName}
	res, err := r.Run(ctx, runner.Cmd{Name: BlenderApp, Args: []string{"--version"}, Env: e, Timeout: 20 * time.Second}, nil)
	if err != nil || res.ExitCode != 0 {
		c.Detail = "Chưa có Blender: tải bản miễn phí ở blender.org rồi kéo vào thư mục Applications"
		return c
	}
	c.OK, c.Detail = true, firstLine(res.Output)
	return c
}

const artworkDirName = "Vẽ hình mới (artwork --dir)"

// artworkDirCheck tells whether make-video-free knows per-video artwork folders (M14).
func artworkDirCheck(ctx context.Context, s config.Settings, r runner.Runner) Check {
	cmd := hs(s, "artwork", "check", "--help")
	cmd.Timeout = 10 * time.Second
	res, err := r.Run(ctx, cmd, nil)
	c := Check{Name: artworkDirName}
	switch {
	case err != nil:
		c.Detail = fmt.Sprintf("Không chạy được: %v", err)
	case res.ExitCode != 0 || !strings.Contains(res.Output, "--dir"):
		c.Detail = "make-video-free chưa hỗ trợ hình riêng cho từng video (cần gộp M14 vào develop)"
	default:
		c.OK, c.Detail = true, "Có hỗ trợ thư mục hình riêng của video"
	}
	return c
}

func firstLine(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return ""
}

// ArtworkDirSupported reports whether make-video-free can check and render a video's own
// artwork folder (M14). Without it the app must not ask Claude for new drawings.
func ArtworkDirSupported(ctx context.Context, s config.Settings, r runner.Runner) bool {
	return artworkDirCheck(ctx, s, r).OK
}
