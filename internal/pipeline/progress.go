package pipeline

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"clip-publisher/internal/scriptmodel"
)

// Step is one stage of tools/make_video.py.
type Step string

const (
	StepValidate Step = "validate"
	StepExport   Step = "export"
	StepVoice    Step = "voice"
	StepAudio    Step = "audio"
	StepRender   Step = "render"
)

// Progress follows make_video.py (either engine) through the "$ <command>" lines it prints before each step.
type Progress struct {
	Step      Step   `json:"step"`
	VoiceDone int    `json:"voiceDone"`
	VoiceID   string `json:"voiceId"`
	// What the render step is doing ("figures", "frames" or "slides") and how far it is. Only
	// make-video-3d tells; RenderTotal is 0 otherwise.
	RenderPart  string `json:"renderPart"`
	RenderDone  int    `json:"renderDone"`
	RenderTotal int    `json:"renderTotal"`
	// LeftSec is the renderer's own guess of the seconds left, -1 when it gives none.
	LeftSec float64 `json:"leftSec"`
}

// renderLines are the lines make-video-3d prints while it renders.
var renderLines = []struct {
	part string
	re   *regexp.Regexp
}{
	{"figures", regexp.MustCompile(`^sculpted figure (\d+)/(\d+)`)},
	{"frames", regexp.MustCompile(`^frame (\d+)/(\d+)(?: \((\d+) min left\))?`)},
	{"slides", regexp.MustCompile(`^rendered slide (\d+)/(\d+)`)},
}

func (p *Progress) feedRender(line string) bool {
	for _, l := range renderLines {
		m := l.re.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if l.part == "slides" && p.RenderPart == "frames" {
			return false // frames say it more finely
		}
		p.RenderPart, p.LeftSec = l.part, -1
		p.RenderDone, _ = strconv.Atoi(m[1])
		p.RenderTotal, _ = strconv.Atoi(m[2])
		if len(m) > 3 && m[3] != "" {
			n, _ := strconv.Atoi(m[3])
			p.LeftSec = float64(n * 60)
		}
		return true
	}
	return false
}

// Feed reads one output line; it returns true when the progress changed.
func (p *Progress) Feed(line string) bool {
	if !strings.HasPrefix(line, "$ ") {
		return p.feedRender(line)
	}
	p.RenderPart, p.RenderDone, p.RenderTotal, p.LeftSec = "", 0, 0, -1
	switch {
	case strings.Contains(line, "history_shorts validate"), strings.Contains(line, "scene3d validate"):
		p.Step = StepValidate
	case strings.Contains(line, "export-narration"):
		p.Step = StepExport
	case strings.Contains(line, "audio-manifest"):
		p.Step = StepAudio
	case strings.Contains(line, "history_shorts render"), strings.Contains(line, "scene3d render"):
		p.Step = StepRender
	default:
		p.Step = StepVoice
		p.VoiceDone++
		p.VoiceID = ""
		for _, f := range strings.Fields(line) {
			f = strings.Trim(f, `'"`)
			if strings.HasSuffix(f, ".txt") {
				p.VoiceID = strings.TrimSuffix(filepath.Base(f), ".txt")
				break
			}
		}
	}
	return true
}

// PendingVoices counts narrated slides whose voice tools/make_video.py will (re)record in
// voiceDir. It follows that script: export-narration rewrites <id>.txt only when its bytes
// change, and a voice is pending when it is missing or older than its .txt.
func PendingVoices(voiceDir string, s *scriptmodel.Script) int {
	n := 0
	for _, sl := range s.Slides {
		if strings.TrimSpace(sl.Narration) == "" {
			continue
		}
		txtPath := filepath.Join(voiceDir, sl.ID+".txt")
		txt, err := os.ReadFile(txtPath)
		if err != nil || string(txt) != NarrationFile(sl.Narration) {
			n++ // export-narration writes it now, newer than any voice
			continue
		}
		st, err := os.Stat(txtPath)
		voice, ok := voiceModTime(voiceDir, sl.ID)
		if err != nil || !ok || voice.Before(st.ModTime()) {
			n++
		}
	}
	return n
}

// NarrationFile is the .txt export-narration writes (history_shorts/narration.py file_bytes):
// LF line endings, no trailing spaces or tabs per line, no leading or trailing blank lines, one
// final LF. Unicode NFC is not applied; script text from JSON is already NFC in practice.
func NarrationFile(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t")
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n") + "\n"
}

// voiceModTime is the mtime of the voice make_video.py checks: the first of <id>.wav, <id>.flac.
func voiceModTime(dir, id string) (time.Time, bool) {
	for _, ext := range []string{".wav", ".flac"} {
		if st, err := os.Stat(filepath.Join(dir, id+ext)); err == nil && st.Mode().IsRegular() {
			return st.ModTime(), true
		}
	}
	return time.Time{}, false
}

// HasVoice reports whether a recorded voice (wav or flac) exists for slide id in dir.
func HasVoice(dir, id string) bool {
	_, ok := voiceModTime(dir, id)
	return ok
}
