# clip-publisher: Claude-drawn artwork + picked photos in the video — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** When a script is generated, Claude also lists the objects/incidents the artwork library lacks, and the app has Claude draw each one as an artwork JSON in the video's own folder. Photos the owner picks now appear in the video as an `image` layer.

**Architecture:** A new `internal/artgen` package draws one artwork per `claude -p` call (no tools), checks it with `history_shorts artwork check --dir`, repairs ≤ 3 times, previews it, and runs one self-review call that may only `Read` the preview. `scriptgen.Generator` gets a `Prepare` hook that runs the drawing before each validate. The service adds a `DRAWING_ARTWORK` status, fallbacks, "Vẽ lại", and photo-into-scene edits in `scriptmodel`.

**Tech Stack:** Go 1.23, Wails v2.9.2, React/TypeScript, SQLite (modernc). Tests with fakes in `testdata/fakes`.

**Spec:** `docs/superpowers/specs/2026-11-26-claude-drawn-artwork-design.md` (approved 2026-11-26). It amends `2026-11-25-scene-images-living-design.md` and extends `2026-11-25-real-photo-scenes-design.md`.

**Depends on:** plan D (`2026-11-26-d-make-video-free-m14-script-artwork.md`) for `artwork check/preview --dir` and script-folder lookup. Tests here use fakes, so this plan can run before D is merged. The end-to-end task needs D merged.

**Branch:** `claude/clip-publisher-optimization-5c1a53` (main branch `claude/cranky-poitras-731780` already merged in). Commit, never push.

## Global Constraints

- CLAUDE.md rules hold: `exec.Command` only (no shell); never overwrite script versions or files (temp + rename via `workspace.WriteFileAtomic`); no new Go module or npm package; user-facing errors in Vietnamese; code/commits in English; 1 render at a time; Claude returns text/JSON only and every Claude output is validated before use.
- Drawing call: `claude -p --output-format json --tools "" --no-session-persistence`, cwd `os.TempDir()`, like `scriptgen`.
- Self-review call: same, but `--tools Read --allowedTools Read`, cwd = the folder that holds the preview PNG, and the prompt names that PNG by relative file name. No other tool is ever enabled.
- Artwork files: `videos/<slug>/artwork/<name>.json`, never rewritten. Work files go in `videos/<slug>/artwork/.tmp/`. Previews: `videos/<slug>/artwork/<name>.png`. Log: `videos/<slug>/artwork/artwork.jsonl` (append-only).
- "Vẽ lại" writes `<name>_2`, `_3`, … and saves a new script version that names it.
- Names match `^[a-z0-9_]{1,40}$` and must not exist in the theme library (`<VideoRepo>/themes/son_mai/artwork/`) or already in the video's folder for a *new* spec.
- Max new artworks per video: Settings `max_new_artwork`, default 8. Parallel drawings: 2 (constant). Self-review: Settings `artwork_self_review`, default true. Check repairs: 3.
- Failed or over-limit artwork → its `fallback` (a theme library name) replaces the layer in every slide; `fallback` null → the layer is removed. The slide note gets `Không vẽ được hình mới "<title>", đang dùng <fallback>` (or `…, đã bỏ hình này`).
- The artwork contract is read at run time: `<VideoRepo>/docs/artwork-guide.md`, the A.6 paragraph of `docs/raw_requirement.md`, palette keys from `themes/son_mai/theme.json`. Never hard-coded in Go.
- Script prompt asks for `"schema_version": "2.5"`.
- Photo into scene: layer `{"type": "image", "file": "<rel path>", "kind": "photo", "fit": "frame", "credit": "<short>"}`; short credit `Ảnh: <Tác giả> / Wikimedia, <Giấy phép>`, cut to ≤ 80 characters with `…`. Slide keeps only `birds`, `clouds`, `lanterns` layers; `living: true`, `motion: "push_in"`, `particles: ["dust"]`; `schema_version` becomes `"2.5"`. Sources stay as today (`WithSlideSource`).
- `illustration` is never placed on a slide with `claim: true`.
- No photo is downloaded before the owner picks it.
- Tests never call real Claude, real history_shorts or the network: fake scripts in `testdata/fakes`, `httptest` for Commons.
- Commit messages end with `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`. No `git stash`.
- After changing `App` methods or returned structs: `wails generate module`; `cd frontend && npm run build` must pass.

