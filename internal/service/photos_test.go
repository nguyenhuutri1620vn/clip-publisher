package service

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"clip-publisher/internal/photos"
	"clip-publisher/internal/store"
)

// photoServer plays Wikimedia Commons: one allowed JPEG, one NC-licensed image, and the file itself.
func photoServer(t *testing.T, imgMime string) (*httptest.Server, *photos.Client) {
	t.Helper()
	var base string
	mux := http.NewServeMux()
	mux.HandleFunc("/api", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"query":{"pages":{
		"1":{"index":1,"title":"File:A.jpg","imageinfo":[{"url":"%[1]s/img.jpg","descriptionurl":"https://commons.example/File:A.jpg","width":1,"height":1,"mime":"image/jpeg","extmetadata":{"LicenseShortName":{"value":"CC BY-SA 4.0"},"Artist":{"value":"<a>Tác giả X</a>"}}}]},
		"2":{"index":2,"title":"File:B.jpg","imageinfo":[{"url":"%[1]s/b.jpg","descriptionurl":"https://commons.example/File:B.jpg","width":1,"height":1,"mime":"image/jpeg","extmetadata":{"LicenseShortName":{"value":"CC BY-NC 2.0"},"Artist":{"value":"B"}}}]}
		}}}`, base)
	})
	mux.HandleFunc("/img.jpg", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", imgMime)
		w.Write(append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, bytes.Repeat([]byte{7}, 32)...))
	})
	mux.HandleFunc("/img2.jpg", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", imgMime)
		w.Write(append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, bytes.Repeat([]byte{9}, 32)...))
	})
	srv := httptest.NewServer(mux)
	base = srv.URL
	t.Cleanup(srv.Close)
	return srv, &photos.Client{HTTP: srv.Client(), BaseURL: srv.URL + "/api"}
}

func TestFindPhotosReturnsOnlyAllowed(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	_, cl := photoServer(t, "image/jpeg")
	e.svc.d.Photos = cl
	got, err := e.svc.FindPhotos(id, "bronze drum")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Title != "File:A.jpg" {
		t.Fatalf("want only the CC BY-SA image, got %+v", got)
	}
}

func TestPickPhotoAddsSourceAndVersion(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	_, cl := photoServer(t, "image/jpeg")
	e.svc.d.Photos = cl
	got, _ := e.svc.FindPhotos(id, "bronze drum")
	if err := e.svc.PickPhoto(id, "a", got[0]); err != nil {
		t.Fatal(err)
	}
	d, _ := e.svc.Detail(id)
	if d.CurrentVersion != 2 {
		t.Fatalf("want new version 2, got %d", d.CurrentVersion)
	}
	credit := photos.Credit(got[0])
	found := false
	for _, s := range d.Sources {
		if s.Text == credit {
			found = true
		}
	}
	if !found {
		t.Fatalf("credit %q not in sources %+v", credit, d.Sources)
	}
	dir, _ := e.svc.VideoDir(id)
	idx, _ := photos.Index(dir)
	if len(idx["a"]) != 1 {
		t.Fatalf("photos/index.json: %+v", idx)
	}
	if !strings.HasPrefix(idx["a"][0].File, "photos/") {
		t.Fatalf("file not under photos/: %+v", idx["a"][0])
	}
}

func TestPickPhotoTwiceNoDuplicateSource(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	_, cl := photoServer(t, "image/jpeg")
	e.svc.d.Photos = cl
	got, _ := e.svc.FindPhotos(id, "bronze drum")
	if err := e.svc.PickPhoto(id, "a", got[0]); err != nil {
		t.Fatal(err)
	}
	before, _ := e.svc.Detail(id)
	if err := e.svc.PickPhoto(id, "a", got[0]); err != nil {
		t.Fatal(err)
	}
	after, _ := e.svc.Detail(id)
	if len(after.Sources) != len(before.Sources) {
		t.Fatalf("duplicate source: %d → %d", len(before.Sources), len(after.Sources))
	}
	if after.CurrentVersion != before.CurrentVersion {
		t.Fatalf("no-op pick created version %d", after.CurrentVersion)
	}
}

func TestPickPhotoRejectsNonImage(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	_, cl := photoServer(t, "image/svg+xml")
	e.svc.d.Photos = cl
	got, _ := e.svc.FindPhotos(id, "bronze drum")
	err := e.svc.PickPhoto(id, "a", got[0])
	if err == nil || !strings.Contains(err.Error(), "Ảnh không hợp lệ") {
		t.Fatalf("want Vietnamese non-image error, got %v", err)
	}
	if d, _ := e.svc.Detail(id); d.CurrentVersion != 1 {
		t.Fatalf("version created despite error: %d", d.CurrentVersion)
	}
}

func TestDetailShowsPhotoQueries(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	v, _ := e.st.GetVideo(id)
	ver, _ := e.st.GetVersion(id, v.CurrentVersion)
	if err := os.WriteFile(ver.NotesPath, []byte(`{"slides":{"a":{"note":"cần ảnh thật","photo_queries":["Ngoc Lu bronze drum"]}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	d, _ := e.svc.Detail(id)
	if q := d.Slides[0].PhotoQueries; len(q) != 1 || q[0] != "Ngoc Lu bronze drum" {
		t.Fatalf("photoQueries = %q", q)
	}
}

func slideRaw(t *testing.T, e *env, id int64, slide string) string {
	t.Helper()
	d, err := e.svc.Detail(id)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range d.Slides {
		if s.ID == slide {
			return s.RawJSON
		}
	}
	t.Fatalf("no slide %s", slide)
	return ""
}

func TestPickPhotoPlacesImage(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	_, cl := photoServer(t, "image/jpeg")
	e.svc.d.Photos = cl
	got, _ := e.svc.FindPhotos(id, "bronze drum")
	if err := e.svc.PickPhoto(id, "a", got[0]); err != nil {
		t.Fatal(err)
	}
	raw := slideRaw(t, e, id, "a")
	if !strings.Contains(raw, `"type":"image"`) && !strings.Contains(raw, `"type": "image"`) {
		t.Fatalf("no image layer: %s", raw)
	}
	dir, _ := e.svc.VideoDir(id)
	idx, _ := photos.Index(dir)
	if !strings.Contains(raw, idx["a"][0].File) {
		t.Fatalf("layer does not name %s: %s", idx["a"][0].File, raw)
	}
	if _, err := os.Stat(dir + "/" + idx["a"][0].File); err != nil {
		t.Fatal(err)
	}
	if len(idx["a"][0].Prev) == 0 {
		t.Fatal("previous scene not recorded")
	}
	d, _ := e.svc.Detail(id)
	if d.Slides[0].PhotoURL == "" {
		t.Fatal("slide DTO has no photo URL")
	}
}

func TestRemovePhoto(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	if err := e.svc.RemovePhoto(id, "a"); err == nil || err.Error() != "Cảnh này chưa có ảnh" {
		t.Fatalf("want no-photo error, got %v", err)
	}
	_, cl := photoServer(t, "image/jpeg")
	e.svc.d.Photos = cl
	got, _ := e.svc.FindPhotos(id, "bronze drum")
	if err := e.svc.PickPhoto(id, "a", got[0]); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.RemovePhoto(id, "a"); err != nil {
		t.Fatal(err)
	}
	after := slideRaw(t, e, id, "a")
	for _, gone := range []string{"scene", "living", "motion", "particles", "image"} {
		if strings.Contains(after, gone) { // slide a had no scene before the photo
			t.Fatalf("%s left after removal: %s", gone, after)
		}
	}
	if !strings.Contains(after, `"source"`) {
		t.Fatalf("photo citation must stay: %s", after)
	}
	d, _ := e.svc.Detail(id)
	if d.CurrentVersion != 3 || d.Versions[0].Summary != "Bỏ ảnh ở cảnh a" && d.Versions[len(d.Versions)-1].Summary != "Bỏ ảnh ở cảnh a" {
		t.Fatalf("versions %+v", d.Versions)
	}
	if d.Slides[0].PhotoURL != "" || len(d.Slides[0].Photos) != 0 {
		t.Fatalf("photo still shown: %+v", d.Slides[0])
	}
}

func TestRemovePhotoBusy(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	_, cl := photoServer(t, "image/jpeg")
	e.svc.d.Photos = cl
	got, _ := e.svc.FindPhotos(id, "bronze drum")
	if err := e.svc.PickPhoto(id, "a", got[0]); err != nil {
		t.Fatal(err)
	}
	e.st.SetStatus(id, store.StatusRendering, "")
	if err := e.svc.RemovePhoto(id, "a"); err != ErrBusy {
		t.Fatalf("want ErrBusy, got %v", err)
	}
	if d, _ := e.svc.Detail(id); d.CurrentVersion != 2 {
		t.Fatalf("version saved while busy: %d", d.CurrentVersion)
	}
}

func TestPickPhotoRefusesShotSlide(t *testing.T) {
	e := setup(t)
	t.Setenv("FAKE_CLAUDE_REPLY", reply(t, e.dir, "shots.json", shotScript, "Đã tạo script"))
	id := e.create(t)
	_, cl := photoServer(t, "image/jpeg")
	e.svc.d.Photos = cl
	got, _ := e.svc.FindPhotos(id, "bronze drum")
	if err := e.svc.PickPhoto(id, "a", got[0]); err == nil || !strings.Contains(err.Error(), "cảnh quay") {
		t.Fatalf("want shot refusal, got %v", err)
	}
	dir, _ := e.svc.VideoDir(id)
	if entries, _ := os.ReadDir(dir + "/photos"); len(entries) != 0 {
		t.Fatalf("downloaded before refusing: %v", entries)
	}
	// slide c is its own one-slide shot: it can hold a photo.
	if err := e.svc.PickPhoto(id, "c", got[0]); err != nil {
		t.Fatal(err)
	}
}
