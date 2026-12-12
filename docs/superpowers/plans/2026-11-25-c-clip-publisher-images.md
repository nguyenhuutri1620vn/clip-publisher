> **SUPERSEDED 2026-11-26:** the owner dropped local AI images. Do not execute. See `docs/superpowers/specs/2026-11-26-claude-drawn-artwork-design.md` and plans `2026-11-26-d-…` / `2026-11-26-e-…`.

# Plan C — clip-publisher: image briefs, image fetching, scripts with images, review UI

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** After Claude writes a script, clip-publisher fetches a real photo (Wikimedia Commons) or generates an AI illustration (imagekit) for each slide that needs one. It then splits AI images into depth planes and writes a new script version using the M13 `image` layer, living slides and connecting motions. The owner can swap any slide's image on the review screen.

**Architecture:**
- **Claude's output:** gains `images` (one brief per slide), stored as `images.vN.json` next to the notes.
- **`internal/imagesource/commons`:** searches and downloads licensed photos over `net/http`.
- **`internal/scenebuild`:** a pure function that rewrites a script from briefs and resolved assets.
- **`internal/service/images.go`:** a per-video job on `renderQ` with a new status `FETCHING_IMAGES`, built on Plan B's `internal/imagekit`.
- **The UI:** shows thumbnails and swap buttons on each slide card.

**Tech Stack:** Go 1.23 (stdlib `net/http`, `encoding/json`, `crypto/sha256`), Wails v2.9.2, React/TS. No new modules or packages.

**Spec:** `docs/superpowers/specs/2026-11-25-scene-images-living-design.md` §5.3, §5.4, §5.6, §5.7, §6 steps 3–6, and §9 (including the planning notes). It depends on **Plan A** (make-video-free branch `claude/m13-image-layer`: schema 2.5, `image` layer fields `file/kind/fit/focus/planes/credit`, motions `continue`/`push_in`, transitions `zoomthrough`/`depthfade`, particle arrays, `planes` only with `fit: fill`, and `continue`/`push_in` only on `living` slides) and on **Plan B** (`internal/imagekit`: `GenCmd`, `DepthCmd`, `Run[T]`, `DoctorOut`, `Style()`; all imagekit work runs on `s.renderQ`).

## Global Constraints

- CLAUDE.md rules:
  - never overwrite a version or an image (write atomically, use content-hashed names, refuse existing paths);
  - no shell;
  - user-visible errors in Vietnamese;
  - one heavy job at a time (image jobs on `s.renderQ`);
  - never remove `[CẦN KIỂM TRA` or `claim`;
  - Claude CLI returns text only.
- **An AI illustration never goes on a slide with `claim: true`.** For such a slide, a failed photo search falls back to `drawn`, never to `ai`.
- **Licences:**
  - accept only Commons images whose `extmetadata.LicenseShortName` normalises to `Public domain`, `PD*`, `CC0`, `CC BY <ver>` or `CC BY-SA <ver>`;
  - reject anything containing `NC` or `ND`, and anything with no licence;
  - reject MIME types other than `image/jpeg` and `image/png`;
  - reject images whose short side is under 768 px.
- **Commons requests:**
  - endpoint `https://commons.wikimedia.org/w/api.php`;
  - `User-Agent: clip-publisher/1.0 (desktop app)` (generic, no personal data);
  - 15 s timeout per request;
  - at most 5 candidates per slide;
  - downloads use `iiurlwidth=1600` thumbnails.
- **AI image generation:**
  - size 1360×1088;
  - seed = first 8 bytes of `sha256(slug + "/" + slideID + "/" + attempt)` as an int64 masked to 31 bits;
  - chain strength from Settings `ChainStrength` (default 0.55);
  - prompt = `brief.ai_prompt + ", " + imagekit.Style()`.
- **Workspace layout per video** (all paths in the script are relative to the video folder):
  - `images/photo/<slide>-<sha8>.<ext>`
  - `images/ai/<slide>-<sha8>.png`
  - `images/ai/<slide>-<sha8>.far|mid|near.png`
  - `images/user/<sha8>.<ext>`
  - `images.vN.json`
- **Overlay layers** kept on AI slides: only `birds`, `clouds`, `lanterns`, each with an explicit `"plane": "near"`. Photo slides keep no drawn layers.
- **The images feature is on only when the make-video-free contract supports schema 2.5**, detected by the line `**A.8` in `docs/raw_requirement.md`, which plan A adds. When it is off, the app behaves exactly as today.

