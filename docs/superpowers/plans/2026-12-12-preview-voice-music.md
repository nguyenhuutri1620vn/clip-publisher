# Voice and Music Preview Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** "▶ Nghe thử" buttons next to the voice and music pickers that play the voice sample or track instantly.

**Architecture:** `internal/config` resolves a listed voice/music name to a file; `app.go`'s `/media/*` middleware serves `/media/voice/<name>` and `/media/music/<name>` with the existing `media.ServeFile`; a React `PreviewButton` drives one shared `<audio>`.

**Tech Stack:** Go 1.23, Wails v2 AssetServer middleware, React/TypeScript.

**Spec:** `docs/superpowers/specs/2026-12-12-preview-voice-music-design.md`

## Global Constraints
- No writes to make-video-free / make-voice-free (CLAUDE.md rule 1). No new dependencies (rule 7).
- User-facing errors in Vietnamese (rule 8).
- Only names returned by `ListVoices` / `ListMusic` are served.

## Review Focus
- Name with `../` or `/` (traversal) → 404. Test: `TestPreviewRejectsUnlisted`.
- Profile with `instruct` only (no `reference_audio`) → error, button shows "Giọng này chưa có mẫu nghe thử". Test: `TestVoiceSampleInstructOnly`.
- Profile whose `reference_audio` file is missing → error. Test: same test file, `missing.wav` case.
- Track/voice name with spaces or Vietnamese letters → URL-encoded by frontend, decoded by Go (`r.URL.Path`). Covered by `encodeURIComponent` in `previewURL`.
- Switching selection while playing → playback stops (frontend `useEffect` on value).

---

### Task 1: Resolve preview files in config

**Files:** Modify `internal/config/settings.go`; Test `internal/config/settings_test.go`

**Interfaces — Produces:**
- `func VoiceSample(s Settings, name string) (string, error)` — absolute path of the profile's `reference_audio` (relative paths resolved against the profile's folder); error if name not listed, no `reference_audio`, or file missing.
- `func MusicFile(s Settings, name string) (string, error)` — `MusicPath` if name is listed and the file exists, else error.

- [ ] Tests: `TestVoiceSample` (workspace profile `{"reference_audio":"a.wav"}` + `a.wav` → `<ws>/voices/a.wav`), `TestVoiceSampleInstructOnly` (`{"instruct":"male"}` → error; `{"reference_audio":"missing.wav"}` → error), `TestPreviewRejectsUnlisted` (`../x`, `a/b`, `nope` → error for both functions), `TestMusicFile` (listed → path).
- [ ] Run `go test ./internal/config` → FAIL (undefined).
- [ ] Implement; check membership with `slices.Contains` on the listing.
- [ ] Run → PASS. Commit.

### Task 2: Serve /media/voice and /media/music

**Files:** Modify `internal/media/handler.go` (export `ServeFile`), `app.go` (`mediaMiddleware`).

**Interfaces — Consumes:** Task 1. **Produces:** URLs `/media/voice/<name>`, `/media/music/<name>` (name URL-escaped).

- [ ] Rename `serveFile` → `ServeFile`; `go test ./internal/media` passes.
- [ ] In `mediaMiddleware`, before the `a.svc` check: `strings.CutPrefix(r.URL.Path, "/media/voice/")` → `config.VoiceSample`; same for music → `config.MusicFile`; error → `http.NotFound`.
- [ ] `go vet ./... && go test ./...` → PASS. Commit.

### Task 3: PreviewButton in New video and Settings

**Files:** Create `frontend/src/components/PreviewButton.tsx`; Modify `NewVideo.tsx`, `Settings.tsx`, `style.css`.

**Interfaces — Produces:** `<PreviewButton kind="voice"|"music" name={string}/>`; renders nothing when `name` is empty.

- [ ] Module-level single `HTMLAudioElement` + current-owner id so starting one stops the other; stop on unmount and when `name` changes.
- [ ] `src = /media/${kind}/${encodeURIComponent(name)}`; on audio `error` show "Giọng này chưa có mẫu nghe thử" (voice) / "Không phát được file nhạc này" (music).
- [ ] Label "▶ Nghe thử" / "■ Dừng"; `type="button"` so it never submits; place right of each select.
- [ ] `cd frontend && npm run build` → PASS. Run app, play one voice and one track, switch selection → stops. Commit.
