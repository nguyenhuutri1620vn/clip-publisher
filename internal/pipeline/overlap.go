package pipeline

import (
	"regexp"
	"strconv"
	"strings"

	"clip-publisher/internal/scriptmodel"
)

// overlapRe reads make-video-free's cross-slide overlap error (shots/timeline.py, ruling R6).
var overlapRe = regexp.MustCompile(`^ERROR .* › slides\[(\d+)\]\.moves\[(\d+)\]: moves of "([^"]+)" in shot "([^"]+)" overlap on (.+): starts at ([\d.]+)s and ([\d.]+)s$`)

// MoveOverlaps returns the overlapping moves a render stopped on, or nil when it also reported
// any other error. They depend on how long the recorded voices are, so only a render finds them.
func MoveOverlaps(output string) []scriptmodel.MoveOverlap {
	var out []scriptmodel.MoveOverlap
	for _, l := range strings.Split(output, "\n") {
		l = strings.TrimSpace(l)
		if !strings.HasPrefix(l, "ERROR") {
			continue
		}
		m := overlapRe.FindStringSubmatch(l)
		if m == nil {
			return nil
		}
		o := scriptmodel.MoveOverlap{Actor: m[3], Shot: m[4], Props: strings.Split(m[5], ", ")}
		o.Slide, _ = strconv.Atoi(m[1])
		o.Move, _ = strconv.Atoi(m[2])
		o.Earlier, _ = strconv.ParseFloat(m[6], 64)
		o.Later, _ = strconv.ParseFloat(m[7], 64)
		out = append(out, o)
	}
	return out
}
