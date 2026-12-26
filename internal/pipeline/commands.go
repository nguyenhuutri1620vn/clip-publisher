// Package pipeline builds the commands that run make-video-free / make-voice-free and reads what
// they print and write.
package pipeline

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"clip-publisher/internal/config"
	"clip-publisher/internal/runner"
)

func env(s config.Settings) []string {
	return runner.ChildEnv(os.Environ(), filepath.Dir(s.ClaudeBin))
}

func hs(s config.Settings, args ...string) runner.Cmd {
	return engineCmd(s, Engine2D, args...)
}

// engineCmd runs `python -m <module> args…` of an engine's renderer, in its repo.
func engineCmd(s config.Settings, e Engine, args ...string) runner.Cmd {
	python, repo, module := tool(s, e)
	return runner.Cmd{
		Name: python,
		Args: append([]string{"-m", module}, args...),
		Dir:  repo,
		Env:  env(s),
	}
}

// ValidateCmd checks a script.json with its engine (history-shorts, or scene3d for "3d-…").
func ValidateCmd(s config.Settings, script string) runner.Cmd {
	return engineCmd(s, EngineOfFile(script), "validate", "--script", script)
}

// PreviewCmd draws the preview images (no voice, no FFmpeg) next to outMP4: one PNG per slide in
// <dir>/slides/NN.png for a 2.0–2.5 script, or one contact sheet per animated shot in
// <dir>/shots/<shot id>.png for a 2.6 script (no slide PNGs then).
func PreviewCmd(s config.Settings, script, outMP4 string) runner.Cmd {
	return engineCmd(s, EngineOfFile(script), "render", "--script", script, "--out", outMP4, "--preview")
}

// ShotCheckCmd is PreviewCmd with its temporary files under tmpDir. `validate` does not check an
// animated (2.6) script's timeline: moving characters reaching another head, a title or the seal
// are only found by render, before it draws anything. The app runs this preview for that check and
// stops it once the preview's work folder appears in tmpDir (ShotCheckStarted): the check passed
// and only the slow drawing is left.
func ShotCheckCmd(s config.Settings, script, outMP4, tmpDir string) runner.Cmd {
	c := PreviewCmd(s, script, outMP4)
	c.Env = append(c.Env, "TMPDIR="+tmpDir)
	return c
}

// ShotCheckStarted reports whether name is the work folder render --preview makes after its
// timeline check passed (history_shorts TEMP_PREFIX + "preview-").
func ShotCheckStarted(name string) bool {
	return strings.HasPrefix(name, "history-shorts-preview-")
}

// ShotErrors keeps the timeline errors of a preview's output that do not depend on slide timing:
// the moving-character rules (FR-48). Without recorded voices the app's preview uses estimated
// durations, so camera-overlap errors there would be false alarms; they are left to render.
func ShotErrors(output string) []string {
	errs, _ := ParseValidate(output)
	var out []string
	for _, e := range errs {
		moving := strings.Contains(e, `character actor "`) &&
			(strings.Contains(e, "reaches the head of") || strings.Contains(e, "overlaps the") ||
				strings.Contains(e, "stands in"))
		if moving || strings.Contains(e, "has its head cut off") {
			out = append(out, e)
		}
	}
	return out
}

// ArtworkCheckCmd checks one artwork file in dir (make-video-free M14 `--dir`).
func ArtworkCheckCmd(s config.Settings, dir, name string) runner.Cmd {
	return hs(s, "artwork", "check", "--dir", dir, "--name", name)
}

// ArtworkPreviewCmd draws one artwork file in dir to a one-phase PNG.
func ArtworkPreviewCmd(s config.Settings, dir, name, out string) runner.Cmd {
	return hs(s, "artwork", "preview", "--dir", dir, "--name", name, "--out", out, "--phases", "1")
}

