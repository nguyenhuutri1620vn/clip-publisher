# Storage Cleanup Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Permanently remove regenerable heavy files (mp4 renders, previews, slides, wav) of videos untouched for N days, via a Settings button and an opt-in auto run at startup.

**Architecture:** `store` gets a `cleaned_at` column; `service/cleanup.go` finds eligible video folders and removes heavy files (one walk shared by preview and real run); `App` binds `CleanupPreview`/`Cleanup` and runs `AutoCleanup` at startup; the frontend adds a Settings section and a "Đã dọn" label.

**Tech Stack:** Go 1.23, modernc SQLite, Wails v2.9.2, React/TypeScript.

**Spec:** `docs/superpowers/specs/2026-12-11-storage-cleanup-design.md`

## Global Constraints

- Only delete inside `s.videoDir(v)` (`~/ClipPublisher/videos/<slug>`); never touch sibling repos.
- Delete: `renders/*.mp4`, `renders/preview.v*/`, `renders/slides/`, `voice/*.wav`. Keep everything else.
- Permanent delete (`os.RemoveAll`), not Trash.
- Skip videos with `isBusy(v)` or `s.hasActiveJob(v.ID)`.
- Defaults: `cleanup_days` = 10, `cleanup_auto` = false.
- User-facing text Vietnamese; identifiers English; no new dependencies.

## Review Focus

- A video re-rendered after cleanup and then left alone again → cleaned again (eligibility = has heavy files, not `cleaned_at`).
- Thumbnail of a cleaned video still shows (mp4 gone, jpg kept) → `EnsureThumb` returns nil when mp4 is missing but jpg exists.
- Player on a cleaned video → no broken `<video>`; renders with missing mp4 are flagged and filtered.
- An imported video's render points into `make-video-free/final/` → never deleted (only paths under the video dir).
- `days < 1` → error `"Số ngày phải từ 1 trở lên"`, nothing deleted.

---

### Task 1: Store — `cleaned_at`

**Files:** Modify `internal/store/store.go` (migrate v3), `internal/store/videos.go`; Test `internal/store/store_test.go`

**Produces:** `Video.CleanedAt time.Time` (zero = not cleaned); `func (s *Store) SetCleaned(id int64, t time.Time) error` — writes `""` for zero time, does **not** touch `updated_at`.

- [ ] Test `TestSetCleanedKeepsUpdatedAt`: create video, `SetCleaned(id, t)` → `GetVideo` has `CleanedAt.Equal(t)` and unchanged `UpdatedAt`; `SetCleaned(id, time.Time{})` → `CleanedAt.IsZero()`.
- [ ] Run, see it fail; implement migration v3 `ALTER TABLE videos ADD COLUMN cleaned_at TEXT NOT NULL DEFAULT ''`, add column to `videoCols`/`scanVideo`; run `go test ./internal/store/`; commit.

### Task 2: Config — cleanup settings

**Files:** Modify `internal/config/settings.go`; Test `internal/config/settings_test.go`

**Produces:** `Settings.CleanupDays int \`json:"cleanup_days"\``, `Settings.CleanupAuto bool \`json:"cleanup_auto"\``.

- [ ] Test: `Defaults` → `CleanupDays == 10`, `CleanupAuto == false`; `Load` of saved `{cleanup_days:0}` keeps 10; saved `{cleanup_days:3, cleanup_auto:true}` → 3/true.
- [ ] Implement (Load: take `CleanupDays` when > 0; `CleanupAuto` from saved). Run tests; commit.

### Task 3: Service — cleanup

**Files:** Create `internal/service/cleanup.go`, `internal/service/cleanup_test.go`; Modify `service.go` (field `now func() time.Time`, default `time.Now`), `render.go` (on DONE: `SetCleaned(videoID, time.Time{})`), `dto.go` + `query.go` (`VideoSummary.Cleaned bool \`json:"cleaned"\``, `RenderDTO.Missing bool \`json:"missing"\`` = state DONE and `os.Stat(MP4Path)` fails), `internal/library/thumb.go` (missing mp4 + existing jpg → nil).

