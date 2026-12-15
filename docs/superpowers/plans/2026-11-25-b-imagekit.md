> **SUPERSEDED 2026-11-26:** the owner dropped local AI images. Do not execute. See `docs/superpowers/specs/2026-11-26-claude-drawn-artwork-design.md` and plans `2026-11-26-d-…` / `2026-11-26-e-…`.

# Plan B — imagekit: local AI images and depth planes for clip-publisher

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give clip-publisher a local tool that (1) generates a lacquer-style illustration with FLUX.1-schnell via mflux, and (2) splits any image into far/mid/near RGBA planes with Depth Anything V2 Small. The app calls the tool without a shell and shows its progress.

**Architecture:** A small Python package `tools/imagekit` with its own venv, and the CLI `imagekit {fetch,gen,depth,doctor}`. It speaks a line protocol on stdout (`@step`, `@out`, `@error`). A Go package `internal/imagekit` builds the commands, runs them through `runner.Runner`, and parses the protocol. Settings gains the tool path, Doctor gains a row, and the Settings screen gains a "Tải model ảnh" button. The lacquer style prompt is one embedded text file that both Go and the sample script read.

**Tech Stack:** Python 3.11 (`/opt/homebrew/bin/python3.11`), mflux (FLUX.1-schnell, Apache-2.0), torch + transformers (Depth Anything V2 **Small**, Apache-2.0), numpy, scipy, Pillow, pytest. Go 1.23, Wails v2.9.2, React/TS.

**Spec:** `docs/superpowers/specs/2026-11-25-scene-images-living-design.md` §3, §5.5, §6 step 2. Read `CLAUDE.md` first.

## Global Constraints

- Dependencies: only those named above, plus their own transitive deps (`huggingface_hub`, `safetensors`, …). The owner approved them with the spec (2026-11-25). Pin the exact versions that install cleanly in `tools/imagekit/requirements.lock` (`pip freeze`). No new Go modules and no new npm packages.
- **Depth model:** `depth-anything/Depth-Anything-V2-Small-hf` only. The Base and Large models are CC-BY-NC and must never be referenced.
- **Image model:** `black-forest-labs/FLUX.1-schnell` (not gated, Apache-2.0), 4-bit quantized, 4 steps. `FLUX.1-dev` must never be used (non-commercial licence).
- **No shell** (C4): Go uses `runner.Cmd{Name, Args}`, and Python uses `subprocess.run([...])` with `shell=False`.
- **Nothing is ever overwritten:** `gen` and `depth` refuse an existing output path (exit 2, `@error output exists: <path>`).
- **User-visible errors in Vietnamese** (Go side). Python messages are English, and Go maps them.
- **One heavy job at a time** (C6): every `fetch`, `gen` and `depth` run goes through the service's existing in-memory `renderQ` (a `jobs.Queue`), like a render.
- **Disk:** the model files live under `~/ClipPublisher/models/` (`flux-schnell-q4/`, about 9.6 GB after quantising) plus the Hugging Face cache. Quantising downloads the full FLUX weights once (about 33 GB in `~/.cache/huggingface`). The app never deletes that cache; after `fetch`, Settings shows the cache size and tells the owner they may clear it themselves.
- Automated tests never load a model or touch the network. Real-model tests are marked `@pytest.mark.model` and are skipped unless `IMAGEKIT_MODEL_TESTS=1`.

**Line protocol** (stdout, one per line; anything else is a free log line):

```
@step <name> <k>/<n>                         progress, e.g. "@step denoise 2/4"
@out {"kind":"gen","file":"/abs/x.png","seed":7,"width":1360,"height":1088}
@out {"kind":"depth","far":"/abs/far.png","mid":"/abs/mid.png","near":"/abs/near.png"}
@out {"kind":"doctor","flux":true,"depth":true,"flux_dir":"…","hf_cache_bytes":123}
@error <english message>                      then exit code 2
```

## Builder calls (report to owner)