## Review Focus

1. **Every Commons search fails** (offline, timeout, HTTP 5xx). Photo slides fall back as the claim rule says, the job still finishes, and each such card shows "Không tìm được ảnh thật (lỗi mạng)". The video is not FAILED. → Task 4 test `TestFetchImagesOfflineFallsBack`.
2. **The app closes during `FETCHING_IMAGES`.** On restart the video is FAILED "Bị gián đoạn…" with Retry. Retry re-runs only the slides missing an asset; images already on disk are reused, never regenerated. → Task 4 test `TestRecoverInterruptedImages`, `TestRetryReusesExistingAssets`.
3. **A chat edit changes only slide 3's text.** No image is refetched or regenerated, and only slides whose brief JSON changed get new assets. → Task 6 test `TestChatEditReusesUnchangedImages`.
4. **Claude returns briefs for slide ids that do not exist, or omits `images`.** Unknown ids are ignored with a log line, missing briefs mean `drawn`, and nothing crashes. → Task 1 test `TestBriefsUnknownAndMissing`.
5. **A Commons file name or author with HTML, quotes or Vietnamese diacritics.** The HTML is stripped, the credit is ≤ 80 chars (truncated with "…"), and the `sources` text is valid JSON. → Task 2 test `TestCandidateMetadataCleaned`, Task 3 test `TestCreditTruncatedTo80`.

---

### Task 1: Image briefs from Claude, stored per version

**Files:**
- Create: `internal/scriptmodel/images.go`. It holds the `Brief` and `ImagesFile` types, `ParseImages`, and the helper `BriefsChanged`.
- Modify:
  - `internal/scriptgen/claude.go`: `Output` gains `Images map[string]scriptmodel.Brief` (`json:"images"`).
  - `internal/scriptgen/prompt.go`: new rules block `imageRules`, added only when `Request.Images` is true; the `Request` field `Images bool` turns the feature on. The block also carries the brief of the current version, `CurrentImages`, when editing.
  - `internal/scriptgen/contract.go`: `SupportsImages(doc string) bool` returns true when `doc` contains the line prefix `**A.8`.
  - `internal/workspace/workspace.go`: `ImagesPath(dir string, n int) string` returns `images.v<n>.json`.
  - `internal/service/service.go`: `saveVersion` takes `images *scriptmodel.ImagesFile` (nil writes nothing), and every caller is updated.
- Test: `internal/scriptmodel/images_test.go`, `internal/scriptgen/scriptgen_test.go`

**Interfaces:**
- Produces:
  - `type Brief struct { Source string /* "photo"|"ai"|"drawn" */; PhotoQueries []string; AIPrompt string; FocusHint string; Chain bool; Particles []string }`, with JSON keys `source`, `photo_queries`, `ai_prompt`, `focus_hint`, `chain` and `particles`.
  - `type Asset struct { Source string; File string; Planes map[string]string; Seed int64; Credit string; SourceText string; License string; URL string; Candidates []Candidate; Chosen int; Note string }`.
    - `Source` is the resolved value: `photo`, `ai` or `drawn`.
    - `File` and the plane paths are relative to the video directory.
  - `type Candidate struct { Title, Author, License, URL, ThumbURL, Mime string; Width, Height int }` (also used by Task 2).
  - `type ImagesFile struct { Briefs map[string]Brief; Assets map[string]Asset }`, with JSON keys `briefs` and `assets`.
  - `func ParseImages(data []byte) (ImagesFile, error)`. Empty input gives an empty file with non-nil maps.
  - `func BriefsChanged(old, new map[string]Brief) map[string]bool` compares each slide's brief with canonical JSON.
- `imageRules` text. Adapt the wording, but keep every rule:
  - Return `"images": {"<slide id>": {...}}` for every slide.
  - Use `source` `photo` for real artefacts, sites and documents, with 1–3 `photo_queries` in Vietnamese and English.
  - Use `ai` for re-enacted scenes, with an English `ai_prompt` describing the subject only (no style words), no text and no real-person likeness.
  - Use `drawn` when the drawn catalog fits.
  - Never use `ai` on a slide with `"claim": true`.
  - `chain: true` when this slide continues the previous slide's place or moment.
  - `particles` is optional, with at most 2 values from the CONTRACT.
  - When editing, keep the briefs of slides the instruction does not concern byte-identical.

