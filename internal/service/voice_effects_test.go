package service

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"clip-publisher/internal/scriptmodel"
	"clip-publisher/internal/workspace"
)

func TestClearVoiceOneSlideAndAll(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	v, _ := e.st.GetVideo(id)
	voice := workspace.VoiceDir(e.svc.videoDir(v))
	os.MkdirAll(voice, 0o755)
	for _, f := range []string{"a.txt", "a.wav", "b.txt", "b.flac", "audio_manifest.json", "manifest.json"} {
		os.WriteFile(filepath.Join(voice, f), []byte("x"), 0o644)
	}
	exists := func(f string) bool { _, err := os.Stat(filepath.Join(voice, f)); return err == nil }

	d, _ := e.svc.Detail(id)
	if !d.Slides[0].HasVoice || !d.Slides[1].HasVoice {
		t.Fatalf("both slides have a voice: %+v", d.Slides)
	}
	if err := e.svc.ClearVoice(id, "a"); err != nil {
		t.Fatal(err)
	}
	if exists("a.wav") || exists("audio_manifest.json") || !exists("b.flac") || !exists("a.txt") || !exists("manifest.json") {
		t.Fatal("only a.wav and the audio manifest go")
	}
	d, _ = e.svc.Detail(id)
	if d.Slides[0].HasVoice || !d.Slides[1].HasVoice {
		t.Fatalf("hasVoice after clear: %+v", d.Slides)
	}
	if err := e.svc.ClearVoice(id, "zzz"); err == nil {
		t.Fatal("unknown slide must fail")
	}
	if err := e.svc.ClearVoice(id, ""); err != nil {
		t.Fatal(err)
	}
	if exists("b.flac") || !exists("b.txt") {
		t.Fatal("clearing all removes every voice and keeps the text")
	}
}

func TestEditSlideEffectsAndOptions(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	opts, err := e.svc.EffectOptions(id)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(opts.Motions, []string{"zoom_in"}) || !reflect.DeepEqual(opts.Sounds, []string{"gong", "wind"}) {
		t.Fatalf("options for a 2.2 script: %+v", opts)
	}
	eff := scriptmodel.Effects{Motion: "zoom_in", Transition: "fade", Sfx: []scriptmodel.SfxCue{{Sound: "gong", At: 0.5}}}
	if err := e.svc.EditSlideEffects(id, "a", eff); err != nil {
		t.Fatal(err)
	}
	d, _ := e.svc.Detail(id)
	got := d.Slides[0].Effects
	if d.CurrentVersion != 2 || got.Motion != "zoom_in" || got.Transition != "fade" || len(got.Sfx) != 1 || got.Sfx[0].Sound != "gong" {
		t.Fatalf("v%d effects %+v", d.CurrentVersion, got)
	}
	if !strings.Contains(d.Versions[1].Summary, "hiệu ứng") {
		t.Fatalf("summary %q", d.Versions[1].Summary)
	}
}

func TestFixSlideSoftensCaps(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	if err := e.svc.EditSlideText(id, "a", "TRĨ", "", "TRĨ… [pause 300ms] căn bệnh"); err != nil {
		t.Fatal(err)
	}
	d, _ := e.svc.Detail(id)
	fix := ""
	for _, w := range d.Warnings {
		if w.SlideID == "a" {
			fix = w.Fix
		}
	}
	if fix != scriptmodel.FixSoftenCaps {
		t.Fatalf("warnings %+v", d.Warnings)
	}
	if err := e.svc.FixSlide(id, "a", fix); err != nil {
		t.Fatal(err)
	}
	d, _ = e.svc.Detail(id)
	if d.Slides[0].Narration != "Trĩ… [pause 300ms] căn bệnh" || d.Slides[0].Title != "TRĨ" {
		t.Fatalf("slide %+v", d.Slides[0])
	}
	if err := e.svc.FixSlide(id, "a", fix); err == nil {
		t.Fatal("nothing left to fix")
	}
}
