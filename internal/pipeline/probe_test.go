package pipeline

import (
	"strings"
	"testing"
)

const goodProbe = `{"streams":[{"codec_name":"h264","codec_type":"video","width":1080,"height":1920},
{"codec_name":"aac","codec_type":"audio"}],"format":{"duration":"82.800000","size":"11258832"}}`

func TestCheckVideoFine(t *testing.T) {
	got, err := CheckVideo(goodProbe)
	if err != nil || len(got) != 0 {
		t.Fatalf("%q %v", got, err)
	}
}

func TestCheckVideoProblems(t *testing.T) {
	bad := `{"streams":[{"codec_name":"hevc","codec_type":"video","width":540,"height":540}],
"format":{"duration":"120.5","size":"300000000"}}`
	got, err := CheckVideo(bad)
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Join(got, "\n")
	for _, want := range []string{"540×540 không phải tỉ lệ dọc 9:16", "thấp hơn 720×1280", "hevc", "không có tiếng",
		"Dài 120 giây", "Dung lượng 286 MB"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
}

func TestCheckVideoNoPicture(t *testing.T) {
	got, _ := CheckVideo(`{"streams":[{"codec_type":"audio","codec_name":"aac"}],"format":{"duration":"10"}}`)
	if len(got) != 1 || got[0] != "File không có hình" {
		t.Fatalf("%q", got)
	}
	if _, err := CheckVideo("not json"); err == nil {
		t.Fatal("bad output accepted")
	}
}

func TestProbeCmd(t *testing.T) {
	c := ProbeCmd(st, "/w/v.mp4")
	if c.Args[len(c.Args)-1] != "/w/v.mp4" || !strings.HasSuffix(c.Name, "ffprobe") || c.Timeout == 0 {
		t.Fatalf("%+v", c)
	}
}