// ParseArtworkCheck reads `artwork check --name name` output: ok iff it printed "<name>: ok" and
// no ERROR line; errs are the ERROR lines without the prefix.
func ParseArtworkCheck(output, name string) (ok bool, errs []string) {
	for _, l := range strings.Split(output, "\n") {
		l = strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(l, "ERROR"):
			errs = append(errs, strings.TrimSpace(strings.TrimPrefix(l, "ERROR")))
		case l == name+": ok":
			ok = true
		}
	}
	return ok && len(errs) == 0, errs
}

// RenderCmd runs the one-command pipeline tools/make_video.py (voice + video) of the script's
// engine; both engines take the same flags.
func RenderCmd(s config.Settings, script, workDir, outMP4, voiceProfile, music string) runner.Cmd {
	args := []string{"tools/make_video.py", "--script", script, "--work", workDir, "--out", outMP4}
	if m := config.MusicPath(s, music); m != "" {
		args = append(args, "--music", m, "--music-volume", strconv.FormatFloat(s.MusicVolume, 'f', 2, 64))
	}
	args = append(args, "--voice-cmd", VoiceCmdTemplate(s.VoiceBin, voiceProfile))
	python, repo, _ := tool(s, EngineOfFile(script))
	return runner.Cmd{Name: python, Args: args, Dir: repo, Env: env(s)}
}

// RemixCmd puts a new audio mix (music, music volume) on the finished render fromMP4 and writes
// outMP4 (make-video-free `remix`): the picture is copied, nothing is rendered again. The voices
// are the ones make_video.py recorded in workDir.
func RemixCmd(s config.Settings, script, workDir, fromMP4, outMP4, music string) runner.Cmd {
	python, repo, module := tool(s, EngineOfFile(script))
	args := []string{"-m", module, "remix", "--script", script, "--video", fromMP4, "--out", outMP4}
	if manifest := filepath.Join(workDir, "audio_manifest.json"); fileExists(manifest) {
		args = append(args, "--audio", manifest)
	}
	if m := config.MusicPath(s, music); m != "" {
		args = append(args, "--music", m, "--music-volume", strconv.FormatFloat(s.MusicVolume, 'f', 2, 64))
	}
	return runner.Cmd{Name: python, Args: args, Dir: repo, Env: env(s)}
}

// RemixSupported reports whether the renderer of script has the `remix` command (make-video-3d
// always has it; make-video-free gained it later).
func RemixSupported(ctx context.Context, s config.Settings, r runner.Runner, script string) bool {
	if EngineOfFile(script) == Engine3D {
		return true
	}
	c := hs(s, "remix", "--help")
	c.Timeout = 10 * time.Second
	res, err := r.Run(ctx, c, nil)
	return err == nil && res.ExitCode == 0 && strings.Contains(res.Output, "--video")
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

var safeArg = regexp.MustCompile(`^[A-Za-z0-9_./-]+$`)

func shellQuote(s string) string {
	if safeArg.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// VoiceCmdTemplate is the --voice-cmd value; make_video.py shlex-splits it, so paths are quoted.
func VoiceCmdTemplate(voiceBin, profilePath string) string {
	return shellQuote(voiceBin) + " voice {text} {wav} --voice " + shellQuote(profilePath) + " --allow-noncommercial"
}

// ParseValidate splits `history_shorts validate` output into errors and warnings
// (the "WARN " prefix is removed from warnings).
func ParseValidate(output string) (errs, warns []string) {
	for _, l := range strings.Split(output, "\n") {
		l = strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(l, "WARN "):
			warns = append(warns, strings.TrimPrefix(l, "WARN "))
		case strings.HasPrefix(l, "ERROR"), strings.Contains(l, "›"):
			errs = append(errs, l)
		}
	}
	return errs, warns
}

// Tail returns the last n non-empty lines of text.
func Tail(text string, n int) []string {
	lines := []string{}
	for _, l := range strings.Split(text, "\n") {
		if strings.TrimSpace(l) != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}
