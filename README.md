# Clip Publisher

App desktop macOS để quản lý và tạo short video lịch sử Việt Nam. Nó điều phối các project có sẵn trên máy:

- **make-video-free** (`history-shorts`): `script.json` → video 1080×1920 phong cách sơn mài.
- **make-video-3d** (`scene3d`): `script.json` → phim 3D liền mạch, viên đạn, sứ giả, cổng thành hay mặt trời dẫn từ cảnh này sang cảnh sau.
- **make-voice-free**: lời đọc → giọng đọc (VoiceStudio, offline).

và một **AI viết kịch bản** (Google Gemini, Ollama trên máy, dịch vụ khác theo chuẩn OpenAI, hoặc Claude Code CLI) để chuyển kịch bản viết tự nhiên ("CẢNH 1 / Thời gian / Hình ảnh / Chữ trên hình / Lời đọc") thành `script.json`.

Bạn làm 2 việc: dán kịch bản và duyệt. App lo phần còn lại: AI viết script (tự sửa tới khi `history_shorts validate` chấp nhận), xem trước khung hình, đọc voice, render, báo khi xong. Chưa ưng thì chat với AI hoặc sửa tay từng cảnh; mỗi lần sửa là một phiên bản mới.

## Cần có trên máy

- macOS, Go 1.23+, Node 20+, Wails CLI v2.9 (`go install github.com/wailsapp/wails/v2/cmd/wails@v2.9.2`)
- `~/Documents/Code/make-video-free` và `~/Documents/Code/make-voice-free` đã cài theo README của chúng (có `.venv`)
- `ffmpeg` (Homebrew)
- Muốn làm phim 3D liền mạch: `~/Documents/Code/make-video-3d` và Blender 5.3+ trong `/Applications`. Phim 1 phút rưỡi render khoảng 50 phút trên M1 Pro (đo ngày 2026-12-27)
- Một AI viết kịch bản, xem mục dưới. Không bắt buộc phải có Claude.

Đường dẫn khác mặc định thì sửa trong **Cài đặt** của app; nút **Kiểm tra công cụ** cho biết cái nào thiếu.

## Chọn AI viết kịch bản

Vào **Cài đặt → AI viết kịch bản**. Giọng đọc và dựng video luôn chạy trên máy, không gọi AI nào.

| Lựa chọn | Tiền | Cần gì | Ghi chú |
|---|---|---|---|
| Google Gemini | Có bậc miễn phí, giới hạn lượt gọi | API key ở [aistudio.google.com](https://aistudio.google.com/apikey) | Mặc định `gemini-helium`. Ở bậc miễn phí, Google được dùng nội dung gửi lên để cải thiện sản phẩm |
| Ollama | Miễn phí | App Ollama và một model đã tải (`ollama pull qwen3:8b`, vài GB) | Chạy không cần mạng, chậm hơn. Máy 16 GB chỉ hợp video 3D: đề bài video 2D dài khoảng 155.000 ký tự |
| Dịch vụ khác | Theo dịch vụ | Địa chỉ, API key, tên model | Dịch vụ nào có API kiểu OpenAI (`/chat/completions`) đều được |
| Claude Code | Gói Claude | Lệnh `claude` đã đăng nhập | Mặc định của bản cũ |

Model nhỏ chạy trên máy hay viết sai sử: `llama3` (8B) thử ngày 2026-12-27 ghi trận Bạch Đằng 938 là đánh nhà Đường. Đọc kỹ kịch bản trước khi duyệt.

API key cất trong Keychain của macOS. Bấm **Thử kết nối** để kiểm tra và lấy danh sách model. Hay bị báo hết lượt gọi thì đặt **Số hình vẽ mới tối đa** về 0: mỗi hình vẽ tốn 1 đến vài lượt.

## Chạy

```bash
wails dev      # chế độ dev; cũng mở được ở http://localhost:34115
wails build    # tạo build/bin/clip-publisher.app
```

Dữ liệu nằm ở `~/ClipPublisher/`: `app.db` (SQLite) và `videos/<tên>/` (input.md, script.vN.json, notes.vN.json, chat.jsonl, voice/, renders/). App không sửa gì trong các repo kia. Thư viện chỉ hiện video đã chốt trong `make-video-free/final/<tên>/`; xuất bản bằng `make-video-free/tools/publish_final.py --video … --script …`. `output/` và các worktree là nháp, không hiện.

## Phát triển

```bash
go test ./...                 # dùng fake trong testdata/fakes, không gọi tool thật
go vet ./...
cd frontend && npm run build  # kiểm tra TypeScript
```

Tài liệu: `docs/prd.md` (PRD), `docs/raw_requirement.md` (bối cảnh, lộ trình đăng bài), `CLAUDE.md` (quy tắc làm việc).
