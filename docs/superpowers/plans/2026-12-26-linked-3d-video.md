# Kế hoạch: video 3D liền mạch, nhân vật mới

Ngày 2026-12-26. Trạng thái: kế hoạch và kiểu nhân vật B đã duyệt (2026-12-26); **đang ở cổng duyệt 2** (bộ nhân vật đầy đủ).

## 1. Mục tiêu

1. Video 3D thật, đẹp và hiện đại, vẫn nhận ra chất sơn mài của kênh.
2. Cảnh trước dẫn sang cảnh sau bằng một vật hoặc một hành động. Ví dụ: người lính bắn, camera bay theo viên đạn, viên đạn sang cảnh kế tiếp và gây ra diễn biến ở đó.
3. Nhân vật làm lại đẹp hơn. Chủ kênh duyệt mẫu trước khi đưa vào video.
4. Dùng công cụ hiện đại có MCP.

Không làm: thay giọng đọc, đăng bài tự động, chân dung giống hệt nhân vật lịch sử có thật, cảnh máu me.

## 2. Hiện trạng

### make-video-3d (engine 3D)

| Phát hiện | Bằng chứng | Hệ quả |
|---|---|---|
| Mỗi cảnh là một clip riêng, tối đen 0,25 s ở hai đầu | `render.py`: `DIP = 0.25`, render từng slide rồi nối file | Không vật nào đi được từ cảnh này sang cảnh kia |
| Nhân vật là ảnh 2D phẳng dựng đứng trong cảnh 3D | `tools/bake_figures.py` xuất PNG; hợp đồng ghi "cards" | Không quay lưng, bước đi, giương súng hay đổi nét mặt được |
| Camera chỉ trôi 4° | `camera.py`: `DRIFT_DEG = 4.0`; mọi kiểu di chuyển khác đều bị đổi thành trôi | Không bay theo vật được |
| Dựng hình bằng numpy và Pillow | `requirements.txt` | Khó có ánh sáng, vật liệu, vải và khói như phần mềm 3D thật |
| Âm thanh chỉ có giọng và nhạc | `audio.py`: `mux_command` | Không hiệu ứng, không hạ nhạc khi có giọng, không chuẩn hoá âm lượng (bản 2D đã có) |

### make-video-free (engine 2D)

| Phát hiện | Bằng chứng | Đề xuất |
|---|---|---|
| Chuyển cảnh liên kết đã có nhưng gần như không dùng | 60 script 2.6: 400/409 shot dùng `dissolve` hoặc `cut`; `match` 4, `follow` 5 | Sửa prompt trong clip-publisher, không cần sửa repo này |
| Hình không diễn đúng lời | "Bà quay mặt vào màn" nhưng nhân vật vẫn nhìn thẳng; không tìm thấy dáng quay lưng trong code | Để 3D giải quyết |
| Ít nhân vật và hành động | 8 vai, 2 bộ trang phục, 3 dáng, khoảng 7 hành động; mắt luôn nhắm; không có súng, đại bác | Để 3D giải quyết |
| Không có phụ đề chạy theo lời đọc | Chỉ có tiêu đề, phụ đề tĩnh và chú thích ảnh | Làm cho 3D trước, sau đó xét cho 2D |
| Hình chiếm ít khung | Phần dưới khung là chữ và hoa văn, nền tối và trống | Chỉ sửa nếu còn dùng 2D lâu dài |

Đề xuất: giữ 2D ổn định và dồn công sức vào 3D. Quy tắc 1 trong `CLAUDE.md` cấm sửa make-video-free, nên mọi thay đổi bên đó cần chủ kênh cho phép riêng.

### clip-publisher (app)

- `EngineOf` nhận mọi `schema_version` bắt đầu bằng `3d-`, nên thêm phiên bản mới không phải đổi cách chọn engine.
- `rules3D` trong `internal/scriptgen/prompt.go` đang cấm camera zoom, pan, bay và không có khái niệm liên kết cảnh.

## 3. Các hướng đã cân nhắc