- [ ] **Step 1: Write failing tests:**
  - `TestParseImagesRoundTrip`, and `TestParseImagesEmpty` (non-nil maps).
  - `TestBriefsChanged`: only the slide whose `ai_prompt` changed is true. A slide added to the new map is true; a slide removed is absent.
  - `TestPromptHasImageRulesOnlyWhenEnabled`: `BuildPrompt` contains `"images"` and `never use "ai" on a slide with "claim": true` (or your exact phrase, asserted verbatim) only when `Request.Images`.
  - `TestSupportsImages`: a doc with `**A.8 Images` gives true; without it, false.
  - `TestBriefsUnknownAndMissing`: the fake claude returns `images` with an unknown id and without one real slide. `Generate` succeeds, and `Output.Images` keeps the unknown id (the service filters it in Task 4).
  - `TestSaveVersionWritesImagesFile` (service): `saveVersion` with non-nil images writes `images.v1.json` atomically; with nil it writes no file.
- [ ] **Step 2: Run** `go test ./internal/scriptmodel/ ./internal/scriptgen/ ./internal/service/`. Expected: FAIL.
- [ ] **Step 3: Implement.** Update `testdata/fakes/fake_claude.sh` only by adding an env-selected variant that returns `images`; keep its default output unchanged.
- [ ] **Step 4: Run** `go test ./... && go vet ./...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(scriptgen): per-slide image briefs from Claude`.

### Task 2: Wikimedia Commons client

**Files:**
- Create: `internal/imagesource/commons/commons.go`, `internal/imagesource/commons/commons_test.go`, `internal/imagesource/commons/testdata/search.json`, `internal/imagesource/commons/testdata/imageinfo.json` (realistic API responses written by hand, including one NC licence, one ND licence, one SVG, one 600 px image, one CC BY-SA 4.0 and one public-domain image)
- Modify: `internal/store/schema.sql` + `internal/store/` adds the table `commons_cache(query TEXT PRIMARY KEY, body TEXT NOT NULL, fetched_at TEXT NOT NULL)` with methods `CommonsCacheGet(query) (string, bool, error)` and `CommonsCachePut(query, body string) error`. Follow the existing migration pattern in `store.go`.

**Interfaces:**
- Produces:
  - `type Client struct { BaseURL string; HTTP *http.Client; Cache Cache }` with `type Cache interface { Get(q string) (string, bool, error); Put(q, body string) error }`.
  - `func New(cache Cache) *Client` uses the production base URL and a 15 s timeout.
  - `func (c *Client) Search(ctx context.Context, query string, limit int) ([]scriptmodel.Candidate, error)`.
    - It makes one `generator=search&gsrsearch=<query>&gsrnamespace=6&gsrlimit=20&prop=imageinfo&iiprop=url|size|mime|extmetadata&iiurlwidth=1600&format=json` call.
    - It filters per the Global Constraints and keeps the API order, returning ≤ `limit` candidates.
    - It caches the raw response body by query.
  - `func (c *Client) Download(ctx context.Context, cand scriptmodel.Candidate, dir, slideID string) (rel string, err error)` fetches `ThumbURL`, verifies the PNG/JPEG magic bytes, and writes `images/photo/<slide>-<sha8 of bytes>.<ext>` atomically. It returns the path relative to `dir` and is a no-op if the same file already exists.
  - `func Credit(c scriptmodel.Candidate) string` returns `"Ảnh: <Author> / Wikimedia, <License>"`, truncated to 80 runes with "…".
  - `func SourceText(c scriptmodel.Candidate) string` returns `"<Author>, <Title>, Wikimedia Commons, <License>, <URL>"`.
  - Author and title are HTML-stripped (`golang.org/x/net/html` is **not** allowed; use a small tag-stripping loop plus `html.UnescapeString` from stdlib), and whitespace is collapsed. The `File:` prefix and the extension are dropped from the title.

- [ ] **Step 1: Write failing tests** with `httptest.Server` serving the fixtures:
  - `TestSearchFiltersLicencesAndSizes`: only the public-domain and BY-SA candidates remain, in API order.
  - `TestSearchUsesCache`: the second call makes no HTTP request (the server counts hits).
  - `TestSearchHTTPErrorIsError`: 500 → an error (not an empty slice).
  - `TestDownloadWritesHashedFileOnce`: downloading twice writes one file, with the same rel path.
  - `TestDownloadRejectsNonImage`: HTML bytes → an error, and no file.
  - `TestCandidateMetadataCleaned`: the author `<a href="x">Nguyễn &amp; Co</a>` gives `Nguyễn & Co`.
  - `TestUserAgentGeneric`: the server sees exactly `clip-publisher/1.0 (desktop app)`.
