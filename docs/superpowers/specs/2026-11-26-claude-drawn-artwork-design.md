# Thiết kế: Claude tự vẽ hình cho từng cảnh (thay ảnh AI)

| | |
|---|---|
| Ngày | 2026-11-26 |
| Phạm vi | clip-publisher + make-video-free (make-voice-free không đổi) |
| Trạng thái | Bản nháp, chờ chủ kênh duyệt |
| Nhánh nền | Nhánh chính của app (`claude/cranky-poitras-731780`, đã gộp vào nhánh làm việc này) |
| Sửa đổi | Thay phần clip-publisher (§5.3–§5.7) của `2026-11-25-scene-images-living-design.md`: bỏ ảnh AI, imagekit và việc tự lấy ảnh. Phần make-video-free (M13) đã làm xong và giữ nguyên. Ảnh thật đi theo `2026-11-25-real-photo-scenes-design.md` (đã có trên nhánh chính), mở rộng ở §5.6. |

## 1. Vì sao

Plan A (M13) đã gộp vào `develop` của make-video-free. Nhưng video vẫn dùng lại mãi một bộ hình: khi viết script, Claude chỉ chọn trong 29 hình artwork có sẵn và catalog layer vẽ bằng code. Bộ hình này không có đúng đồ vật hay tình tiết mà mục "Hình ảnh" của cảnh mô tả.

Chủ kênh muốn (2026-11-26): **Claude Code trên máy của chủ kênh tự vẽ thêm hình** cho những gì "Hình ảnh" mô tả mà thư viện chưa có, để mỗi video có hình riêng, khớp lời kể. Chủ kênh chọn **thay hẳn** việc tạo ảnh AI bằng model trên máy (FLUX), và giao cách làm cho Claude.

Cách này đã được làm thủ công một lần: dao găm, bảng truy nã, 12 lá cờ… của video Đinh Tiên Hoàng (`make-video-free` commit f1b0885) do một phiên Claude vẽ bằng định dạng artwork JSON (M11, Phụ lục A.6). Tài liệu này tự động hoá đúng thao tác đó.

## 2. Mục tiêu / Không mục tiêu / Phản mục tiêu

**Mục tiêu**
- G1. Khi tạo script, mỗi đồ vật hay tình tiết trong "Hình ảnh" mà thư viện chưa có được Claude **vẽ mới thành file artwork JSON**, để trong thư mục riêng của video.
- G2. Hình mới đúng phong cách sơn mài của kênh: chỉ dùng bảng màu theme, viền vàng, vàng lá và vỏ trứng, chuyển động nhẹ (`flicker`/`wave`/`sway`/`rise`/`pulse`) trên slide living.
- G3. Hình mới luôn qua `artwork check`. Hình hỏng sau 3 lần sửa không chặn video: cảnh đó dùng hình thay thế có sẵn.
- G4. Chủ kênh xem trước từng hình mới trên thẻ cảnh và bấm **"Vẽ lại"** (kèm góp ý) được.
- G5. Ảnh thật: chủ kênh vẫn **tự chọn** trong ô "Tìm ảnh" như hiện nay, nhưng ảnh đã chọn giờ **hiện lên trong video** (khung hiện vật + dòng nguồn), không chỉ nằm trong `sources`.

**Không mục tiêu (đợt này)**
- Ảnh AI dạng bitmap (FLUX/mflux), tách lớp chiều sâu bằng model (Depth Anything). Bỏ cả hai. Plan B (`imagekit`) huỷ.
- Vẽ người: người vẫn do bộ nhân vật (character kit) vẽ. Artwork không có mặt người (A.6, C-06).
- Đưa hình mới vào thư viện chung của make-video-free (quy tắc 1: không ghi vào repo anh em).
- Dùng lại hình của video này cho video khác (để sau).

**Phản mục tiêu** (có chạy được cũng coi là hỏng)
- Hình mới có chữ, mặt người, logo, hoặc chép lại tranh hay ảnh có thật.
- Hình mới bị dùng như bằng chứng lịch sử. Slide có `claim: true` vẫn được dùng hình vẽ, giống hình vẽ code hiện nay, vì đây là minh hoạ phong cách kênh chứ không giả làm tư liệu.
- Claude được quyền ghi file, chạy lệnh, hay nhận gì ngoài văn bản hoặc JSON (quy tắc 5).
- File hình hoặc phiên bản script cũ bị ghi đè.
- Hình mới làm script cũ (2.0–2.5) render khác đi.