| Hướng | Được | Mất |
|---|---|---|
| **A. Blender (đề xuất)** | 3D thật: xương, ánh sáng, vải, khói; camera bay liên tục; miễn phí; chạy trên máy; cảnh lặp lại được chính xác | Phải cài Blender; render có thể lâu hơn, cần đo |
| B. Nâng cấp engine numpy | Không cài gì | Tự viết lại phần mềm 3D mà hình vẫn kém Blender |
| C. AI tạo video (Kling, Veo, Runway) | Hình rất điện ảnh | Trả tiền theo giây; nhân vật và trang phục dễ thay đổi giữa các cảnh; khó bảo đảm đúng sử |

Chọn A. C chỉ nên xét sau, cho vài cảnh minh hoạ ngắn.

## 4. Công cụ

| Công cụ | MCP | Quyết định |
|---|---|---|
| Blender 5.3.1 | Có, bản của Blender Lab | **Dùng.** MCP để tôi dựng và xem mẫu; app render bằng lệnh Blender chạy nền, không phụ thuộc MCP |
| MCP for Blender (cộng đồng) | Có | Dự phòng. README ghi cổng kết nối không có xác thực và chạy được mã Python bất kỳ |
| Meshy | Có, máy chủ từ xa | **Dự phòng cho nhân vật.** Ảnh thành mẫu 3D 20–35 credit, gắn xương 5, mỗi động tác 3. API cần gói Pro. Phải kiểm tra quyền thương mại trước khi mua |
| Tripo | Có, bản alpha | Không dùng lúc này |
| Remotion | Có, nhưng chỉ quản lý giấy phép | Không cần: chữ và phụ đề đã vẽ được bằng Pillow |
| Kling, Veo, Runway | Có, qua gói trả tiền | Không dùng ở bản này |

Chưa xác minh: trang chính thức của Blender Lab chặn truy cập tự động (403), nên yêu cầu phiên bản và cách cài MCP sẽ được kiểm tra lúc cài.

## 5. Thiết kế

### 5.1 Liên kết cảnh (schema `3d-2.0`)

Các cảnh liên tiếp gộp thành một **trường đoạn**, dựng trong cùng một thế giới 3D. Camera bay liên tục qua các bối cảnh, không cắt và không tối đen.

| Kiểu `link` | Diễn ra thế nào | Ví dụ |
|---|---|---|
| `projectile` | Camera bay theo vật được bắn, vật chạm đích ở cảnh sau | Đạn, tên, đạn đại bác |
| `carry` | Một vật được mang sang | Chiếu chỉ rời tay vua, tới tay sứ giả |
| `through` | Camera đi xuyên qua vật | Cổng thành, mặt trống đồng, trang sách |
| `follow` | Theo người hoặc thuyền sang nơi mới | Ngựa phi từ kinh đô ra trận |
| `transform` | Vật này thành vật khác cùng hình | Mặt trời thành mặt trống đồng |

Ví dụ viên đạn:

```
Cảnh A                    Điểm nối                   Cảnh B
lính giương súng, bắn  →  camera bay sau viên đạn  →  đạn xuyên cờ, cờ đổ
                          thời gian chậm lại,         quân địch quay lại,
                          khói che chỗ đổi bối cảnh   lời đọc tiếp diễn
```

Quy tắc:

- Vật rời cảnh A phải là vật gây ra chuyện ở cảnh B.
- Điểm nối khớp với mốc bắt đầu lời đọc của cảnh B và không cộng thêm thời lượng.
- Không dùng một kiểu quá hai lần liên tiếp. Đổi chủ đề thật sự thì dùng `dissolve`; bỏ tối đen.
- Vũ khí phải đúng thời kỳ. Chi tiết chưa chắc vẫn mang nhãn `[CẦN KIỂM TRA]`.

### 5.2 Nhân vật

- Mẫu 3D có xương, vải nhiều lớp có độ dày, tóc và mũ có khối, mắt mở, có nét mặt.
- Chất liệu lấy từ sơn mài: đỏ son, đen then, vàng lá, vỏ trứng.
- Động tác đợt đầu: đứng thở, đi, chạy, giương súng và bắn, giương cung, chỉ tay, cúi, quỳ, ngồi, quay lưng.
- Trang phục theo thời kỳ, mỗi bộ ghi nguồn tham khảo.

### 5.3 Tương thích

Script `3d-1.0` và 2D vẫn render như cũ. `3d-2.0` đi vào phần Blender mới trong make-video-3d, giữ nguyên các lệnh `validate`, `render`, `remix`.

## 6. Các bước