- [ ] **Step 2: Run** `go test ./internal/imagesource/... ./internal/store/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./... && go vet ./...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(images): Wikimedia Commons search and download`.

### Task 3: Scene builder (pure script rewrite)

**Files:**
- Create: `internal/scenebuild/build.go`, `internal/scenebuild/build_test.go`, `internal/scenebuild/testdata/script.json` (a 2.2 drawn script with 6 slides: a template slide, a layer slide with `birds`+`hills`, a `claim` slide, and three plain slides)
- Uses `internal/scriptmodel` ordered-JSON helpers (read `ordered.go` and copy its approach for key order; do not reorder untouched keys).

**Interfaces:**
- Consumes: `scriptmodel.ImagesFile` (`Briefs`, `Assets`).
- Produces: `func Build(script []byte, img scriptmodel.ImagesFile) (out []byte, notes map[string]string, err error)`. `notes` holds the Vietnamese per-slide notes to append.

Rules (exact):
1. `schema_version` becomes `"2.5"` only if at least one slide gets an image; otherwise the input is returned unchanged.
2. For each slide whose asset `Source` is `photo` or `ai`:
   - **Replace `scene`** with `{"layers":[<image layer>, …overlays]}`.
     - Photo: `{"type":"image","file":<File>,"kind":"photo","fit":"frame","credit":<Credit>}`.
     - AI: `{"type":"image","file":<File>,"kind":"illustration","fit":"fill","planes":{"far":…,"mid":…,"near":…}}`. When an AI asset has no planes (the depth step failed), omit `planes`.
     - **Overlays (AI only):** the slide's previous `birds`/`clouds`/`lanterns` layers, in their previous order, each with `"plane":"near"`. Template scenes have none.
   - **`sources`:** append `SourceText` for photos (deduplicated by exact text), and add its index to the slide's `source` (convert a single int to an array when needed).
   - **`living`:** set `"living": true`.
   - **`motion` (one run of consecutive image slides; `i` = position in the run):**
     - `i == 0`: keep a `pan_*` motion; otherwise `push_in`.
     - `i > 0`: if the previous slide's resolved motion is `pan_*` or `continue`, use `continue`; otherwise alternate `push_in` (even `i`) and `zoom_out` (odd `i`).
   - **`transition`, when the previous slide also has an image:** `zoomthrough` if `brief.Chain`, else `depthfade`. Otherwise keep the existing transition.
   - **`particles`:** `brief.Particles` when non-empty; else `["dust"]` for a photo and `["mist"]` for AI.
3. **A slide with `claim: true` whose asset is `ai` is a bug in the caller.** `Build` returns an error `ai image on claim slide <id>` and never writes it.
4. Slides with `drawn` (or no asset) are byte-identical in the output, apart from the shared `schema_version`.
5. **Notes:**
   - photo → `"Ảnh thật: <Credit>"`, plus `" — giấy phép chia sẻ tương tự (BY-SA)"` when the licence contains `BY-SA`;
   - ai → `"Ảnh minh hoạ AI (seed <Seed>)"`;
   - a fallback → `Asset.Note`.