## 3. Ràng buộc

- Quy tắc CLAUDE.md của clip-publisher giữ nguyên. Ngoại lệ đã có từ đợt trước: được sửa code và spec của make-video-free trên nhánh riêng; gộp vào `develop` phải hỏi chủ kênh.
- **Dependency:** không thêm gì. Bỏ `mflux`, `torch`, `transformers` đã duyệt trước đó; không tải model.
- **Mạng:** chỉ Claude CLI và Wikimedia Commons, như hiện nay. Không tải ảnh nào khi chủ kênh chưa chọn.
- Claude CLI chạy bằng tài khoản Claude Code của chủ kênh (`claude -p`), không cần API key riêng.
- Hợp đồng artwork (định dạng, bảng màu, giới hạn) lấy **lúc chạy** từ make-video-free: `docs/artwork-guide.md`, Phụ lục A.6, `themes/<theme>/theme.json`. Không chép cứng vào Go.

## 4. Các cách đã cân nhắc

**Hình cho cảnh không có ảnh thật**

| Cách | Đánh đổi | Kết luận |
|---|---|---|
| A. Claude viết artwork JSON (vector, phong cách sơn mài) | Không tải gì, đồng bộ phong cách, chuyển động được, đúng quy tắc "Claude chỉ trả văn bản". Hình đơn giản kiểu tranh phẳng, chất lượng phụ thuộc Claude. | **Chủ kênh chọn** |
| B. Ảnh AI bằng FLUX trên máy | Chi tiết như tranh. Tải ~10 GB (đỉnh ~45 GB), chậm, phong cách khó giữ. | Bỏ |
| C. Làm cả A và B | Mạnh nhất, tốn gấp đôi. | Bỏ |

**Cách để Claude vẽ** *(quyết định của Claude)*

| Cách | Đánh đổi | Kết luận |
|---|---|---|
| 1. Tách hai bước: lúc viết script, Claude liệt kê hình cần vẽ; sau đó mỗi hình là một lần gọi `claude -p` riêng | Prompt nhỏ, từng hình sửa và vẽ lại riêng được, chạy song song được. Nhiều lần gọi hơn. | **Chọn** |
| 2. Một lần gọi trả cả script lẫn mọi hình | Ít lần gọi. Output rất dài, một lỗi làm hỏng cả lô, khó vẽ lại một hình. | Loại |
| 3. Claude viết code Python/Cairo | Tự do nhất. Phải chạy code do Claude sinh ra (vi phạm quy tắc 5 và tinh thần C4), khó kiểm soát. | Loại |

## 5. Thiết kế

### 5.1 make-video-free: thư viện artwork riêng của script (milestone M14, nhỏ)

Làm trên worktree hoặc nhánh mới tách từ `develop` (đã có M13).

- **Tra tên artwork:** một layer `{"type": "artwork", "name": N}` tìm `<thư mục chứa script>/artwork/N.json` trước, rồi mới tới `themes/<theme>/artwork/N.json`.
- **Trùng tên:** nếu tên trong thư mục của script trùng với tên trong thư viện theme → `validate` báo **lỗi** (`artwork "N" in the script folder shadows the theme artwork`). Không cho ghi đè ngầm.
- **Thư mục:** script không có thư mục `artwork/` bên cạnh thì mọi thứ y như trước. Lệnh FFmpeg và snapshot của các ví dụ hiện có phải giống từng byte.
- **Schema:** không tăng. Tính năng áp dụng cho mọi script ≥ 2.3 (nơi có layer `artwork`). *(quyết định của Claude: đây là cách tìm file, không phải trường mới trong script)*
- **CLI:** `artwork check` và `artwork preview` nhận thêm `--dir D` (thư mục artwork để kiểm tra, thay cho thư viện theme; bảng màu vẫn lấy từ `--theme`). Lỗi in đúng dạng hiện có (`artwork/<name>.json › <path>`).
- Thông báo "tên không có" gợi ý tên gần đúng từ **cả** hai thư viện.
- **Xuất bản:** `tools/publish_final.py` chép kèm thư mục `artwork/` nằm cạnh script (nếu có) vào `final/<tên>/artwork/`. Nhờ vậy video đã xuất bản, khi clip-publisher nhập lại script từ `final/`, vẫn validate và render lại được. *(quyết định của Claude)*
- Spec: thêm một đoạn vào Phụ lục A.6 và AC mới, số tiếp theo sau AC-56.

