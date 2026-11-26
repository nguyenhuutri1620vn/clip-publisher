package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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

func imageLayer(t *testing.T, e *env, id int64, slide string) map[string]any {
	t.Helper()
	d, _ := e.svc.Detail(id)
	for _, s := range d.Slides {
		if s.ID != slide {
			continue
		}
		var raw struct {
			Scene struct {
				Layers []map[string]any `json:"layers"`
			} `json:"scene"`
		}
		json.Unmarshal([]byte(s.RawJSON), &raw)
		for _, l := range raw.Scene.Layers {
			if l["type"] == "image" {
				return l
			}
		}
	}
	return nil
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
	l := imageLayer(t, e, id, "a")
	if l == nil || l["kind"] != "photo" || l["fit"] != "frame" || l["credit"] != "Ảnh: Tác giả X / Wikimedia, CC BY-SA 4.0" {
		t.Fatalf("layer %+v", l)
	}
	file, _ := l["file"].(string)
	dir, _ := e.svc.VideoDir(id)
	if filepath.IsAbs(file) || !strings.HasPrefix(file, "photos/") {
		t.Fatalf("file %q", file)
	}
	if _, err := os.Stat(filepath.Join(dir, file)); err != nil {
		t.Fatal("photo file missing")
	}
	v, _ := e.st.GetVersion(id, 2)
	b, _ := os.ReadFile(v.ScriptPath)
	if !strings.Contains(string(b), `"schema_version": "2.5"`) {
		t.Fatal("schema not 2.5")
	}
	vs, _ := e.st.ListVersions(id)
	if len(vs) != 2 || vs[1].Summary != "Thêm ảnh cho cảnh a" {
		t.Fatalf("%+v", vs)
	}
	d, _ := e.svc.Detail(id)
	if !strings.HasSuffix(d.Slides[0].PhotoURL, "/"+file) {
		t.Fatalf("photo url %q", d.Slides[0].PhotoURL)
	}
}

func TestPickTwiceKeepsFirstPrev(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	_, cl := photoServer(t, "image/jpeg")
	e.svc.d.Photos = cl
	got, _ := e.svc.FindPhotos(id, "bronze drum")
	if err := e.svc.PickPhoto(id, "a", got[0]); err != nil {
		t.Fatal(err)
	}
	other := got[0]
	other.FullURL = strings.Replace(other.FullURL, "img.jpg", "img2.jpg", 1)
	if err := e.svc.PickPhoto(id, "a", other); err != nil {
		t.Fatal(err)
	}
	dir, _ := e.svc.VideoDir(id)
	idx, _ := photos.Index(dir)
	if len(idx["a"]) != 2 || string(idx["a"][1].Prev) != string(idx["a"][0].Prev) || len(idx["a"][0].Prev) == 0 {
		t.Fatalf("%+v", idx["a"])
	}
	if strings.Contains(string(idx["a"][1].Prev), `"image"`) {
		t.Fatal("second prev is the photo scene")
	}
}

func TestRemovePhoto(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	_, cl := photoServer(t, "image/jpeg")
	e.svc.d.Photos = cl
	got, _ := e.svc.FindPhotos(id, "bronze drum")
	before, _ := e.svc.Detail(id)
	if err := e.svc.PickPhoto(id, "a", got[0]); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.RemovePhoto(id, "a"); err != nil {
		t.Fatal(err)
	}
	d, _ := e.svc.Detail(id)
	if d.CurrentVersion != 3 || imageLayer(t, e, id, "a") != nil {
		t.Fatalf("v%d", d.CurrentVersion)
	}
	if d.Slides[0].RawJSON == "" || d.Slides[0].PhotoURL != "" || len(d.Slides[0].Photos) != 0 {
		t.Fatalf("%+v", d.Slides[0])
	}
	if strings.Contains(d.Slides[0].RawJSON, "living") || strings.Contains(before.Slides[0].RawJSON, "living") {
		t.Fatalf("scene not restored: %s", d.Slides[0].RawJSON)
	}
	credit := photos.Credit(got[0])
	cited := false
	for _, s := range d.Sources {
		cited = cited || s.Text == credit
	}
	if !cited {
		t.Fatal("source dropped")
	}
	vs, _ := e.st.ListVersions(id)
	if vs[2].Summary != "Bỏ ảnh ở cảnh a" {
		t.Fatalf("%+v", vs[2])
	}
	if err := e.svc.RemovePhoto(id, "a"); err == nil || err.Error() != "Cảnh này chưa có ảnh" {
		t.Fatalf("%v", err)
	}
}

func TestRemovePhotoBusy(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	_, cl := photoServer(t, "image/jpeg")
	e.svc.d.Photos = cl
	got, _ := e.svc.FindPhotos(id, "bronze drum")
	e.svc.PickPhoto(id, "a", got[0])
	e.st.SetStatus(id, store.StatusRendering, "")
	if err := e.svc.RemovePhoto(id, "a"); err == nil || err.Error() != "Video đang bận, thử lại sau" {
		t.Fatalf("%v", err)
	}
	if v, _ := e.st.GetVideo(id); v.CurrentVersion != 2 {
		t.Fatal("version saved while busy")
	}
}