**Produces:**
- `type CleanupResult struct { Videos int \`json:"videos"\`; Bytes int64 \`json:"bytes"\`; Errors []string \`json:"errors"\` }`
- `func (s *Service) CleanupPreview(days int) (CleanupResult, error)`
- `func (s *Service) Cleanup(days int) (CleanupResult, error)` — per video under `lockVideo`, re-check busy, `RemoveAll` each heavy path, `SetCleaned(id, s.now())`, emit `changed`.
- `func (s *Service) AutoCleanup()` — if `Settings().CleanupAuto`, run `Cleanup(CleanupDays)`; when `Bytes > 0`, `Notify("Đã dọn dung lượng", "Đã giải phóng X")`.
- `func heavyPaths(dir string) (paths []string, bytes int64)`; `func FormatBytes(n int64) string` ("2.8 GB", "450 MB").
- Eligible: all videos incl. hidden, `UpdatedAt` before `now - days*24h`, not busy/queued, `bytes > 0`.

- [ ] Tests (`cleanup_test.go`, use `setup(t)`; seed folders by writing files directly, age by setting `e.svc.now` 11 days ahead):
  - `TestCleanupRemovesHeavyKeepsScripts`: old video with mp4, preview.v1/x.png, slides/01.png, voice/a.wav, voice/a.txt, script.v1.json → after `Cleanup(10)` only heavy gone; result `Videos==1`, `Bytes` = sum; `Detail(id).Video.Cleaned`, renders `Missing`.
  - `TestCleanupPreviewDeletesNothing`: same numbers as Cleanup, files still there.
  - `TestCleanupSkipsRecentAndBusy`: `now` +5 days → 0 videos; status RENDERING → skipped.
  - `TestCleanupRejectsBadDays`: `Cleanup(0)` errors, nothing deleted.
  - `TestRenderClearsCleaned`: clean, then `Render` with fake → `Cleaned == false`; files reappear, cleaning again counts it.
  - `TestAutoCleanupRespectsSwitch`: auto off → nothing; on → cleaned + one notification.
- [ ] Run fail → implement → `go test ./... && go vet ./...` → commit.

### Task 4: App bindings + startup

**Files:** Modify `app.go`; run `wails generate module`.

- [ ] Add `CleanupPreview(days int) (service.CleanupResult, error)` and `Cleanup(days int) (service.CleanupResult, error)`; in `startup` goroutine call `a.svc.AutoCleanup()` before `Import()`.
- [ ] `wails generate module`; `go build ./... && go vet ./...`; commit.

### Task 5: Frontend

**Files:** Modify `frontend/src/components/Settings.tsx`, `Library.tsx`, `VideoView.tsx`, `Player.tsx`, `frontend/src/api.ts`.

- [ ] `api.ts`: `fmtBytes(n)` matching Go format.
- [ ] Settings: group "Dọn dẹp dung lượng": number input "Dọn video không đụng tới quá (ngày)" (`cleanup_days`, min 1), checkbox "Tự dọn khi mở app" (`cleanup_auto`), both saved by **Lưu**; button "Xem trước" → "N video · X sẽ được giải phóng"; then "Dọn ngay" with warning "Xoá hẳn mp4, slide, preview và giọng đọc. Kịch bản được giữ, bấm Render để tạo lại video." → result "Đã dọn N video, giải phóng X".
- [ ] Library card: small badge "Đã dọn" when `v.cleaned`.
- [ ] VideoView: pass renders filtered `!r.missing`; Player placeholder text "Đã dọn dung lượng · bấm Render để tạo lại" when the video is cleaned.
- [ ] `cd frontend && npm run build`; commit.

### Task 6: Verify

- [ ] `go test ./... && go vet ./...`, `npm run build`, `wails build`; check in the dev app: Settings preview numbers against real workspace (no "Dọn ngay" on real data without owner OK).
