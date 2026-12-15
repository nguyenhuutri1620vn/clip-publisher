package service

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"clip-publisher/internal/photos"
)

func ownPNG(t *testing.T, dir string) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 3))
	img.Set(1, 1, color.RGBA{200, 10, 10, 255})
	var buf bytes.Buffer
	png.Encode(&buf, img)
	p := filepath.Join(dir, "Ảnh của tôi.PNG")
	os.WriteFile(p, buf.Bytes(), 0o644)
	return p
}

func TestOwnPhotoNeedsCredit(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	err := e.svc.UseOwnImage(id, "a", ownPNG(t, e.dir), "photo", "  ")
	if err == nil || err.Error() != "Ảnh thật cần ghi nguồn" {
		t.Fatalf("%v", err)
	}
	if err := e.svc.UseOwnImage(id, "a", ownPNG(t, e.dir), "poster", "x"); err == nil {
		t.Fatal("unknown kind accepted")
	}
	if v, _ := e.st.GetVideo(id); v.CurrentVersion != 1 {
		t.Fatal("version saved")
	}
}

func TestOwnIllustrationRefusedOnClaim(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	err := e.svc.UseOwnImage(id, "b", ownPNG(t, e.dir), "illustration", "")
	if err == nil || err.Error() != "Cảnh có dữ kiện lịch sử không dùng được tranh minh hoạ" {
		t.Fatalf("%v", err)
	}
}

func TestOwnIllustrationFill(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	if err := e.svc.UseOwnImage(id, "a", ownPNG(t, e.dir), "illustration", ""); err != nil {
		t.Fatal(err)
	}
	l := imageLayer(t, e, id, "a")
	if l == nil || l["kind"] != "illustration" || l["fit"] != "fill" || l["credit"] != nil {
		t.Fatalf("%+v", l)
	}
	d, _ := e.svc.Detail(id)
	if len(d.Sources) != 1 {
		t.Fatalf("own image added to sources: %+v", d.Sources)
	}
	if err := e.svc.RemovePhoto(id, "a"); err != nil || imageLayer(t, e, id, "a") != nil {
		t.Fatalf("Bỏ ảnh: %v", err)
	}
}

func TestOwnPhotoFrameWithCredit(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	if err := e.svc.UseOwnImage(id, "b", ownPNG(t, e.dir), "photo", "Ảnh: Bảo tàng LSQG"); err != nil {
		t.Fatal(err)
	}
	l := imageLayer(t, e, id, "b")
	if l == nil || l["kind"] != "photo" || l["fit"] != "frame" || l["credit"] != "Ảnh: Bảo tàng LSQG" {
		t.Fatalf("%+v", l)
	}
}

func TestOwnImageCopiedOnce(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	src := ownPNG(t, e.dir)
	if err := e.svc.UseOwnImage(id, "a", src, "illustration", ""); err != nil {
		t.Fatal(err)
	}
	dir, _ := e.svc.VideoDir(id)
	idx, _ := photos.Index(dir)
	file := idx["a"][0].File
	if !strings.HasPrefix(file, "photos/") || !strings.HasSuffix(file, ".png") {
		t.Fatalf("file %q", file)
	}
	st1, _ := os.Stat(filepath.Join(dir, file))
	if err := e.svc.UseOwnImage(id, "a", src, "illustration", ""); err != nil {
		t.Fatal(err)
	}
	st2, _ := os.Stat(filepath.Join(dir, file))
	if !st1.ModTime().Equal(st2.ModTime()) {
		t.Fatal("file rewritten")
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "photos"))
	n := 0
	for _, en := range entries {
		if strings.HasSuffix(en.Name(), ".png") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d copies", n)
	}
	os.WriteFile(filepath.Join(e.dir, "x.txt"), []byte("not an image"), 0o644)
	if err := e.svc.UseOwnImage(id, "a", filepath.Join(e.dir, "x.txt"), "illustration", ""); err == nil {
		t.Fatal("non-image accepted")
	}
}

func TestOwnImageCreditTooLong(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	err := e.svc.UseOwnImage(id, "a", ownPNG(t, e.dir), "photo", strings.Repeat("Ả", 81))
	if err == nil || err.Error() != "Nguồn ảnh dài quá 80 ký tự" {
		t.Fatalf("%v", err)
	}
	if err := e.svc.UseOwnImage(id, "a", ownPNG(t, e.dir), "photo", strings.Repeat("Ả", 80)); err != nil {
		t.Fatal(err)
	}
}

// imageLayer is slide's first image layer in the current version, nil when it has none.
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