Cổng duyệt nghĩa là dừng lại chờ chủ kênh xem hình.

### Bước 1. Cài đặt và thử nghiệm
- Cài Blender 5.3.1 và MCP của Blender Lab.
- Dựng clip khoảng 10 s: lính bắn, viên đạn bay sang cảnh hai, dùng nhân vật tạm.
- Đo thời gian render ở 1080×1920, 30 fps. Mục tiêu tối đa 0,5 s mỗi khung, tức khoảng 30 phút cho video 2 phút. Không đạt thì giảm mẫu, ánh sáng hoặc render ở độ phân giải thấp hơn rồi phóng to.

**Kết quả (2026-12-26).** Đã cài và dựng clip 10 s có tiếng, ở 720×1280. Mã nằm trong worktree `~/Documents/Code/make-video-3d-blender`, nhánh `feat/blender-characters`, thư mục `blender/`.
- 1080×1920: khoảng 1,0 s mỗi khung khi chạy hai tiến trình song song (đo trên 32 khung), tức khoảng 60 phút cho video 2 phút. **Chưa đạt** mục tiêu 0,5 s.
- 720×1280: 300 khung hết 228 s, khoảng 0,76 s mỗi khung, tức khoảng 46 phút cho video 2 phút.
- Việc tối ưu thời gian chuyển sang bước 4.

### Bước 2. Mẫu nhân vật — CỔNG DUYỆT 1
- Lính cầm súng hoả mai với hai phong cách: **A** tượng sơn mài, **B** điện ảnh cách điệu.
- Vua và nữ tướng theo phong cách tôi đề xuất.
- Mỗi mẫu có mặt trước, góc 3/4, mặt sau, cận mặt và một hình đặt trong cảnh.
- Gửi kèm clip viên đạn của bước 1. Chưa duyệt thì không làm tiếp nhân vật khác.
- Không đạt sau hai vòng sửa thì đề xuất thử Meshy, kèm chi phí.

**Trạng thái (2026-12-26).** Đã dựng bốn bảng mẫu và clip. **Chủ kênh chọn kiểu B (điện ảnh).** Vua và nữ tướng mới có kiểu B. Trang phục còn `[CẦN KIỂM TRA]`.

### Bước 3. Bộ nhân vật đầy đủ — CỔNG DUYỆT 2
- Quan, sứ giả, học trò, tướng, lính và tướng phương Bắc, người chèo thuyền, dân thường.
- Gắn xương và làm các động tác ở mục 5.2.

**Trạng thái (2026-12-27).** Dựng xong 15 vai kiểu B: vua, quan, sứ giả, học trò, tướng, nữ tướng, ba lính (ba mặt), cung thủ, tướng và lính phương Bắc, người chèo thuyền, nông dân, người phụ nữ. Đã gắn xương (`blender/rig.py`) và có các chuyển động: thở, đi, chạy, cúi, chèo, phất cờ, giật lùi khi bắn (`blender/moves.py`). Giương súng, giương cung, chỉ tay, quỳ và ngồi mới là tư thế dựng sẵn, chưa có chuyển động từ đứng sang tư thế đó. **Chủ kênh đã duyệt ngày 2026-12-27.** Sau đó thêm tư thế lính ngồi ăn bên mâm (ba mặt), dùng cho cảnh ăn Tết.

### Bước 4. Engine Blender trong make-video-3d
- Viết hợp đồng `3d-2.0`, validate, dựng bối cảnh, camera liên tục, render nền theo từng đoạn khung hình.
- Chuyển các vật thể sẵn có (cung điện, thành, thuyền, trống, bia) sang vật liệu và ánh sáng mới.
- Test: script `3d-1.0` cho kết quả không đổi.

**Trạng thái (2026-12-27).** Xong. Hợp đồng `docs/contract-3d-2.md`, mã ở `scene3d/linked/` (lập kế hoạch cảnh, máy quay, chữ, tiếng) và `blender/` (`film.py`, `sets.py`, `kit.py`, `air.py`, `fx.py`). Có 10 bối cảnh, 16 loại đồ vật, 5 kiểu trời; `starlit` là đêm không trăng, dành cho đêm 30 Tết. Engine `3d-1.0` giữ nguyên, 60 bài test cũ vẫn đạt.

