# CLAUDE.md

Quy tắc làm việc cho Claude Code trong repo này. Đọc file này và `docs/prd.md` trước mọi thay đổi. Mã yêu cầu (F1.x, C1…) theo `docs/prd.md`; bối cảnh dài hạn (đăng bài, lộ trình) ở `docs/raw_requirement.md`.

## Project trong 1 đoạn

`clip-publisher` là app desktop macOS (Wails v2: Go + React/TypeScript) để quản lý và tạo short video lịch sử Việt Nam. Nó **điều phối** 2 project Python anh em, không chứa logic dựng hình hay tổng hợp giọng:

| Project | Đường dẫn | Vai trò | Cách gọi |
|---|---|---|---|
| make-video-free (`history-shorts`) | `~/Documents/Code/make-video-free` | `script.json` → mp4 1080×1920 + `<tên>.report.json` | `.venv/bin/python -m history_shorts validate/render …`, pipeline `tools/make_video.py` (chạy với cwd = repo đó) |
| make-voice-free | `~/Documents/Code/make-voice-free` | narration `.txt` → `.wav` | `.venv/bin/make-voice-free voice {text} {wav} --voice voices/<profile>.json --allow-noncommercial` (truyền qua `--voice-cmd` của make_video.py) |
| make-video-3d (`scene3d`) | `~/Documents/Code/make-video-3d` | script `3d-2.0` → phim 3D liền mạch, nhân vật dựng bằng Blender, mỗi cảnh nối sang cảnh sau bằng một liên kết; script `3d-1.0` → mp4 3D sơn mài (camera bay). Cả hai kèm report, cùng hình dạng CLI với history-shorts | `.venv/bin/python -m scene3d validate/render/remix`, pipeline `tools/make_video.py` (cwd = repo đó). Hợp đồng: `docs/contract-3d-2.md` (3d-2.0), `docs/contract.md` (3d-1.0). App viết `3d-2.0` khi repo đó có file hợp đồng này, không thì `3d-1.0` |
| AI viết kịch bản | chọn trong Cài đặt: Claude Code CLI, Gemini, Ollama, hoặc API kiểu OpenAI | văn bản kịch bản → `script.json`, sửa script theo chat, caption, hình vẽ | `internal/llm`: `claude -p …` hoặc HTTP; chỉ trả văn bản, app tự ghi file. API key nằm trong Keychain, không vào database hay log |

Engine của một video do `schema_version` của phiên bản script quyết định (`pipeline.EngineOf`): `"3d-…"` → make-video-3d, còn lại → make-video-free. Không có cột engine trong database.

Hợp đồng `script.json` (schema 2.4, layer catalog, vai nữ ancient_female và vai nam warrior_male, giới hạn voice 0.3–14 s / cảnh ≤ 15 s) nằm ở `make-video-free/docs/raw_requirement.md` mục 6 + Phụ lục A. Đó là nguồn sự thật, không chép cứng vào code.

## Quy tắc cứng

1. **Không sửa, di chuyển hay xoá file trong 2 repo anh em.** Chỉ đọc (examples, voices, music, docs, final) và gọi CLI của chúng. Ngoại lệ duy nhất: khi chủ kênh bấm **Xoá** một video đã xuất bản, app chuyển đúng thư mục `make-video-free/final/<tên>/` vào Thùng rác (không bao giờ xoá vĩnh viễn, không đụng `output/`). Cần thay đổi khác bên đó → dừng lại, báo chủ kênh. (C2, phản mục tiêu)
2. **Không chạy lệnh qua shell.** `exec.Command(name, args...)`; `--voice-cmd` là chuỗi template do make_video.py tự tách. (C4)
3. **Không bao giờ ghi đè phiên bản script hay render cũ.** Ghi file bằng ghi tạm rồi rename.
4. **Không tự gỡ nhãn `[CẦN KIỂM TRA]`** hay cờ `claim`; không dùng ảnh AI làm bằng chứng lịch sử.
5. AI viết kịch bản (Claude CLI hay model khác) chỉ được trả văn bản / JSON; không cho nó công cụ ghi file. Mọi output của nó phải qua `history_shorts validate` trước khi coi là hợp lệ.
6. 1 render chạy một lúc. (C6)
7. Thêm dependency (Go module, npm package) → hỏi trước.
8. Thông báo lỗi hiển thị cho người dùng viết bằng tiếng Việt; code, tên biến, commit message bằng tiếng Anh.

## Lệnh

Wails v2.9.2, Go 1.23, Node 23. Module path: `clip-publisher`.

```bash
wails dev                         # chạy app ở chế độ dev (hot reload frontend)
wails build                       # build build/bin/clip-publisher.app
go test ./...                     # test Go (dùng fake trong testdata/fakes, không gọi tool thật)
go vet ./...
cd frontend && npm run build      # kiểm tra TypeScript + bundle
```

## Cấu trúc

```
main.go, app.go          Wails bootstrap + bound methods (mỏng, chỉ gọi service); /media/* qua AssetServer.Middleware
internal/workspace       đường dẫn ~/ClipPublisher, slug tiếng Việt, ghi file atomic, chat.jsonl
internal/store           SQLite (modernc, không CGO): videos, versions, renders, jobs, settings
internal/config          Settings mặc định/lưu, danh sách voice/nhạc
internal/runner          exec không shell, stream từng dòng, huỷ cả process group, ChildEnv (PATH khi mở từ Finder)
internal/scriptmodel     đọc/sửa script.json giữ thứ tự key, notes, cảnh báo, diff phiên bản
internal/pipeline        lệnh validate/preview/make_video.py, đọc tiến độ từ dòng "$ ...", report, Doctor
internal/llm             hỏi model đã chọn: Claude CLI, Gemini, Ollama, API kiểu OpenAI
internal/scriptgen       prompt + gọi model, vòng sửa lỗi validate (tối đa 3)
internal/library         đọc make-video-free/final/<tên>/ (do tools/publish_final.py tạo), thumbnail bằng ffmpeg
internal/jobs            hàng đợi tuần tự (render 1 cái một lúc)
internal/service         điều phối trạng thái video; package duy nhất app.go gọi tới
internal/media           phục vụ mp4/png/thumbnail cho webview (Range, chặn path traversal)
internal/notify          osascript: thông báo macOS, chuyển vào Thùng rác
frontend/src             React: Library, Settings, NewVideo, VideoView (Player, RenderProgress, ScriptReview, ChatPanel, VersionBar)
```

Sau khi đổi method của `App` hoặc struct trả về: `wails generate module` để cập nhật `frontend/wailsjs`.

## Kiểm thử

- Không gọi VoiceStudio, render thật hay Claude thật trong test tự động: dùng script giả (fake `make_video.py`, fake `claude`) in ra stdout giống thật.
- Logic cần test kỹ: phân tích stdout `$ …` ra tiến độ, ghép video import theo `script_sha256`, phiên bản script, state machine video, hàng đợi job.

## Ghi chú môi trường

- macOS, M1 Pro. Voice ≈ 30 s / cảnh; render 1 video vài phút.
- Giọng mặc định: `narrator_mid` (`make-voice-free/voices/`). Các file `.wav` tham chiếu của profile bị git-ignore và không tạo lại được — không bao giờ động vào.
- Workspace mặc định của app: `~/ClipPublisher`.
