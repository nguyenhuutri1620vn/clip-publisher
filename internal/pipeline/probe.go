package pipeline

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"clip-publisher/internal/config"
	"clip-publisher/internal/runner"
)

// Limits the finished video is checked against before it is posted (raw requirement FR-2.7):
// what TikTok, YouTube Shorts and Facebook Reels all accept.
const (
	minWidth       = 720
	minHeight      = 1280
	maxSeconds     = 90.0
	minSeconds     = 3.0
	maxBytes       = 250 << 20
	wantVideoCodec = "h264"
)

// ProbeCmd asks ffprobe for the streams and container of mp4, as JSON.
func ProbeCmd(s config.Settings, mp4 string) runner.Cmd {
	e := env(s)
	return runner.Cmd{
		Name: LookIn(e, "ffprobe"),
		Args: []string{"-v", "error", "-show_entries",
			"stream=codec_type,codec_name,width,height:format=duration,size", "-of", "json", mp4},
		Env:     e,
		Timeout: 30 * time.Second,
	}
}

type probeOut struct {
	Streams []struct {
		CodecType string `json:"codec_type"`
		CodecName string `json:"codec_name"`
		Width     int    `json:"width"`
		Height    int    `json:"height"`
	} `json:"streams"`
	Format struct {
		Duration string `json:"duration"`
		Size     string `json:"size"`
	} `json:"format"`
}

// CheckVideo reads ProbeCmd output and returns what would stop the video being posted, in
// Vietnamese; none means it is fine. An unreadable output is an error.
func CheckVideo(probeJSON string) ([]string, error) {
	var p probeOut
	if err := json.Unmarshal([]byte(probeJSON), &p); err != nil {
		return nil, fmt.Errorf("không đọc được kết quả ffprobe: %w", err)
	}
	var out []string
	videoSeen, audioSeen := false, false
	for _, st := range p.Streams {
		switch st.CodecType {
		case "audio":
			audioSeen = true
		case "video":
			if videoSeen {
				continue
			}
			videoSeen = true
			w, h := st.Width, st.Height
			if w*16 != h*9 {
				out = append(out, fmt.Sprintf("Khung hình %d×%d không phải tỉ lệ dọc 9:16", w, h))
			}
			if w < minWidth || h < minHeight {
				out = append(out, fmt.Sprintf("Độ phân giải %d×%d thấp hơn %d×%d", w, h, minWidth, minHeight))
			}
			if st.CodecName != wantVideoCodec {
				out = append(out, fmt.Sprintf("Mã hoá hình là %s, nên dùng H.264 để đăng được mọi nền tảng", st.CodecName))
			}
		}
	}
	if !videoSeen {
		return append(out, "File không có hình"), nil
	}
	if !audioSeen {
		out = append(out, "Video không có tiếng")
	}
	if d, err := strconv.ParseFloat(p.Format.Duration, 64); err == nil {
		switch {
		case d > maxSeconds:
			out = append(out, fmt.Sprintf("Dài %.0f giây, quá %.0f giây", d, maxSeconds))
		case d < minSeconds:
			out = append(out, fmt.Sprintf("Chỉ dài %.1f giây, ngắn hơn %.0f giây", d, minSeconds))
		}
	}
	if n, err := strconv.ParseInt(p.Format.Size, 10, 64); err == nil && n > maxBytes {
		out = append(out, fmt.Sprintf("Dung lượng %d MB, quá %d MB", n>>20, maxBytes>>20))
	}
	return out, nil
}

// ProbeSeconds reads the container duration from ProbeCmd output.
func ProbeSeconds(probeJSON string) (float64, error) {
	var p probeOut
	if err := json.Unmarshal([]byte(probeJSON), &p); err != nil {
		return 0, fmt.Errorf("không đọc được kết quả ffprobe: %w", err)
	}
	return strconv.ParseFloat(p.Format.Duration, 64)
}