1. **Disk use:** the peak is about 45 GB, not the "~10 GB" in the spec. The full weights are downloaded once in order to quantise them locally. Using a pre-quantised community repo would avoid this, but its provenance is unverified, so this plan does not use one.
2. **`gen` calls the `mflux-generate` CLI** from the same venv as a subprocess, rather than mflux's Python API, because the CLI flags are more stable across mflux versions. Task 3 pins the flags against the installed version.
3. **AI image size is 1360×1088 (5:4).** The visual region is 1080×860 (≈ 1.256:1), so 1360×1088 covers it with margin for living-slide travel. Both sides are multiples of 16, as FLUX needs. (The spec's "1088×1344 portrait" was wrong.)

## Review Focus

1. **Running `fetch` (or later `gen`) while a render is running.** The work goes through `renderQ` in order, and never loads a model next to a render in 16 GB of RAM. → Task 5 test `TestHeavyJobsQueueSerially`.
2. **The model is not downloaded yet and the owner clicks "Tạo lại AI".** The app shows a Vietnamese error pointing to Settings → "Tải model ảnh"; there is no Python traceback and the job does not hang. → Task 5 test `TestGenWithoutModelMapsError`, Task 3 test `test_gen_without_model_reports_error`.
3. **A cancelled `fetch` halfway through a multi-GB download.** The process group is killed and a partial `flux-schnell-q4/` is not treated as present. → Task 3 test `test_doctor_ignores_partial_model_dir` (fetch writes to `flux-schnell-q4.partial/`, then renames).
4. **A non-RGB input to `depth`** (CMYK/grayscale JPEG, or a 6000 px photo). It is converted to RGB and limited to a 2400 px long side, and the planes keep the input aspect ratio. → Task 2 test `test_depth_input_modes_and_size`.
5. **A uniform-depth image** (a flat painting or a map). The percentile thresholds collapse; the split must still give a full opaque far plane and empty or near-empty mid/near planes, never NaN. → Task 1 test `test_flat_depth_gives_far_only`.

---

### Task 1: Package skeleton and the plane splitter

**Files:**
- Create: `tools/imagekit/pyproject.toml` (name `imagekit`, script `imagekit = "imagekit.cli:main"`, optional extra `models = [mflux, torch, transformers]`, dev extra `pytest`), `tools/imagekit/README.md` (setup commands below), `tools/imagekit/imagekit/__init__.py`, `tools/imagekit/imagekit/split.py`, `tools/imagekit/imagekit/protocol.py`
- Test: `tools/imagekit/tests/test_split.py`, `tools/imagekit/tests/test_protocol.py`
- Modify: `.gitignore` (add `tools/imagekit/.venv/`, `tools/imagekit/**/__pycache__/`)

Setup (in the README; run once by the builder):

```bash
/opt/homebrew/bin/python3.11 -m venv tools/imagekit/.venv
tools/imagekit/.venv/bin/pip install -e 'tools/imagekit[models,dev]'
tools/imagekit/.venv/bin/pip freeze --exclude-editable > tools/imagekit/requirements.lock
```

**Interfaces:**
- Produces:
  - `split_planes(rgb: np.ndarray[h,w,3 float32 0–1], depth: np.ndarray[h,w float32, larger = nearer]) -> Planes`, where `Planes = NamedTuple(far, mid, near)`. Each plane is straight (not premultiplied) RGBA float32 (h, w, 4).
  - `save_planes(planes: Planes, out_dir: Path, stem: str) -> dict[str, Path]` writes `<stem>.far.png`, `<stem>.mid.png` and `<stem>.near.png` as 8-bit RGBA, refusing existing files.
  - `protocol.step(name: str, k: int, n: int) -> None`, `protocol.out(payload: dict[str, object]) -> None`, and `protocol.fail(message: str) -> NoReturn` (prints `@error`, then exits 2).

Splitting algorithm (fixed by this plan; constants are module-level):
- Normalise depth to 0–1 with min/max; if `max - min < 1e-6`, return far = (rgb, alpha 1) and mid = near = zero alpha.
- Set `t1, t2 = percentile(depth, 33), percentile(depth, 66)`, `W = 0.04`, and `smooth(a, b, x)` = smoothstep.
- `near_a = smooth(t2 - W, t2 + W, depth)`, `front_a = smooth(t1 - W, t1 + W, depth)` (mid and near together), `mid_only = front_a * (1 - near_a)`, `far_only = 1 - front_a`.
- **Hole fill** `fill(rgb, valid)` uses normalised convolution: for σ in (4, 16, 64) px, compute `num = gaussian_filter(rgb*valid, σ)` and `den = gaussian_filter(valid, σ)`. Where `den > 1e-3` and the pixel is still unfilled, take `num/den`. Any pixel still unfilled at the end takes the mean of `valid` pixels. Valid pixels keep their own colour.
- `far.rgb = fill(rgb, far_only > 0.5)`, alpha 1.
- `mid.rgb = fill(rgb, mid_only > 0.5)`, alpha = `front_a` dilated by `grey_dilation(size=13)` and then blurred with σ 1.5.
- `near.rgb = rgb`, alpha = `near_a` blurred with σ 1.5.

- [ ] **Step 1: Write failing tests:**
  - `test_three_bands_split`: a 300×300 image whose depth is three horizontal bands (0.1, 0.5, 0.9) gives near alpha ≥ 0.99 in the bottom band centre and ≤ 0.01 in the top band; far alpha == 1 everywhere; the composite `far ⊕ mid ⊕ near` (straight-alpha over) equals the input within 1/255 at band centres.
  - `test_far_hole_filled_from_far_colours`: far band red, the others blue → `far.rgb` at the near-band centre is red within 0.05 (no blue leaks).
  - `test_flat_depth_gives_far_only`: a constant depth gives far alpha 1, `mid.alpha.max() == 0`, `near.alpha.max() == 0`, and no NaN.
  - `test_deterministic`: the same inputs give byte-equal arrays.
  - `test_save_refuses_existing`: a second `save_planes` to the same stem raises `FileExistsError`.
  - `test_protocol_lines`: `out({"kind":"gen"})` prints exactly `@out {"kind": "gen"}` (or `json.dumps` with `separators=(",",":")`; pick one and assert it); `fail("x")` exits with code 2 after printing `@error x`.
- [ ] **Step 2: Run** `tools/imagekit/.venv/bin/python -m pytest tools/imagekit -q`. Expected: FAIL.
- [ ] **Step 3: Implement** `split.py` and `protocol.py`.
- [ ] **Step 4: Run** the same command. Expected: PASS.
- [ ] **Step 5: Commit** `feat(imagekit): package skeleton and depth plane splitter`.

### Task 2: `imagekit depth`

**Files:**
- Create: `tools/imagekit/imagekit/depth.py`, `tools/imagekit/imagekit/cli.py` (argparse with subcommands; `depth` only in this task)
- Test: `tools/imagekit/tests/test_depth_cli.py`

**Interfaces:**
- Consumes: `split_planes`, `save_planes`, `protocol`.
- Produces:
  - `estimate_depth(rgb: np.ndarray) -> np.ndarray` runs the transformers `pipeline("depth-estimation", model=DEPTH_MODEL)` with the model imported lazily inside the function. It returns the `predicted_depth` resized back to the input size (larger = nearer).
  - `DEPTH_MODEL = "depth-anything/Depth-Anything-V2-Small-hf"`.
  - The CLI is `imagekit depth --in PATH --out-dir DIR [--stem NAME]`. The stem defaults to the input's stem. It prints `@step load 1/3`, `@step depth 2/3`, `@step split 3/3`, then `@out {"kind":"depth",...}` with absolute paths.

- [ ] **Step 1: Write failing tests.** Monkeypatch `imagekit.depth.estimate_depth` to return a vertical gradient; tests call `cli.main([...])` and capture stdout.
  - `test_depth_cli_writes_three_planes`: stdout ends with an `@out` whose three files exist and are the input size, and the `@step` lines appear in order.
  - `test_depth_input_modes_and_size`: CMYK JPEG, L PNG and a 6000×4000 RGB input → the output PNGs are RGBA, the long side is ≤ 2400, and the aspect ratio is kept within 1 px.
  - `test_depth_missing_input`: a missing input gives exit 2 and `@error input not found: <path>`.
  - `test_depth_model_real` (`@pytest.mark.model`): the real model on a synthetic image returns finite values with a non-zero spread.
- [ ] **Step 2: Run.** Expected: FAIL.
- [ ] **Step 3: Implement.** Register the `model` marker in `pyproject.toml` (`[tool.pytest.ini_options]`) and skip it in `conftest.py` unless `IMAGEKIT_MODEL_TESTS=1`.
- [ ] **Step 4: Run** `pytest tools/imagekit -q` (PASS, model test skipped), then once with `IMAGEKIT_MODEL_TESTS=1 … -k model_real` (PASS; this downloads about 100 MB).
- [ ] **Step 5: Commit** `feat(imagekit): depth command (Depth Anything V2 Small)`.

### Task 3: `imagekit fetch`, `gen`, `doctor`

**Files:**
- Create: `tools/imagekit/imagekit/flux.py`, `tools/imagekit/imagekit/models.py`
- Modify: `tools/imagekit/imagekit/cli.py`
- Test: `tools/imagekit/tests/test_gen_cli.py`, `tools/imagekit/tests/test_doctor.py`

**Interfaces:**
- Produces:
  - `models_dir() -> Path` returns `$IMAGEKIT_MODELS` or `~/ClipPublisher/models`.
  - `flux_dir() -> Path` returns `models_dir()/"flux-schnell-q4"`.
  - `flux_ready() -> bool` is true only when `flux_dir()` exists **and** contains the marker file `READY` written last by `fetch`.
  - `imagekit fetch`:
    - runs `mflux-save --model schnell --quantize 4 --path <flux_dir>.partial`;
    - downloads the depth model with `huggingface_hub.snapshot_download(DEPTH_MODEL)`;
    - writes `READY`, then renames `.partial` to the final directory (refusing if the final directory already exists and is ready);
    - prints `@step flux 1/2` and `@step depth 2/2`.
  - `imagekit gen --prompt P --seed N --out FILE [--width 1360 --height 1088] [--init FILE --strength S]` runs, via `subprocess.run` with a list:
    - `mflux-generate --path <flux_dir> --model schnell --steps 4 --seed N --width W --height H --prompt P --output FILE` plus the init-image flags of the installed version.
    - **Step 0 of this task:** run `tools/imagekit/.venv/bin/mflux-generate --help` and `mflux-save --help`, and record the exact flag names (init image, strength, quantize, path) in the task report. Use those names.
    - Before calling, it checks `flux_ready()`, the output path does not exist, the strength is in 0.1–0.95, and the size is a multiple of 16 between 512 and 2048.
    - It streams the child's output; lines matching the child's step counter become `@step denoise k/4`.
  - `imagekit doctor` prints `@out {"kind":"doctor","flux":bool,"depth":bool,"flux_dir":str,"hf_cache_bytes":int}`. `depth` means the snapshot is in the HF cache, checked with `huggingface_hub.try_to_load_from_cache` (no network).

- [ ] **Step 1: Write failing tests.** Monkeypatch `subprocess.run`/`Popen` in `imagekit.flux` to a fake that writes a 16×16 PNG to `--output` and echoes `2/4`.
  - `test_gen_builds_argv`: the captured argv has no shell, `--steps 4`, `--model schnell`, `--path <flux_dir>`, seed/width/height as given, and includes the init flags only when `--init` is given.
  - `test_gen_without_model_reports_error`: with `flux_ready()` false → exit 2 and `@error image model not downloaded`.
  - `test_gen_refuses_existing_output`: → exit 2, `@error output exists: …`.
  - `test_gen_validates_size_and_strength`: 1000×1000 (not a multiple of 16) and strength 1.0 each give exit 2.
  - `test_doctor_ignores_partial_model_dir`: `flux-schnell-q4.partial/` exists without the final directory → `"flux": false`.
  - `test_fetch_renames_after_ready` (fakes for `mflux-save` and `snapshot_download`): the final directory exists with `READY`, and `.partial` is gone.
- [ ] **Step 2: Run.** Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `pytest tools/imagekit -q`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(imagekit): fetch, gen and doctor commands`.

### Task 4: Go `internal/imagekit` and Settings/Doctor wiring

**Files:**
- Create: `internal/imagekit/imagekit.go`, `internal/imagekit/style.txt` (embedded with `//go:embed`), `internal/imagekit/imagekit_test.go`, `testdata/fakes/fake_imagekit.sh` (prints the protocol lines for each subcommand and copies `testdata/fakes/tiny.png` to the requested outputs; the subcommand `gen-nomodel` behaviour is selected by the env var `FAKE_IMAGEKIT_NOMODEL=1`), `testdata/fakes/tiny.png` (a 16×16 PNG)
- Modify: `internal/config/settings.go` (`ImagekitBin string json:"imagekit_bin"`; default `<home>/Documents/Code/clip-publisher/tools/imagekit/.venv/bin/imagekit`), `internal/pipeline/doctor.go` (row "Ảnh AI (imagekit)": runs `imagekit doctor`, OK only when flux and depth are both true; the detail says "Chưa tải model ảnh — vào Cài đặt → Tải model ảnh" when the tool runs but the models are missing)

**Interfaces:**
- Produces (package `imagekit`):
  - `type GenRequest struct { Prompt string; Seed int64; Out string; Width, Height int; Init string; Strength float64 }`
  - `func Style() string` returns the embedded lacquer style text (trimmed).
  - `func GenCmd(s config.Settings, r GenRequest) runner.Cmd`, `func DepthCmd(s config.Settings, in, outDir, stem string) runner.Cmd`, `func FetchCmd(s config.Settings) runner.Cmd`, `func DoctorCmd(s config.Settings) runner.Cmd`. All use `runner.ChildEnv`, and none sets a timeout except Doctor (10 s).
  - `type Event struct { Kind string /* "step"|"out"|"error"|"log" */; Name string; K, N int; Out json.RawMessage; Msg string }` and `func ParseLine(line string) Event`.
  - `type GenOut struct{ File string; Seed int64; Width, Height int }`, `type DepthOut struct{ Far, Mid, Near string }`, `type DoctorOut struct{ Flux, Depth bool; FluxDir string; HFCacheBytes int64 }`.
  - `func Run[T any](ctx context.Context, r runner.Runner, c runner.Cmd, onStep func(name string, k, n int)) (T, error)` runs the command, forwards steps, decodes the last `@out` into T, and maps errors to Vietnamese `error`s:
    - `image model not downloaded` → `"Chưa tải model ảnh. Vào Cài đặt → Tải model ảnh."`
    - `output exists:` → `"Ảnh đã tồn tại, không ghi đè: <path>"`
    - anything else → `"imagekit lỗi: <msg>"`
    - a non-zero exit without `@error` → `"imagekit thoát với mã <n>"`.
- `style.txt` content (exact; the owner reviews it in Task 6):

```
Vietnamese lacquer painting (sơn mài), gold leaf and crushed eggshell inlay, deep vermilion red and black lacquer ground, warm gold highlights, flat decorative composition with layered depth, stylised folk-art figures with simple faces, no realistic faces, no text, no letters, no watermark, no logo, no frame, no border
```

- [ ] **Step 1: Write failing tests** (`imagekit_test.go`; use the fake via `runner.ExecRunner{}`, as `internal/runner/runner_test.go` uses its fakes):
  - `TestParseLine`: `@step denoise 2/4` → `{step, denoise, 2, 4}`; `@out {...}` → `Kind "out"` and the raw JSON; `@error x` → `{error, Msg "x"}`; `hello` → `log`.
  - `TestGenCmdArgs`: the args contain `gen`, `--prompt`, the prompt, `--seed`, `--out`, `--width 1360 --height 1088` when zero values are given, and the init/strength flags only when `Init != ""`.
  - `TestRunGenDecodesOut`: the fake gives `GenOut.File` == the requested path, and `onStep` is called with `denoise` 1..4.
  - `TestGenWithoutModelMapsError`: `FAKE_IMAGEKIT_NOMODEL=1` gives the error text `Chưa tải model ảnh. Vào Cài đặt → Tải model ảnh.`
  - `TestStyleEmbedded`: `Style()` starts with `Vietnamese lacquer painting` and contains `no text`.
  - `TestDoctorRowImagekit` in `internal/pipeline`: the fake doctor returns flux false → the row is not OK and the detail contains `Tải model ảnh`.
- [ ] **Step 2: Run** `go test ./internal/imagekit/ ./internal/pipeline/ ./internal/config/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./... && go vet ./...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(imagekit): Go wrapper, settings path and doctor row`.

### Task 5: Heavy work on the render queue, and the "Tải model ảnh" action

**Files:**
- Modify: `internal/service/` — new file `images_models.go`: `FetchModels() error` enqueues on the existing in-memory `s.renderQ` (`jobs.Queue.Enqueue(key, fn)`; key `"models"`), so it never overlaps a render. **No row in the `jobs` table** (`jobs.video_id` is NOT NULL and this job has no video). Progress is published with `s.d.Emit("models:progress", {step, k, n, done, error})`. `CancelModels()` cancels it. `ImageModelStatus(ctx) (imagekit.DoctorOut, error)`.
- Modify: `app.go` — bound `FetchImageModels() error`, `CancelImageModels() error`, `ImageModelStatus() (imagekit.DoctorOut, error)`; then `wails generate module`.
- Modify: `frontend/src/components/Settings.tsx`:
  - the imagekit path field;
  - the button "Tải model ảnh (~45 GB lần đầu)", which turns into "Huỷ" while running and shows the step progress from `models:progress`;
  - the status line "Model ảnh: đã sẵn sàng / chưa tải";
  - the HF cache size, with the note "Bạn có thể tự xoá thư mục ~/.cache/huggingface sau khi tải xong để lấy lại dung lượng".
- Test: `internal/service/service_test.go` (or `images_models_test.go`)

**Interfaces:**
- Consumes: `imagekit.FetchCmd`, `imagekit.DoctorCmd`, `imagekit.Run`.
- Produces: `Service.FetchModels`, `Service.CancelModels`, `Service.ImageModelStatus`, and the convention that **all imagekit work runs on `s.renderQ`**, which Plan C reuses for per-video image jobs.

- [ ] **Step 1: Write failing tests:**
  - `TestHeavyJobsQueueSerially`: start a render (fake python that sleeps) and `FetchModels` (fake imagekit that records start/end times in a temp file) → the recorded intervals do not overlap, in FIFO order.
  - `TestFetchModelsPublishesProgress`: the emitted `models:progress` events include `flux 1/2` and `depth 2/2`, then `done: true`.
  - `TestFetchModelsCancelKillsGroup`: `CancelModels` during the fake's sleep gives an emitted `error: "Đã huỷ"`, and the process group is dead (reuse the `assertDead` pattern from `internal/runner/runner_test.go`).
- [ ] **Step 2: Run** `go test ./internal/service/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./... && go vet ./... && (cd frontend && npm run build)`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(settings): download image models from the app`.

### Task 6: Real-model check and the owner's style gate

**Files:**
- Create: `tools/imagekit/samples.py` reads `internal/imagekit/style.txt` and writes 6 samples to `~/ClipPublisher/samples/<date>/` (`subject + ", " + style`, seeds 1–6). It then runs `depth` on each and prints the paths. Subjects (verbatim):
  1. `Hai Bà Trưng riding war elephants leading an army, banners`
  2. `a bronze drum (trống đồng) in a village courtyard at dusk`
  3. `boats on the Bạch Đằng river with wooden stakes at low tide`
  4. `a royal court in Hoa Lư, mandarins bowing before a throne`
  5. `a quiet bamboo village by rice fields under a full moon`
  6. `a citadel of Cổ Loa with spiral earthen ramparts seen from above`

- [ ] **Step 1:** Run `tools/imagekit/.venv/bin/imagekit fetch` in the background (long; it downloads the models). Expected: `@out`/exit 0, then `imagekit doctor` reports `flux:true, depth:true`.
- [ ] **Step 2:** Run `tools/imagekit/.venv/bin/python tools/imagekit/samples.py`. Expected: 6 PNGs at 1360×1088 plus 18 plane PNGs. Record the time per image in the report (target ≤ 90 s on M1 Pro 16 GB).
- [ ] **Step 3:** Build a contact sheet (Pillow, in the same script with `--sheet`) and show it to the owner. **This is the spec's style gate: stop and wait for the owner to approve or edit `style.txt`.** Any edit to `style.txt` is committed separately.
- [ ] **Step 4: Commit** `feat(imagekit): sample script for the lacquer style gate`.
