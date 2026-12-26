package service

import (
	"strings"
	"testing"
)

func TestPostingPack(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	if err := e.svc.MarkPosted(id, "tiktok", ""); err == nil {
		t.Fatal("a video without render was marked posted")
	}
	if _, err := e.svc.PostingFile(id); err == nil {
		t.Fatal("posting file without render")
	}
	if err := e.svc.Render(id); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	f, err := e.svc.PostingFile(id)
	if err != nil || !strings.HasSuffix(f, ".mp4") {
		t.Fatalf("%q %v", f, err)
	}
	if err := e.svc.MarkPosted(id, "myspace", ""); err == nil {
		t.Fatal("unknown platform accepted")
	}
	if err := e.svc.MarkPosted(id, "youtube", "javascript:alert(1)"); err == nil {
		t.Fatal("bad link accepted")
	}
	if err := e.svc.MarkPosted(id, "tiktok", ""); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.MarkPosted(id, "youtube", " https://youtube.com/shorts/abc "); err != nil {
		t.Fatal(err)
	}
	d, _ := e.svc.Detail(id)
	if len(d.Posts) != 3 || !d.Posts[0].Posted || d.Posts[1].URL != "https://youtube.com/shorts/abc" || d.Posts[2].Posted {
		t.Fatalf("%+v", d.Posts)
	}
	list, _ := e.svc.List()
	if strings.Join(list[0].Posted, ",") != "tiktok,youtube" && strings.Join(list[0].Posted, ",") != "youtube,tiktok" {
		t.Fatalf("%v", list[0].Posted)
	}
	if err := e.svc.UnmarkPosted(id, "tiktok"); err != nil {
		t.Fatal(err)
	}
	if list, _ := e.svc.List(); len(list[0].Posted) != 1 || list[0].Posted[0] != "youtube" {
		t.Fatalf("%v", list[0].Posted)
	}
	if u, err := UploadURL("tiktok"); err != nil || !strings.HasPrefix(u, "https://") {
		t.Fatal(u, err)
	}
}