## Review Focus

- Claude's `new_artwork` names one that already exists in the theme library, or lists the same name twice, or uses a bad name: the app must drop the bad entry (the script then falls back through validate's repair loop or the entry's fallback), never overwrite or crash. Test in Task 4.
- A repair round (validate failed) returns the same `new_artwork`: already-drawn artwork is not drawn again. Test in Task 4.
- Cancel while drawing: the job stops, `.tmp/` holds no half file that is later picked up, the video returns to its previous status like a cancelled script job. Test in Task 4.
- "Vẽ lại" or "Bỏ ảnh" while the video is rendering or generating: refused with a Vietnamese message, no version saved. Test in Tasks 5 and 6.
- One new artwork used by several slides fails: every slide gets the fallback and the note, not just the first. Test in Task 3.

---

### Task 1: Settings, commands and Doctor for artwork

**Files:**
- Modify: `internal/config/settings.go` (fields + defaults), `internal/pipeline/commands.go`, `internal/pipeline/doctor.go`, `frontend/src/components/Settings.tsx`
- Test: `internal/config/*_test.go`, `internal/pipeline/pipeline_test.go`

**Interfaces:**
- Produces: `config.Settings.MaxNewArtwork int` (`json:"max_new_artwork"`, default 8, saved values < 0 → 8; 0 means "draw nothing"), `config.Settings.ArtworkSelfReview bool` (`json:"artwork_self_review"`, default true; a settings file without the key → true).
- Produces: `pipeline.ArtworkCheckCmd(s config.Settings, dir, name string) runner.Cmd` → `history_shorts artwork check --dir <dir> --name <name>`; `pipeline.ArtworkPreviewCmd(s config.Settings, dir, name, out string) runner.Cmd` → `artwork preview --dir <dir> --name <name> --out <out> --phases 1`; `pipeline.ParseArtworkCheck(output string) (ok bool, errs []string)` (`ok` iff a line equals `<name>: ok` and no `ERROR` line; `errs` = the `ERROR …` lines with the prefix removed).
- Doctor: a check "Vẽ hình mới (artwork --dir)" that runs `history_shorts artwork check --help` and passes iff the output contains `--dir`; failing text: `make-video-free chưa hỗ trợ hình riêng cho từng video (cần gộp M14 vào develop)`.

- [ ] **Step 1: Tests**: `TestSettingsArtworkDefaults` (fresh → 8/true; file without keys → 8/true; saved 3/false round-trips), `TestArtworkCmds` (exact args), `TestParseArtworkCheck` (ok, errors, unknown name), `TestDoctorArtworkDir` (fake output with and without `--dir`).
- [ ] **Step 2: Run** `go test ./internal/config/ ./internal/pipeline/` → FAIL.
- [ ] **Step 3: Implement**; add two inputs to Settings.tsx ("Số hình vẽ mới tối đa mỗi video", "Cho Claude tự xem lại hình").
- [ ] **Step 4: Run** `go test ./... && go vet ./... && (cd frontend && npm run build)` → pass.
- [ ] **Step 5: Commit** `feat: artwork settings, check/preview commands and doctor check`.

### Task 2: `internal/artgen` — draw one artwork

**Files:**
- Create: `internal/artgen/spec.go`, `internal/artgen/prompt.go`, `internal/artgen/draw.go`, `internal/artgen/log.go`
- Create: `testdata/fakes/fake_artwork_claude.sh` (prints a canned `claude -p` JSON envelope; behaviour chosen by env var, e.g. `FAKE_ART_MODE=ok|bad_then_ok|always_bad|review_fix|review_bad`) and extend `testdata/fakes/fake_python.sh` to answer `artwork check/preview --dir` (ok when the file has no `"BAD"` marker; preview writes a 1-byte PNG)
- Test: `internal/artgen/draw_test.go`