### 5.2 clip-publisher: Claude liệt kê hình cần vẽ (lúc viết script)

Sửa luật trong `internal/scriptgen/prompt.go`:
- Thư viện artwork hiện có (tên + `title` + `description` của từng file, đọc lúc chạy) được gửi kèm CONTRACT.
- "Hình ảnh" → dựng `scene` từ template, layer, nhân vật **và artwork**. Khi "Hình ảnh" nhắc tới một **đồ vật, công trình hay tình tiết cụ thể** mà thư viện không có thứ đúng, Claude **khai báo hình mới** thay vì chọn thứ gần đúng.
- Claude trả thêm `new_artwork` trong envelope (ngang hàng `script`, `notes`):

```json
"new_artwork": [
  {
    "name": "chiec_ngai_vo",
    "title": "Ngai vàng bị lật đổ",
    "brief": "A gilded throne tipped on its side on a red-lacquer dais, one armrest broken, scattered jade tablets…",
    "plane": "mid",
    "size": "about 300 wide, 340 tall",
    "motion": "none",
    "slides": ["ngai-vang-do"],
    "fallback": "throne"
  }
]
```

- Mỗi `name` phải theo `[a-z0-9_]{1,40}`, không trùng thư viện theme. `fallback` là một tên có sẵn trong thư viện, hoặc `null` (khi đó bỏ layer nếu vẽ hỏng).
- Script dùng ngay tên mới trong layer `artwork`. Vì vậy script **chỉ validate sau khi đã vẽ xong** (5.4).
- Tối đa **8 hình mới mỗi video** *(quyết định của Claude, chỉnh trong Settings)*. Đồ chung chung (đuốc, mây, cờ) dùng hình có sẵn.
- `brief` viết bằng tiếng Anh (Claude vẽ tốt hơn), `title` bằng tiếng Việt.

### 5.3 clip-publisher: Claude vẽ từng hình (`internal/artgen`)

Mỗi hình là một lần gọi `claude -p` riêng, **không có công cụ nào**. Prompt gồm:
- Toàn văn `docs/artwork-guide.md` và đoạn định dạng trong Phụ lục A.6 (đọc từ make-video-free lúc chạy).
- Danh sách khoá màu của theme (`palette` trong `theme.json`).
- 2–3 file artwork mẫu trong thư viện: luôn có một file được duyệt nhiều chi tiết (ví dụ `throne`, `twelve_flags`), cộng file `fallback` nếu có. *(builder chọn cách chọn mẫu)*
- `brief`, `size`, `plane`, `motion`, và "Hình ảnh" + "Lời đọc" gốc của các cảnh dùng hình này.
- Yêu cầu trả **một object JSON artwork** duy nhất, không kèm gì khác.

Vòng kiểm tra:
1. App ghi JSON vào file tạm trong `videos/<slug>/artwork/.tmp/`, chạy `history_shorts artwork check --dir … --name …`.
2. Có lỗi → gọi lại Claude với lỗi đó, **tối đa 3 vòng** (giống vòng sửa script).
3. Hết lỗi → render `artwork preview --phases 1` ra PNG.
4. **Vòng tự xem** *(quyết định của Claude, bật mặc định, tắt được trong Settings)*: gọi `claude -p` một lần nữa, chỉ cho công cụ **Read** và chỉ đọc PNG đó (`--allowedTools Read`, prompt nêu đúng đường dẫn). Claude so hình với brief và trả JSON đã sửa, hoặc `{"ok": true}`. Bản sửa lại qua `artwork check`. Hỏng thì giữ bản trước.
5. Đổi tên file tạm thành file chính thức (rename atomic).

Vẽ hỏng sau 3 vòng → dùng `fallback` (hoặc bỏ layer), ghi chú trên thẻ cảnh: "Không vẽ được hình mới, đang dùng <fallback>".

Chạy **2 hình song song** *(quyết định của Claude: mỗi lần gọi Claude mất khoảng 1–2 phút)*. Đây không phải job render nên không vào hàng đợi render (C6 chỉ áp cho render), nhưng mỗi lúc chỉ một video được vẽ.