- [ ] **Step 1: Write failing tests:**
  - `TestBuildNoImagesUnchanged`.
  - `TestBuildPhotoSlide`: the exact layer JSON, `living: true`, `particles: ["dust"]`, the source appended and indexed.
  - `TestBuildAISlideWithOverlays`: the image layer first, then `birds` with `"plane":"near"`; `hills` is dropped.
  - `TestBuildAIWithoutPlanes`: no `planes` key.
  - `TestMotionRun`: three AI slides after a `pan_left` first → `pan_left`, `continue`, `continue`. With the first slide `zoom_in` → `push_in`, `zoom_out`, `push_in`.
  - `TestTransitionChainVsDepthfade`.
  - `TestClaimWithAIErrors`.
  - `TestDrawnSlidesByteIdentical`.
  - `TestKeyOrderPreserved`: an untouched slide's key order is the same as the input's.
  - `TestCreditTruncatedTo80` (via `commons.Credit`, or the credit passed through unchanged; assert the layer's `credit` ≤ 80 runes).
  - `TestSourcesDeduplicated`.
- [ ] **Step 2: Run** `go test ./internal/scenebuild/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./... && go vet ./...`. Expected: PASS. Then validate the builder output against the Plan A renderer once by hand:
  ```bash
  ~/Documents/Code/make-video-free/.venv/bin/python -m history_shorts validate --script <tmp>/script.json
  ```
  Run it from `~/Documents/Code/make-video-free/.claude/worktrees/m13-image-layer`, with tiny PNGs written next to the script. Expected: no errors. Paste the output in the report.
- [ ] **Step 5: Commit** `feat(images): build scripts with image layers and connected motion`.

### Task 4: The image job (`FETCHING_IMAGES`)

**Files:**
- Create: `internal/service/images.go`, `internal/service/images_test.go`, `testdata/fakes/fake_commons.go` is **not** used. Tests use an `httptest` server and set `Deps.CommonsBaseURL`.
- Modify:
  - `internal/store/videos.go`: `StatusFetchingImages Status = "FETCHING_IMAGES"`.
  - `internal/service/service.go`: `Deps.CommonsBaseURL string` (empty means production); `isBusy` includes the new status.
  - `internal/service/create.go`: after a successful `claudeJob`, when the feature is on and `out.Images` is non-empty, call `s.startImages(videoID)` instead of setting `SCRIPT_REVIEW`.
  - `internal/service/recover.go`: the new status is treated like `RENDERING` on restart.
  - `internal/service/render.go` `Retry`: a FAILED video whose detail starts with `"Lấy ảnh"` re-runs `startImages`.
  - `internal/service/dto.go`: the progress DTO step names.

**Interfaces:**
- Consumes:
  - `commons.Client`;
  - `imagekit.GenCmd`/`DepthCmd`/`Run`/`DoctorCmd`;
  - `scenebuild.Build`;
  - `scriptmodel.ImagesFile`/`BriefsChanged`;
  - `s.saveVersion(..., images)`;
  - `s.validate`.
- Produces:
  - `func (s *Service) startImages(videoID int64)`: enqueues `imagesJob` on `s.renderQ` with key `renderKey(id)`, sets the status `FETCHING_IMAGES`, and publishes progress as `ProgressDTO{Step: "Ảnh", K, N}`.
  - `func (s *Service) imagesJob(ctx context.Context, videoID int64, only map[string]bool) error`, where `only == nil` means every slide.

Algorithm (exact order):
1. Load the current version: script, notes and images file (briefs from that version's `images.vN.json`). Drop briefs for unknown slide ids. A slide with no brief is `drawn`.
2. Check `imagekit doctor` once. If the models are not ready, every `ai` brief resolves to `drawn` with the note `"Chưa tải model ảnh — dùng hình vẽ"`.
3. For each slide in script order that is in `only` (or all):
   - **`photo`:** try each query → `Search(limit 5)` → the first candidate → `Download`. On success the asset is `photo`, with `Candidates` saved and `Chosen` 0. On no result or an error:
     - a `claim` slide → `drawn` with the note `"Không tìm được ảnh thật (<lý do>) — dùng hình vẽ"`;
     - otherwise → treat it as `ai` with the brief's `photo_queries[0]` as the prompt when `ai_prompt` is empty.
     - `<lý do>` is `lỗi mạng` for network errors and `không có kết quả phù hợp` for empty results.
   - **`ai`:** `gen` with the seed rule (attempt 0). Its `Init` is the previous slide's AI file if `brief.Chain` and the previous slide's asset is `ai`. Then `depth`. A gen error makes the slide `drawn` with `Note` = the error text. A depth error keeps the image without planes.
   - Reuse: if the previous version's asset for this slide exists on disk and its brief is unchanged, copy the asset record without running anything.
   - Progress `K/N` counts the slides in `only`.
4. `scenebuild.Build` → validate → `saveVersion(author "images", summary "Thêm ảnh cho N cảnh", images)`, with the notes merged (Build's notes are appended to the existing note text with `"\n"`).
5. Validation errors → save the version anyway (as `claudeJob` does for Claude's last attempt), then FAILED with `"Lấy ảnh: script có ảnh không hợp lệ"` plus the first error.
6. Done → `SCRIPT_REVIEW`. Cancel → `SCRIPT_REVIEW` with `"Đã huỷ lấy ảnh"`. The version without images stays current.

- [ ] **Step 1: Write failing tests**, using the fake runner pattern of `service_test.go`, `fake_imagekit.sh` from Plan B, `fake_python.sh` for validate, and httptest for Commons:
  - `TestCreateRunsImagesAfterScript`: the fake claude with briefs (photo, ai, drawn) → final status SCRIPT_REVIEW. Versions v1 (claude) and v2 (images) exist; `images.v2.json` has the 3 resolved assets; and the v2 script contains an `"type":"image"` layer for the 2 slides.
  - `TestFeatureOffNoImageJob`: a contract without `**A.8` → only v1, and the status goes straight to SCRIPT_REVIEW.
  - `TestClaimPhotoMissFallsBackToDrawn`: Commons returns nothing for a claim slide → asset `drawn` with the note containing `Không tìm được ảnh thật`, and **no** `gen` call (the fake records its argv).
  - `TestFetchImagesOfflineFallsBack`: the Commons server is closed → the job finishes in SCRIPT_REVIEW, and the non-claim photo slide becomes `ai`.
  - `TestModelsMissingAIBecomesDrawn`: `FAKE_IMAGEKIT_NOMODEL=1` → AI slides become `drawn` with the note `Chưa tải model ảnh`.
  - `TestChainUsesPreviousImage`: two AI slides, the second with `chain: true` → the second gen argv has `--init <first file>`.
  - `TestImagesJobSerialisedWithRender`: render and images jobs never overlap (the same recording fake as Plan B).
  - `TestRecoverInterruptedImages`: the status `FETCHING_IMAGES` at startup → FAILED with `Bị gián đoạn`.
  - `TestRetryReusesExistingAssets`: a retry after one slide was done → `gen` is not called again for that slide.
- [ ] **Step 2: Run** `go test ./internal/service/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./... && go vet ./...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(images): fetch photos and generate illustrations after script generation`.

### Task 5: Swap a slide's image

**Files:**
- Create: `internal/service/images_swap.go`, with tests in `internal/service/images_test.go`
- Modify: `app.go` (bound methods; `ChooseOwnImage` opens `runtime.OpenFileDialog` with filters `*.jpg;*.jpeg;*.png`), `wails generate module`

**Interfaces:**
- Produces: `func (s *Service) SwapImage(videoID int64, slideID string, action string, arg string) error`, where `action` is one of:
  - `next_photo`: the next entry in `Candidates` (wrapping). Download it, then rebuild.
  - `regen_ai`: attempt = the previous attempt + 1 (stored as `Seed`'s attempt counter in the asset; add `Attempt int` to `Asset`). Then gen + depth. **Refused on a claim slide** with `"Cảnh có khẳng định sự thật — không dùng ảnh AI"`.
  - `use_drawn`: the slide reverts to the scene of the latest version authored `claude` or `manual` (look back through the versions).
  - `use_file`: `arg` is an absolute path chosen by the owner. Copy it to `images/user/<sha8>.<ext>` and make it a photo with credit `"Ảnh: chủ kênh"`, `fit: frame`, and no sources entry.

  Each action creates a new version (author `images`) through `scenebuild.Build` + validate. `next_photo`/`regen_ai` run as a job on `s.renderQ`, with status `FETCHING_IMAGES` while running. `use_drawn`/`use_file` run inline.
- `app.go`: `SwapImage(videoID int64, slideID, action string) error` and `ChooseOwnImage(videoID int64, slideID string) error` (dialog → `SwapImage(..., "use_file", path)`; a cancelled dialog is a no-op).

- [ ] **Step 1: Write failing tests:**
  - `TestSwapNextPhotoWraps`.
  - `TestSwapRegenAINewSeed`: the seed differs from the previous one and the version count goes up by 1.
  - `TestSwapRegenAIRefusedOnClaim`.
  - `TestSwapUseDrawnRestoresClaudeScene`.
  - `TestSwapUseFileCopiesAndCredits`: the source file is untouched, and the copy is under `images/user/`.
  - `TestSwapNeverOverwritesImages`: regenerating twice → both files exist.
- [ ] **Step 2: Run** `go test ./internal/service/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./... && go vet ./...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(images): swap a slide's image from the review screen`.

### Task 6: Chat edits keep unchanged images

**Files:**
- Modify: `internal/service/edit.go` and `create.go`.
  - `Chat` sends `CurrentImages` (the current version's briefs) in the request.
  - After a successful chat, `claudeJob` compares the new briefs with the current ones (`BriefsChanged`) and with the slide text. It then starts `imagesJob(only = changed slides)`, and carries the unchanged assets over.
  - If nothing changed, it rebuilds directly from the carried assets, with no job.
- Test: `internal/service/images_test.go`

- [ ] **Step 1: Write failing tests:**
  - `TestChatEditReusesUnchangedImages`: a chat that changes only slide 3's narration → no `gen`/`depth`/HTTP calls, and the new version still has the image layers of every slide.
  - `TestChatEditChangedBriefRefetchesOnlyThatSlide`.
- [ ] **Step 2: Run.** Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./... && go vet ./...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(images): chat edits only refetch changed slides`.

### Task 7: Review UI and progress

**Files:**
- Modify:
  - `internal/service/dto.go` and `query.go`: the slide DTO gains `Image *ImageDTO{ Source, ThumbURL (media.FileURL(videoID, File)), Credit, License, Note, CanNextPhoto, CanRegenAI }`.
  - `frontend/src/components/ScriptReview.tsx`. Each slide card shows:
    - a 160 px thumbnail;
    - a badge: "Ảnh thật" (green), "Ảnh minh hoạ AI" (amber, always visible), or "Hình vẽ";
    - the credit line;
    - a BY-SA note when the licence contains BY-SA;
    - buttons "Ảnh khác" (only `CanNextPhoto`), "Tạo lại AI" (only `CanRegenAI`; hidden on claim slides), "Chọn ảnh của tôi", and "Dùng hình vẽ".
  - `RenderProgress.tsx` and `StatusBadge.tsx`: the status `FETCHING_IMAGES` shows "Đang lấy ảnh k/N" and a Huỷ button (the existing Cancel works through `renderKey`).
  - `frontend/src/api.ts`: the bindings.
- Test: Go DTO test `TestSlideDTOImage`; then `cd frontend && npm run build`.

- [ ] **Step 1: Write the failing Go test** `TestSlideDTOImage`: a version with an AI asset gives `Source "ai"` and `CanRegenAI` true; on a claim slide it gives false; the ThumbURL starts with `/media/file/`.
- [ ] **Step 2: Run** `go test ./internal/service/`. Expected: FAIL.
- [ ] **Step 3: Implement** the DTO and UI, then run `wails generate module`.
- [ ] **Step 4: Run** `go test ./... && go vet ./... && (cd frontend && npm run build)`. Expected: PASS. Then start `wails dev` with a workspace copy whose video has an images version, and take a screenshot of the review screen for the report.
- [ ] **Step 5: Commit** `feat(ui): image thumbnails, badges and swap buttons on slide cards`.

### Task 8: Go live and the end-to-end video (owner-gated)

**These steps change things outside this worktree: the controller must ask the owner before each of steps 1, 2 and 4.**

- [ ] **Step 1 (ask first):** In `~/Documents/Code/make-video-free`, merge `claude/m13-image-layer` into `develop` (a `--no-ff` merge in a worktree on `develop`, or via the owner's usual flow). Do not push.
- [ ] **Step 2 (ask first):**
  - Check that the main checkout `~/Documents/Code/make-video-free` is clean (`git status --porcelain` empty).
  - Run `git switch develop` there.
  - Verify with `.venv/bin/python -m history_shorts validate --script examples/hai_ba_trung/script.json`.
  - Never touch `final/` or `output/`.
- [ ] **Step 3:** Update clip-publisher docs:
  - `CLAUDE.md` rule 1: allow edits to make-video-free **code and spec** on a separate branch with the owner's go-ahead (keep the `final/` trash exception and never touching `output/`/voices). Add a row for imagekit to the project table.
  - `docs/prd.md` C5: network allowed for Wikimedia Commons and the one-time model download.
  - `docs/prd.md` §9: point to the design doc.

  Commit `docs: allow image features (network for Commons, make-video-free edits)`.
- [ ] **Step 4 (ask first; needs the models from Plan B):** In the app, create a video from the owner's Hai Bà Trưng scene text. Let images run, review it, render it, and show the owner the mp4 plus the review screenshot. Report the render time, image time, and any slide that fell back.