**Interfaces:**
- Produces:
  ```go
  type Spec struct {
      Name, Title, Brief, Plane, Size, Motion string
      Slides   []string
      Fallback string // "" = remove the layer on failure
  }
  type Result struct {
      Spec     Spec
      Name     string // final file name drawn ("" when Failed)
      Rounds   int    // check rounds used
      Reviewed bool   // self-review changed the drawing
      Failed   bool
      Reason   string // Vietnamese, for notes/log
  }
  type Contract struct{ Guide, FormatA6 string; Palette []string; Examples map[string]string }
  func LoadContract(videoRepo string) (Contract, error)
  type Drawer struct {
      Runner runner.Runner; Settings config.Settings; Contract Contract
      Timeout time.Duration; MaxRepairs int // 3
      OnStart func(pgid int)
  }
  func (d *Drawer) Draw(ctx context.Context, dir string, spec Spec, scenes string, feedback string, prev []byte) Result
  func AppendLog(dir string, r Result) error
  func ReadLog(dir string) ([]Result, error) // newest entry per Name wins
  ```
  `dir` = `videos/<slug>/artwork`. `scenes` = the "Hình ảnh" and narration text of the slides that use it. `feedback`/`prev` are for "Vẽ lại" (empty for a first drawing).
- `LoadContract`: guide from `docs/artwork-guide.md`; `FormatA6` = the A.6 paragraph of `docs/raw_requirement.md` (from `**A.6` up to `**A.7`); palette = the keys of `palette` in `themes/son_mai/theme.json`; `Examples` = `throne.json`, `twelve_flags.json`, `torch.json` from the theme library (those present). Draw adds the `Fallback` file as a fourth example when it exists.