### Bước 5. Năm kiểu liên kết
- Làm theo thứ tự `projectile`, `through`, `carry`, `follow`, `transform`.
- `validate` báo lỗi khi vật nối không tồn tại ở cả hai cảnh.
- Test: không có khung đen ở điểm nối, vật nối không nhảy vị trí, tổng thời lượng không đổi.

**Trạng thái (2026-12-27).** Xong cả năm kiểu, cộng `dissolve`. Một người (hoặc một chiếc thuyền) dẫn được qua nhiều cảnh liên tiếp.

### Bước 6. Âm thanh và phụ đề
- Hiệu ứng theo liên kết (súng, tên, cổng, sóng), hạ nhạc khi có giọng, chuẩn hoá âm lượng.
- Phụ đề chạy theo lời đọc, bật tắt được.

**Trạng thái (2026-12-27).** Xong. Phụ đề bám theo chỗ ngắt trong bản đọc thật; tắt bằng `"captions": false`.

### Bước 7. clip-publisher
- Prompt mới: Claude chia trường đoạn và chọn liên kết có lý do nhân quả.
- Xem trước từng điểm nối trước khi render cả video.
- Doctor kiểm tra Blender; hiển thị tiến độ render.
- Prompt 2D ưu tiên `match` và `follow` khi hai cảnh có vật chung.

**Trạng thái (2026-12-27).** Xong trong nhánh `claude/video-3d-transitions-8e57bf`, kèm phần chọn AI viết kịch bản. Engine đã gộp vào `master` của `~/Documents/Code/make-video-3d` ngày 2026-12-27; máy nào chưa có bản đó thì app vẫn viết `3d-1.0`.

### Bước 8. Video hoàn chỉnh — CỔNG DUYỆT 3
- Render trọn một kịch bản thật của kênh có trận đánh.
- Đạt khi không còn chuyển cảnh tối đen, từ 60 % điểm nối trở lên là liên kết, hình khớp lời và chủ kênh thấy đẹp.

**Trạng thái (2026-12-27).** Đã render "Một quyết định ăn Tết sớm" (kịch bản v5, giọng đã thu): 95,9 s, 1080×1920, 30 fps, 13/14 điểm nối là liên kết, không có đoạn đen, −14 LUFS. Render hết 50 phút, khoảng 1,05 s mỗi khung, vẫn **chưa đạt** mục tiêu 0,5 s ở bước 1. File: `make-video-3d-blender/output/mot-quyet-dinh-an-tet-som/an-tet-som-3d.mp4`. **Chủ kênh đã duyệt ngày 2026-12-27.**

Còn lại sau khi duyệt: chưa có vai thái hậu (cảnh "cầu viện" đang dùng tướng Thanh), cảnh "Quân Tây Sơn vào Thăng Long" vẫn hiện lính Thanh ở cổng, thời gian render chưa đạt mục tiêu.

## 7. Rủi ro

| Rủi ro | Cách xử lý |
|---|---|
| Render quá lâu trên M1 Pro 16 GB | Đo ngay ở bước 1, trước khi đầu tư nhân vật |
| Nhân vật tự dựng chưa đủ đẹp | Cổng duyệt 1, dự phòng Meshy |
| Liên kết gượng ép | Bắt buộc có quan hệ nhân quả, cho phép `dissolve` |
| Sai trang phục, vũ khí | Ghi nguồn, giữ nhãn `[CẦN KIỂM TRA]` |

## 8. Nguồn

- [So sánh MCP chính thức và cộng đồng cho Blender](https://mcpplaygroundonline.com/blog/blender-mcp-server)
- [Cài MCP chính thức của Blender](https://aztech3d.com/en/guides/blender-official-mcp-setup/)
- [MCP for Blender trên GitHub](https://github.com/ahujasid/blender-mcp)
- [Giá API Meshy](https://docs.meshy.ai/en/api/pricing), [MCP Meshy](https://docs.meshy.ai/en/api/remote-mcp)
- [Giá gắn xương tự động Tripo và Meshy](https://afk.ai/auto-rigging-api-pricing)
- [MCP của Remotion](https://www.remotion.dev/docs/ai/mcp), [giấy phép Remotion](https://www.remotion.dev/docs/license/pricing)
- [Giá công cụ AI tạo video](https://scenemakers.club/guides/ai-video-tool-prices)