### 5.4 Lưu trữ và phiên bản

```
~/ClipPublisher/videos/<slug>/
  script.vN.json
  artwork/
    chiec_ngai_vo.json        ← không bao giờ ghi đè
    chiec_ngai_vo.png         ← ảnh xem trước (1 pha)
    chiec_ngai_vo_2.json      ← bản "Vẽ lại"
    artwork.jsonl             ← nhật ký: tên, brief, slides, số vòng, thời điểm
```

- File đã có thì không bao giờ ghi lại. "Vẽ lại" tạo tên mới `<name>_2`, `_3`… và một **phiên bản script mới** trỏ tới tên đó. Script cũ vẫn render ra đúng hình cũ.
- Renderer phải thấy `artwork/` cạnh đúng file script nó nhận. Builder kiểm tra lệnh validate/render hiện truyền đường dẫn script nào, và bảo đảm thư mục đó có `artwork/`.
- Không dùng symlink sang repo anh em.

### 5.5 Luồng trong app

```
Tạo script (Claude: script + notes + new_artwork)
   ↓
Vẽ hình (trạng thái DRAWING_ARTWORK): "Hình k/N", ảnh vừa xong, huỷ được
   mỗi hình: vẽ → check (≤3) → preview → tự xem (1) → lưu
   hỏng → fallback
   ↓
validate script (vòng sửa script như cũ, nay biết thêm tên artwork mới)
   ↓
Duyệt script: thẻ cảnh hiện ảnh nhỏ của hình mới + nút "Vẽ lại" (ô góp ý tuỳ chọn)
   ô "Tìm ảnh" như hiện nay; chọn ảnh → ảnh hiện trong cảnh (5.6)
   mỗi lần vẽ lại hay chọn ảnh → phiên bản script mới
   ↓
Preview → Render (như cũ)
```

- Chat sửa script (F6.2): Claude được thấy `new_artwork` hiện tại và có thể khai báo thêm hình. App chỉ vẽ những hình chưa có.
- Kiểm tra (F1.3): báo thêm make-video-free có hỗ trợ `artwork check --dir` không (M14 đã gộp chưa).
- Thời gian ước tính: khoảng 1–3 phút mỗi hình, chạy 2 song song → 8 hình ≈ 5–10 phút.

### 5.6 Ảnh thật: chủ kênh chọn, ảnh hiện trong video

Nền là tính năng đang có trên nhánh chính (`internal/photos`, `internal/service/photos.go`: `FindPhotos`, `PickPhoto`; thiết kế `2026-11-25-real-photo-scenes-design.md`). Giữ nguyên: Claude gợi ý `photo_queries` và ghi "cần ảnh thật"; chủ kênh bấm "Tìm ảnh", chọn một ảnh hoặc kéo thả ảnh của mình; ảnh chỉ tải về sau khi chọn; ảnh được ghi vào `sources`.

Thêm:
- Khi chọn ảnh, phiên bản script mới còn **đặt ảnh vào cảnh** bằng layer `image` của M13: `kind: "photo"`, `fit: "frame"`, `credit` dạng ngắn (`"Ảnh: <Tác giả> / Wikimedia, <Giấy phép>"`, ≤ 80 ký tự), `file` là đường dẫn tương đối tới ảnh trong thư mục video.
- Cảnh có ảnh: bỏ template, nhân vật, địa hình và layer artwork; giữ các layer không khí `birds`, `clouds`, `lanterns`. Bật `living: true` và gán `motion` (`push_in` vào giữa ảnh), `particles: ["dust"]`. Luật nối cảnh khác lấy theo §5.6 tài liệu 2026-11-25, bỏ phần `chain`/img2img.
- Script được nâng lên `schema_version: "2.5"` khi có layer `image`. Prompt viết script chuyển từ `"2.4"` sang `"2.5"` (make-video-free `develop` đã có M13).
- Nút **"Bỏ ảnh"** trên thẻ cảnh: phiên bản mới trả lại `scene` trước khi chọn ảnh (lấy từ phiên bản trước đó), giữ nguồn trong `sources`.
- Ảnh kéo thả của chủ kênh cũng vào layer `image`. Chủ kênh chọn đó là ảnh thật (`photo`, bắt buộc nhập nguồn) hay tranh minh hoạ (`illustration`, có nhãn "Ảnh minh hoạ"). Slide `claim: true` không nhận `illustration` (luật M13).
- Không có trạng thái FETCHING_IMAGES: app không tự lấy ảnh.
- `planes` không dùng: app không tách lớp ảnh.