Flow inside `Draw` (writes only under `dir`):
1. Prompt → drawing call (no tools) → extract the single JSON object (reuse `scriptgen.ParseEnvelope` style: write a small local `parseEnvelope` or move the helper to `internal/claudecli` if both packages need it — implementer's choice, one copy only).
2. Write it to `.tmp/<Name>.json`, run `ArtworkCheckCmd(s, dir+"/.tmp", Name)`; errors → call again with `CURRENT DRAWING` + `CHECK ERRORS`, up to `MaxRepairs` repairs.
3. Still failing → `Result{Failed: true, Reason: "Hình vẫn lỗi sau 3 lần sửa"}`, remove the temp file.
4. Preview to `.tmp/<Name>.png`. If `Settings.ArtworkSelfReview`: review call (Read only, cwd `.tmp`), reply is `{"ok": true}` or a full artwork object; a new object must pass check, else keep the previous one.
5. Rename `.tmp/<Name>.json` → `<Name>.json` and the PNG → `<Name>.png`; never when the target exists (then fail with `Reason` naming the clash).
6. `AppendLog`.
On `ctx` cancel: return `Failed` with `Reason: "Đã huỷ"` and leave no file outside `.tmp`; `.tmp` is emptied at the start of every `Draw` for that name.

- [ ] **Step 1: Tests** (`draw_test.go`, fake Claude + fake python via `runner.Exec`): `TestDrawOK` (file + PNG exist, `Rounds==0`, log has one entry), `TestDrawRepairsThenOK` (`Rounds==1`), `TestDrawGivesUpAfterThree` (`Failed`, no `<name>.json`, 4 drawing calls), `TestSelfReviewFix` (`Reviewed`, final file is the revised one), `TestSelfReviewBadKeepsFirst`, `TestSelfReviewOff` (no Read call), `TestDrawingCallHasNoTools` and `TestReviewCallOnlyRead` (fake records argv; assert `--tools ""` and `--tools Read --allowedTools Read`), `TestNeverOverwrites` (existing `<name>.json` untouched, `Failed`), `TestCancelLeavesNothing`, `TestLoadContract` (reads guide, A.6, palette keys from a fixture repo in `testdata`).
- [ ] **Step 2: Run** `go test ./internal/artgen/` → FAIL.
- [ ] **Step 3: Implement.** Prompt text (English, in `prompt.go`): role "You draw one scene object for a Vietnamese lacquer-painting (sơn mài) history short", the guide, A.6, palette keys, examples, the spec fields, the scenes text, the hard rules (no text, no faces, no likeness of real artworks, only palette keys, never black outlines), and "Reply with ONE JSON artwork object and nothing else". Review prompt: "Open `<Name>.png` with the Read tool; compare it with the brief; reply `{\"ok\": true}` if it reads clearly at phone size, else the complete corrected artwork object".
- [ ] **Step 4: Run** `go test ./... && go vet ./...` → pass.
- [ ] **Step 5: Commit** `feat(artgen): draw one artwork with Claude, check, preview and self-review`.

### Task 3: Draw many, apply fallbacks to the script

**Files:**
- Create: `internal/artgen/batch.go`
- Modify: `internal/scriptmodel/script.go` (new method), `internal/scriptmodel/notes.go` if a helper is needed
- Test: `internal/artgen/batch_test.go`, `internal/scriptmodel/artwork_test.go`

**Interfaces:**
- Produces: `func (d *Drawer) DrawAll(ctx context.Context, dir string, specs []Spec, scenes map[string]string, limit int, onProgress func(done, total int)) []Result` — at most 2 drawings at once; specs past `limit` return `Failed` with `Reason: "Vượt số hình tối đa"` without calling Claude; results in spec order.
- Produces: `func (s *Script) WithArtworkReplaced(name, replacement string) ([]byte, error)` — every `{"type":"artwork","name":name}` layer in every slide gets `replacement`; `replacement == ""` removes those layers. Key order and other fields preserved. No layer found → the input bytes unchanged.
- Produces: `func ApplyResults(script []byte, notes scriptmodel.Notes, results []Result) ([]byte, scriptmodel.Notes, error)` in `batch.go` — fallback/removal for each failed result plus the note text from Global Constraints appended (with a space) to each affected slide's note.

- [ ] **Step 1: Tests**: `TestDrawAllParallelTwo` (fake Claude sleeps; max concurrent == 2), `TestDrawAllLimit` (limit 1 of 3 → 2 over-limit, only 1 Claude call), `TestWithArtworkReplaced` (two slides use `x` → both replaced; order preserved), `TestWithArtworkRemoved`, `TestApplyResultsNotes` (both slides of a shared failed artwork get the note; success leaves the script unchanged).
- [ ] **Step 2: Run** → FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./...` → pass.
- [ ] **Step 5: Commit** `feat(artgen): draw artworks two at a time and fall back in the script`.

### Task 4: Script generation asks for new artwork and draws it

**Files:**
- Modify: `internal/scriptgen/prompt.go`, `internal/scriptgen/claude.go` (`Output.NewArtwork`), `internal/scriptgen/generate.go` (`Prepare` hook), `internal/scriptgen/contract.go` (`LoadArtworkCatalog`), `internal/store/videos.go` (`StatusDrawingArtwork`), `internal/service/create.go`, `internal/service/edit.go` (chat path), `internal/service/dto.go`, `frontend/src/components/StatusBadge.tsx`, `frontend/src/components/RenderProgress.tsx` (or wherever script progress is shown)
- Test: `internal/scriptgen/scriptgen_test.go`, `internal/service/service_test.go`

**Interfaces:**
- Consumes: `artgen.Spec`, `artgen.Drawer.DrawAll`, `artgen.ApplyResults` (Tasks 2–3).
- Produces: `scriptgen.Output.NewArtwork []artgen.Spec` (`json:"new_artwork"`, fields `name,title,brief,plane,size,motion,slides,fallback`); `func LoadArtworkCatalog(videoRepo string) (string, error)` — one line per theme artwork: `name — title — description`; `Generator.Catalog string`; `Generator.Prepare func(ctx context.Context, out *Output) error` called after each Claude reply and before `validate` (nil = skip).
- Produces: `store.StatusDrawingArtwork Status = "DRAWING_ARTWORK"`; `StatusDetail` = `Đang vẽ hình k/N`.
- Prompt changes (`rules`): `"schema_version": "2.5"`; the ARTWORK CATALOG section is sent after the CONTRACT; replace the "closest layers" rule with: use catalog artwork when it truly fits; when "Hình ảnh" names a specific object, building or incident the catalog lacks, add it to `new_artwork` (fields as above, `brief` in English, `title` in Vietnamese, `fallback` a catalog name or null, at most the limit given) and use its `name` in an `artwork` layer; generic things (torches, clouds, flags) reuse the catalog. Keep the "cần ảnh thật"/`photo_queries` rules unchanged.
- Service `Prepare` (in `claudeJob`): drop specs whose name is invalid, duplicated, in the theme library, or already a file in the video's `artwork/` (an existing file counts as drawn); set status `DRAWING_ARTWORK`; `DrawAll` with `Settings.MaxNewArtwork`; `ApplyResults` into `out.Script`/`out.Notes`; set status back to `GENERATING_SCRIPT` before validate.

- [ ] **Step 1: Tests**: `TestPromptHasCatalogAndArtworkRules`, `TestPromptSchema25`, `TestExtractNewArtwork`, `TestGeneratePrepareRunsBeforeValidate` (order recorded), service: `TestCreateDrawsNewArtwork` (fake Claude returns script + 2 specs → 2 files, version 1 valid, status SCRIPT_REVIEW), `TestRepairRoundDoesNotRedraw` (validate fails once; second reply same specs → still 2 drawing runs total), `TestBadSpecsDropped` (theme name `throne`, duplicate, `Bad Name` → none drawn), `TestCancelWhileDrawing` (status back to the cancel status, nothing in `artwork/` except `.tmp`), `TestFallbackNoteSaved`.
- [ ] **Step 2: Run** → FAIL.
- [ ] **Step 3: Implement**; UI shows `statusDetail` for `DRAWING_ARTWORK` with the existing script-progress look and label "Đang vẽ hình".
- [ ] **Step 4: Run** `go test ./... && go vet ./... && wails generate module && (cd frontend && npm run build)` → pass.
- [ ] **Step 5: Commit** `feat: Claude lists missing artwork while writing the script and the app draws it`.

### Task 5: Artwork on the slide card and "Vẽ lại"

**Files:**
- Modify: `internal/service/dto.go` (`SlideDTO.Artwork`), `internal/service/query.go`, create `internal/service/artwork.go`, `app.go`, `frontend/src/components/ScriptReview.tsx`, `frontend/src/api.ts`, `frontend/wailsjs` (generated)
- Test: `internal/service/artwork_test.go`

**Interfaces:**
- Produces: `type ArtworkDTO struct { Name, Title, PreviewURL, Reason string; Failed bool }` (`json` camelCase); `SlideDTO.Artwork []ArtworkDTO` — for each `artwork` layer whose file is in the video's `artwork/`, plus failed entries from `artgen.ReadLog` for this slide.
- Produces: `func (s *Service) RedrawArtwork(videoID int64, name, feedback string) error` and `App.RedrawArtwork(id int64, name, feedback string) error`. Runs in the Claude queue like `Chat`: status `DRAWING_ARTWORK`; next free `<base>_N` name (`base` = name without a trailing `_<digits>`); `Draw` with the logged spec, `feedback`, `prev` = current file; on success a new version via `WithArtworkReplaced(name, newName)` (author `manual`, summary `Vẽ lại hình <title>`); on failure no version, status back, error shown. Refused unless the video is editable and in `SCRIPT_REVIEW`/`READY`/`FAILED` (Vietnamese error `Video đang bận, thử lại sau`).
- UI: under each slide card, small previews (`PreviewURL` via `/media/file/<id>/artwork/<name>.png`), title, a "Vẽ lại" button opening a one-line input "Góp ý (không bắt buộc)" + "Vẽ" button; failed ones show `Reason` in muted text.

- [ ] **Step 1: Tests**: `TestRedrawCreatesNewNameAndVersion` (`x` → `x_2.json`, old file untouched, new version names `x_2` in every slide), `TestRedrawOfRedrawIsX3`, `TestRedrawFailureNoVersion`, `TestRedrawRefusedWhileBusy`, `TestSlideArtworkDTO`.
- [ ] **Step 2: Run** → FAIL.
- [ ] **Step 3: Implement**, then `wails generate module`.
- [ ] **Step 4: Run** `go test ./... && go vet ./... && (cd frontend && npm run build)` → pass.
- [ ] **Step 5: Commit** `feat: show drawn artwork on slide cards and redraw with feedback`.

### Task 6: Picked photo appears in the slide; "Bỏ ảnh"

**Files:**
- Modify: `internal/scriptmodel/script.go` (two methods), `internal/photos/fetch.go` (`Ref.Prev`, `ShortCredit`), `internal/service/photos.go`, `app.go`, `frontend/src/components/ScriptReview.tsx`
- Test: `internal/scriptmodel/photo_scene_test.go`, `internal/service/photos_test.go`, `internal/photos/photos_test.go`

**Interfaces:**
- Produces: `func ShortCredit(c Candidate) string` (`Ảnh: <Tác giả> / Wikimedia, <Giấy phép>`, ≤ 80 runes, `…` when cut; unknown author → `không rõ tác giả`).
- Produces: `func (s *Script) WithSlidePhoto(id, file, credit string) (out []byte, prev json.RawMessage, err error)` — applies the photo-scene rules in Global Constraints and returns the slide's previous `scene`, `living`, `motion`, `particles`, `transition` as one JSON object; `func (s *Script) WithSlidePhotoRemoved(id string, prev json.RawMessage) ([]byte, error)` — puts those fields back (absent in `prev` → removed), leaves text/sources/claim alone. `schema_version` stays `"2.5"` on removal.
- `photos.Ref` gains `Prev json.RawMessage \`json:"prev,omitempty"\``.
- `PickPhoto` now: download → `WithSlideSource` → `WithSlidePhoto` (photo file relative to the video folder, `ShortCredit`) → one new version (summary `Thêm ảnh cho cảnh <id>`) → `AddRef` with `Prev` (when the slide already has a photo, keep the *first* `Prev`, so "Bỏ ảnh" returns to the drawn scene).
- Produces: `func (s *Service) RemovePhoto(videoID int64, slideID string) error`, `App.RemovePhoto`; new version (summary `Bỏ ảnh ở cảnh <id>`); the source stays cited; busy → `Video đang bận, thử lại sau`; no photo on that slide → `Cảnh này chưa có ảnh`.
- UI: slide card with a photo shows its thumbnail and a "Bỏ ảnh" button.

- [ ] **Step 1: Tests**: `TestWithSlidePhotoLayers` (template scene → only image layer; layers scene with `birds`,`clouds`,`drum` → `birds`,`clouds`,`image`; living/motion/particles set; schema 2.5), `TestWithSlidePhotoRemovedRoundTrip` (bytes equal to the original except `schema_version`), `TestShortCreditCut`, `TestPickPhotoPlacesImage` (version validates with fake python; layer `file` is relative and exists), `TestPickTwiceKeepsFirstPrev`, `TestRemovePhoto`, `TestRemovePhotoBusy`.
- [ ] **Step 2: Run** → FAIL.
- [ ] **Step 3: Implement**, `wails generate module`.
- [ ] **Step 4: Run** `go test ./... && go vet ./... && (cd frontend && npm run build)` → pass.
- [ ] **Step 5: Commit** `feat: a picked photo appears in its slide, with a way to remove it`.

### Task 7: The owner's own image

**Files:**
- Create: `internal/service/ownimage.go`; modify `app.go` (uses Wails `runtime.OpenFileDialog`, filters `*.png;*.jpg;*.jpeg`), `frontend/src/components/ScriptReview.tsx`
- Test: `internal/service/ownimage_test.go`

**Interfaces:**
- Produces: `func (s *Service) UseOwnImage(videoID int64, slideID, path, kind, credit string) error`; `App.ChooseOwnImage(id int64, slideID, kind, credit string) error` (opens the dialog, then calls the service; cancelled dialog → nil).
- Rules: `kind` is `photo` or `illustration`; `photo` requires a non-empty credit (`Ảnh thật cần ghi nguồn`); `illustration` on a `claim: true` slide → `Cảnh có dữ kiện lịch sử không dùng được tranh minh hoạ`; the file is copied to `photos/<sha256>.<ext>` (atomic, skip if present); scene edit via `WithSlidePhoto` with the layer's `kind` set (and `fit: "fill"` for `illustration`); `AddRef` with `Prev` like Task 6, so "Bỏ ảnh" works too. Owner photos are not added to `sources` automatically.
- UI: in the photo panel, "Dùng ảnh của tôi" → choose kind (Ảnh thật / Tranh minh hoạ) + credit input → dialog.
- `scriptmodel.WithSlidePhoto` gains the kind/fit choice: make it `WithSlideImage(id, file, kind, fit, credit string)` and keep `WithSlidePhoto` as the `photo`/`frame` shorthand.

- [ ] **Step 1: Tests**: `TestOwnPhotoNeedsCredit`, `TestOwnIllustrationRefusedOnClaim`, `TestOwnIllustrationFill`, `TestOwnImageCopiedOnce`.
- [ ] **Step 2: Run** → FAIL.
- [ ] **Step 3: Implement**, `wails generate module`.
- [ ] **Step 4: Run** `go test ./... && go vet ./... && (cd frontend && npm run build)` → pass.
- [ ] **Step 5: Commit** `feat: use the owner's own photo or illustration on a slide`.

### Task 8: Imported finals bring their artwork

**Files:**
- Modify: `internal/library/scan.go` (`Candidate.ArtworkDir`), `internal/service/recover.go` (`addFinal`, `refreshFromFinal`)
- Test: `internal/library/*_test.go`, `internal/service/service_test.go`

**Interfaces:**
- `library.Candidate.ArtworkDir string` = `final/<name>/artwork` when it exists, else `""`.
- Before saving the imported script version, copy each valid `*.json` from `ArtworkDir` into `videos/<slug>/artwork/` (read-only on the sibling repo): missing → copy (atomic); present with identical bytes → skip; present with different bytes → do not overwrite, and save the version anyway with summary suffix ` (hình <name> khác bản đã có, giữ bản cũ)`.

- [ ] **Step 1: Tests**: `TestImportCopiesArtwork` (imported version validates with fake python), `TestRefreshKeepsDifferentArtwork`, `TestCandidateArtworkDir`.
- [ ] **Step 2: Run** → FAIL. **Step 3: Implement.** **Step 4: Run** `go test ./... && go vet ./...` → pass.
- [ ] **Step 5: Commit** `feat: imported finals bring their per-video artwork`.

### Task 9: Merge M14, sample video, owner check (owner-gated)

Controller task, not a subagent dispatch.

- [ ] **Step 1:** Ask the owner before merging `claude/m14-script-artwork` into make-video-free `develop` (main checkout is on `develop`). After the yes: `git merge --no-ff`, full make-video-free test suite on `develop`.
- [ ] **Step 2:** `wails build` (or restart `wails dev`) of this branch; Doctor shows the artwork check green.
- [ ] **Step 3:** Create one video end to end from a real scene text the owner chooses (real `claude`, real render), pick one photo on one slide. Check: new artwork files exist, versions validate, the photo shows in its frame with credit.
- [ ] **Step 4:** Show the owner the drawn artwork previews (4–6) and the sample video; record their verdict in the ledger. Style problems → prompt/example changes in `internal/artgen/prompt.go`, re-run, re-show.
- [ ] **Step 5:** Ask the owner whether to merge this branch into the app's main branch.