## 6. Thứ tự làm

1. **make-video-free M14** (nhánh mới từ `develop`): tra artwork trong thư mục của script, lỗi trùng tên, `--dir` cho `check`/`preview`, `tools/publish_final.py` chép kèm `artwork/` (5.1), spec A.6 + AC, quality gates. Gộp vào `develop` khi chủ kênh cho phép.
2. **clip-publisher artgen**: prompt vẽ, vòng check/tự xem, lưu file, fake `claude` và fake `history_shorts` cho test.
3. **scriptgen**: thư viện artwork trong prompt, `new_artwork`, trạng thái DRAWING_ARTWORK, fallback, validate sau khi vẽ.
4. **Ảnh đã chọn hiện trong video** (5.6): layer `image`, schema 2.5, nút "Bỏ ảnh", kéo thả photo/illustration.
5. **UI**: ảnh nhỏ và nút "Vẽ lại" trên thẻ cảnh, tiến độ "Hình k/N", Settings (số hình tối đa, vòng tự xem).
6. Làm lại một video mẫu end-to-end để chủ kênh xem. Chủ kênh duyệt phong cách của 4–6 hình đầu tiên trước khi coi là xong.

Plan B (`2026-11-25-b-imagekit.md`) huỷ. Plan C viết lại theo tài liệu này.

## 7. Tiêu chí nghiệm thu

- make-video-free: script không có thư mục `artwork/` → lệnh và snapshot giống từng byte. Tra thư mục script trước theme, lỗi trùng tên, `--dir`, `publish_final` chép `artwork/` đều có test.
- clip-publisher, ảnh thật: chọn ảnh → phiên bản mới có layer `image` (`photo`, `frame`, `credit`) và validate qua; "Bỏ ảnh" trả lại scene cũ; không tải ảnh khi chưa chọn; `illustration` không bao giờ vào slide `claim`.
- clip-publisher, nhập lại từ `final/`: video có hình Claude vẽ vẫn validate được.
- clip-publisher (test bằng fake `claude` và fake `history_shorts`, không gọi thật):
  - Vòng check dừng ở 3, rồi dùng fallback.
  - Bản tự xem hỏng → giữ bản trước.
  - File artwork và phiên bản script không bị ghi đè; "Vẽ lại" tạo tên mới.
  - Lời gọi vẽ không có công cụ nào; vòng tự xem chỉ có `Read`.
  - Quá số hình tối đa → phần thừa dùng fallback, có ghi chú.
- Chủ kênh xem video mẫu và thấy hình khớp "Hình ảnh" của từng cảnh, đúng phong cách sơn mài, không còn cảm giác lặp hình.

## 8. Để người build quyết định

- Cách chọn 2–3 file mẫu gửi cho Claude, và độ dài prompt.
- Cấu trúc package Go (`internal/artgen`) và bảng SQLite nếu cần.
- Cỡ ảnh xem trước trên thẻ cảnh.
- Cách hiển thị nhật ký vẽ (số vòng, lỗi) cho chủ kênh, nếu có.

## 9. Các quyết định do Claude đề xuất (chủ kênh kiểm tra lại)

- Tách hai bước (liệt kê, rồi vẽ từng hình), thay vì một lần gọi.
- Có vòng "tự xem" bằng ảnh preview, chỉ cho công cụ Read. Tốn thêm 1 lần gọi mỗi hình.
- Tối đa 8 hình mới mỗi video, vẽ 2 hình song song.
- Hình vẽ được phép nằm trên slide có `claim: true`, như hình vẽ code hiện nay.
- Không tăng schema make-video-free; trùng tên với thư viện theme là lỗi.
- Hình mới chỉ dùng cho video đó, không đưa vào thư viện chung.
- Làm trên nhánh chính của app; `publish_final.py` chép kèm `artwork/`.
- Cảnh có ảnh thật bỏ nhân vật và hình vẽ, chỉ giữ chim/mây/đèn lồng; tự bật living + `push_in` + bụi bay.
