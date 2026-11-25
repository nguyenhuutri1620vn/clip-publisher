# Thiết kế: ảnh theo kịch bản + cảnh sống liền mạch

| | |
|---|---|
| Ngày | 2026-11-25 |
| Phạm vi | clip-publisher + make-video-free (make-voice-free không đổi) |
| Trạng thái | Đã duyệt 2026-11-25 (nền make-video-free: `develop`) |

## 1. Vì sao

Video hiện tại dùng lại mãi một bộ hình vẽ bằng code (catalog layer của make-video-free). Hình không khớp sát với kịch bản, và mỗi cảnh chỉ là một bức tĩnh. Camera có zoom và lia, nhưng bên trong hình không có gì chuyển động thật, và các cảnh không nối với nhau.

Chủ kênh muốn:
1. Mỗi cảnh có **hình đúng nội dung kịch bản**, do Claude chỉ định.
2. Khi sự kiện có **ảnh thật** (hiện vật, di tích, tranh cổ, bản đồ cũ), app tự tìm ảnh đó, thay vì luôn vẽ ra.
3. Khi không có ảnh thật, app **tự tạo ảnh AI** chạy trên máy.
4. Video **sống động**: hình có chiều sâu và có thứ chuyển động bên trong, các cảnh chảy sang nhau.

## 2. Mục tiêu / Không mục tiêu / Phản mục tiêu

**Mục tiêu**
- G1. Mỗi cảnh có một **nguồn hình**: `photo` (ảnh thật), `ai` (ảnh AI), `drawn` (layer vẽ code, như hiện tại). Claude chọn nguồn hình khi viết script.
- G2. Ảnh thật lấy tự động từ Wikimedia Commons, có tác giả, giấy phép và link, được ghi vào `sources`.
- G3. Ảnh AI tạo trên máy bằng FLUX (mflux), theo phong cách sơn mài, phủ kín vùng cảnh.
- G4. Mọi ảnh (thật hoặc AI) được tách thành 3 lớp chiều sâu, rồi chạy qua hệ living planes (M9): parallax, lớp hiệu ứng không khí, camera nối giữa các cảnh, chuyển cảnh mới.
- G5. Chủ kênh xem và đổi được ảnh của từng cảnh ở bước duyệt script, trước khi render.

**Không mục tiêu (đợt này)**
- Model biến ảnh thành video (LTX-Video / Wan). Để ngỏ cho đợt sau, chỉ dành cho ảnh AI.
- Nguồn ảnh khác ngoài Wikimedia Commons (để sau; vẫn có thể kéo thả ảnh của mình).
- Đổi make-voice-free.

**Phản mục tiêu** (có chạy được cũng coi là hỏng)
- Ảnh AI xuất hiện mà không có nhãn minh hoạ, hoặc nằm trong cảnh có `claim: true`.
- Ảnh thật bị sửa nội dung: tô vẽ thêm, thay người hay vật, hay biến thành video.
- Ảnh không rõ giấy phép (hoặc giấy phép NC/ND) lọt vào video.
- Ảnh hoặc script cũ bị ghi đè.
- make-video-free mất tính offline hoặc deterministic: renderer gọi mạng, gọi model, hoặc kết quả đổi giữa 2 lần render cùng input.
- Phong cách kênh vỡ: ảnh AI kiểu ảnh chụp tả thực, hoặc khuôn mặt giống người thật.

## 3. Ràng buộc và thay đổi quy tắc (chủ kênh đã đồng ý trong cuộc trò chuyện)

- **CLAUDE.md của clip-publisher, quy tắc 1**: cho phép sửa **code và spec** của make-video-free trong đợt này. Làm trên worktree hoặc nhánh riêng bên đó, commit nhưng không push, giống luật hiện có của repo đó. Vẫn không đụng `final/`, `output/` hay voice profile.
- **make-video-free C-01/C-02/C-06** sửa lại câu chữ, không bỏ tinh thần:
  - C-01: renderer (`history_shorts/`) vẫn không chạy model AI nào. Ảnh AI do công cụ bên ngoài (clip-publisher) tạo, rồi truyền vào dưới dạng file.
  - C-02: renderer vẫn không dùng mạng.
  - C-06: hình vẽ có sẵn trong repo vẫn phải tự vẽ. Ảnh do script trỏ tới là ảnh của người dùng, không phải asset của repo. Repo không bundle ảnh nào.
- **clip-publisher C5** ("không mạng ngoài Claude") được mở thêm: gọi API Wikimedia Commons và tải model một lần từ Hugging Face.
- **Dependency mới** (CLAUDE.md quy tắc 7), cần chủ kênh chốt khi duyệt tài liệu này:
  - venv Python riêng của clip-publisher (`tools/imagekit/.venv`): `mflux` (FLUX.1-schnell, Apache-2.0), `torch` + `transformers` cho Depth Anything V2 **Small** (Apache-2.0; bản Base/Large là CC-BY-NC, **không dùng**), `Pillow`, `numpy`, `scipy`.
  - Go: không thêm module. HTTP tới Commons dùng `net/http` có sẵn.
  - make-video-free: không thêm dependency.
- Phần cứng: M1 Pro, 16 GB RAM. FLUX schnell nén 4-bit (`-q 4`), ~30–60 s mỗi ảnh. Model khoảng 10 GB trên đĩa.
- Quy tắc cũ vẫn giữ: không chạy shell, không ghi đè phiên bản, mỗi lúc 1 job nặng (sinh ảnh tính là job nặng, dùng chung hàng đợi với render), thông báo lỗi bằng tiếng Việt.

## 4. Các cách đã cân nhắc

**Tạo ảnh AI**

| Cách | Đánh đổi | Kết luận |
|---|---|---|
| Model chạy trên máy (FLUX schnell qua mflux) | Miễn phí, offline, hợp tinh thần "free". Chậm (30–60 s/ảnh), tốn ~10 GB. | **Chủ kênh chọn** |
| API trả phí | Nhanh, đẹp. Tốn tiền, cần key, dữ liệu ra ngoài. | Loại |

**Kiểu ảnh AI**

| Cách | Đánh đổi | Kết luận |
|---|---|---|
| A. Ảnh AI phong cách sơn mài, phủ kín vùng cảnh. Ảnh thật nằm trong khung "hiện vật" | Giữ nhận diện kênh. Người xem phân biệt được minh hoạ với tư liệu. | **Chủ kênh chọn** |
| B. Tranh minh hoạ điện ảnh hoặc tả thực, cùng khung với ảnh thật | Ấn tượng hơn nhưng lệch phong cách, dễ bị nhầm là tư liệu. | Loại |

**Làm cảnh sống**

| Cách | Đánh đổi | Kết luận |
|---|---|---|
| A. Tách ảnh thành 3 lớp chiều sâu → living planes + lớp hiệu ứng + camera nối cảnh + chuyển cảnh mới | Nhanh, ổn định, dùng được cho cả ảnh thật, tận dụng M9. Chuyển động ở mức parallax và không khí, nhân vật không cử động. | **Chủ kênh chọn** |
| B. Model biến ảnh thành video chạy trên máy | Chuyển động thật nhất. 5–20 phút/clip trên 16 GB, chất lượng thất thường, không dùng được cho ảnh thật. | Để đợt sau |
| C. A + B tuỳ chọn | Mạnh nhất, tốn công nhất. | Để đợt sau |

## 5. Thiết kế

### 5.1 Ranh giới hai repo

```
clip-publisher (Go app + venv imagekit)              make-video-free (renderer, offline)
──────────────────────────────────────               ───────────────────────────────────
Claude: script + "image brief" từng cảnh   ──┐
Commons search/download (Go net/http)        │
imagekit gen  (mflux, ảnh AI)                ├──► file PNG trong workspace
imagekit depth (Depth Anything → 3 lớp)      │    + script.json trỏ tới chúng
                                           ──┘              │
                                                            ▼
                                             layer `image` mới: đọc PNG + lớp chiều sâu,
                                             khung hiện vật / phủ kín, living planes,
                                             hiệu ứng không khí mới, camera nối cảnh,
                                             chuyển cảnh mới  → mp4
```

make-video-free chỉ thấy **file ảnh có sẵn trên máy**. Mọi thứ dính tới AI và mạng đều nằm ở clip-publisher.

### 5.2 make-video-free: hợp đồng script (schema `"2.5"`, milestone M13, Phụ lục A.8)

Làm trên nhánh `develop` của make-video-free (đã có 2.3 = M10/M11 và 2.4 = M12). Mọi trường mới cần `schema_version: "2.5"`. Script 2.0–2.4 phải render ra đúng như trước (lệnh FFmpeg và snapshot giống từng byte, như AC-25/AC-30).

**Layer `image`** (thêm vào catalog §6.3):

| Trường | Bắt buộc | Ghi chú |
|---|---|---|
| `file` | có | PNG/JPEG, đường dẫn tương đối theo script. Ảnh gốc, đủ màu. |
| `kind` | có | `photo` (ảnh thật) hoặc `illustration` (ảnh AI). |
| `fit` | không | `fill` (mặc định cho `illustration`: phủ kín vùng cảnh trong khung vàng, crop giữa) hoặc `frame` (mặc định cho `photo`: ảnh trong khung "hiện vật" sơn mài, viền vàng, đặt trên nền sơn mài). |
| `focus` | không | `[u, v]` 0–1: tâm crop và tâm zoom của camera. Mặc định `[0.5, 0.5]`. |
| `planes` | không | `{ "far": file, "mid": file, "near": file }`: PNG RGBA cùng kích thước với `file`, do clip-publisher tách sẵn. Có thì living slide dùng làm 3 lớp parallax. Không có thì cả ảnh là một lớp `mid`. |
| `credit` | không | Dòng ghi nguồn in nhỏ dưới ảnh (≤ 80 ký tự). **Bắt buộc với `photo`** (validate báo lỗi nếu thiếu). |
| `label` | không | Với `illustration` mặc định là `"Ảnh minh hoạ"` (lấy từ theme), in nhỏ ở góc vùng cảnh. Không tắt được bằng script. |

Validate:
- File phải tồn tại, đọc được, và có cạnh ngắn ≥ 768 px (nhỏ hơn thì cảnh báo).
- `planes` phải khớp kích thước với `file`.
- Một slide có layer `image` `kind: illustration` mà lại `claim: true` → **lỗi**.
- `image` dùng chung được với các layer vẽ khác (ví dụ `birds`, `lanterns` vẽ đè lên), theo thứ tự trong `layers`.
- Tông màu: ảnh `illustration` đi qua grain, sheen và tone như cảnh vẽ. Ảnh `photo` chỉ đi qua tone của slide và không có grain, để giữ nguyên tư liệu.

**Hiệu ứng không khí mới** (mở rộng `particles`, procedural bằng numpy, deterministic theo seed): `mist` (dải sương trôi ngang), `smoke` (khói bốc chậm), `rain`, `light_rays` (vệt sáng quét chậm). `particles` nhận thêm dạng mảng để kết hợp tối đa 2 loại, ví dụ `["mist", "embers"]`.

**Camera nối cảnh**:
- `motion: "continue"`: cảnh này đi tiếp đúng hướng camera của cảnh trước. Khi dựng lệnh, renderer nhìn trước một cảnh: nếu cảnh k+1 là `continue` thì cảnh k chỉ ease-in, không giảm tốc về 0 ở cuối, còn cảnh k+1 bắt đầu ở đúng tốc độ đó rồi ease-out. Khi cảnh sau không phải `continue`, mọi thứ giữ nguyên như hiện tại. *(quyết định của Claude)*
- `motion: "push_in"`: tiến dần vào `focus` theo đường cong ease. Kết hợp với `living`, lớp gần phóng nhanh hơn, tạo cảm giác đi vào trong hình.

**Chuyển cảnh mới** (`transition`):
- `zoomthrough`: cảnh trước zoom mạnh vào `focus` của nó, rồi hoà sang cảnh sau đang bắt đầu ở mức zoom cao và lùi về.
- `depthfade`: làm gần đúng, không cần dựng chung hai cảnh. Dùng `xfade` dissolve như cũ, đồng thời trong chính clip của cảnh sau, lớp `near` (rồi `mid`) mờ dần hiện lên lệch nhau trong khoảng overlap. Như vậy mỗi cảnh vẫn được encode riêng và bộ nhớ không tăng. *(quyết định của Claude)*

Cả hai dùng cơ chế overlap đã có ở A.2.3. Whoosh tự động (A.4) được áp cho `zoomthrough`.

Spec `docs/raw_requirement.md` của make-video-free được cập nhật: thêm Phụ lục A.8, sửa câu chữ C-01/C-02/C-06, và thêm AC mới (mục 7).

### 5.3 clip-publisher: Claude viết "image brief"

Thêm luật vào prompt (`internal/scriptgen/prompt.go`). Ngoài `script` và `notes`, Claude trả thêm `images` theo id cảnh:

```json
"images": {
  "<slide id>": {
    "source": "photo" | "ai" | "drawn",
    "photo_queries": ["Trống đồng Ngọc Lũ", "Ngoc Lu bronze drum"],
    "ai_prompt": "Vietnamese lacquer painting (sơn mài), gold leaf and eggshell inlay, ... no text, no realistic faces",
    "focus_hint": "mặt trống ở giữa",
    "chain": true
  }
}
```

- `photo` khi cảnh nói về hiện vật, di tích hay tư liệu có thật. Claude đưa 1–3 từ khoá (tiếng Việt và tiếng Anh). Nếu tìm không ra: cảnh có `claim: true` quay về `drawn` (vì không được gỡ `claim`, và ảnh AI không được đi với `claim`); cảnh không có `claim` thì chuyển sang `ai`.
- `ai` cho cảnh tái hiện (trận đánh, đời sống, phong cảnh). Prompt luôn được app ghép thêm đoạn phong cách cố định. Đoạn này nằm trong code, không do Claude viết: sơn mài, vàng lá, cẩn vỏ trứng, nền đỏ son/đen; cấm chữ, cấm mặt tả thực, cấm logo.
- `drawn` khi catalog vẽ code đã đủ tốt (bản đồ, trống đồng cách điệu…), và để dự phòng.
- `chain: true` nghĩa là ảnh AI của cảnh này được tạo dựa trên ảnh AI cảnh trước (img2img, độ mạnh theo Settings, mặc định 0.55) để giữ màu và bố cục liền mạch.
- `images` được lưu vào `images.vN.json` cạnh `notes.vN.json`, không đưa vào script.

Script mà Claude trả về vẫn dùng layer vẽ (`drawn`) cho mọi cảnh, nên script **luôn validate được ngay**. Sau khi ảnh có xong, app tạo **một phiên bản script mới**: thay `scene` của các cảnh `photo`/`ai` bằng layer `image`. Template (`group`/`landscape`), nhân vật và địa hình bị bỏ. Với ảnh AI, chỉ giữ các layer "không khí" vẽ đè được: `birds`, `clouds`, `lanterns`. Với ảnh thật, không giữ layer nào. Sau đó bật `living: true`, gán `motion`/`transition`/`particles` theo luật nối cảnh (5.6), đổi `schema_version` lên 2.5, rồi validate lại.

### 5.4 clip-publisher: lấy ảnh thật (Go)

`internal/imagesource/commons`:
- Gọi API MediaWiki của commons.wikimedia.org (`list=search` trong namespace File, rồi `prop=imageinfo&iiprop=url|extmetadata|size`). Gửi User-Agent chung chung, không chứa thông tin cá nhân.
- Chỉ giữ ảnh có giấy phép trong danh sách cho phép: Public domain, CC0, CC BY, CC BY-SA. Cạnh ngắn ≥ 768 px. Loại SVG và PDF.
- Lấy tối đa 5 ứng viên mỗi cảnh. Tải bản thumb rộng 1600 px vào `videos/<slug>/images/photo/<slide>-<hash>.jpg`.
- Ghi metadata: tiêu đề, tác giả (bỏ HTML), giấy phép, link trang File.
- Ứng viên đầu tiên được chọn mặc định. Nguồn được thêm vào `sources` dạng `{"text": "<Tác giả>, <Tiêu đề>, Wikimedia Commons, <Giấy phép>, <URL>", "type": "web"}`. `credit` lấy dạng ngắn: `"Ảnh: <Tác giả> / Wikimedia, <Giấy phép>"`.
- Cache tìm kiếm theo từ khoá trong SQLite, để tìm lại không phải gọi mạng.
- Ảnh CC BY-SA: app vẫn cho dùng, nhưng hiện ghi chú "giấy phép chia sẻ tương tự" trên thẻ cảnh để chủ kênh tự cân nhắc.

### 5.5 clip-publisher: imagekit (venv Python riêng)

`tools/imagekit/` là một package Python nhỏ, có venv riêng `tools/imagekit/.venv`. Go gọi qua `exec.Command` (không shell), mỗi lệnh in tiến độ ra stdout theo dòng:

- `imagekit gen --prompt P --seed N --width 1088 --height 1344 [--init IMG --strength S] --out F`
  - Tạo ảnh bằng mflux schnell, `-q 4`, 4 bước.
  - Kích thước dọc khớp tỉ lệ vùng cảnh. Kích thước cụ thể do builder chốt sau khi đo vùng cảnh trong `layout.py`.
- `imagekit depth --in F --out-dir D`
  - Chạy Depth Anything V2 Small, chia ảnh thành `far`/`mid`/`near` theo 2 ngưỡng (phân vị 33/66, mép mềm).
  - Phần trống phía sau lớp gần được lấp bằng cách loang màu xung quanh (blur khuếch tán), không dùng inpainting AI. Nhờ vậy ảnh thật không bị "vẽ thêm".
  - Ghi 3 PNG RGBA.
- `imagekit doctor`: kiểm tra model đã tải chưa và báo dung lượng.

Model tải lần đầu vào cache Hugging Face, sau một bước xác nhận trong Settings ("Tải model ảnh ~10 GB"). Nút Kiểm tra (F1.3) báo thêm trạng thái của imagekit.

Mỗi ảnh lưu theo nội dung (`<slide>-<sha8>.png`), không bao giờ ghi đè. Seed được ghi vào `images.vN.json` để tạo lại được đúng ảnh cũ.

### 5.6 Luật nối cảnh (app tự gán; Claude có thể đề xuất, app sửa nếu sai)

- Cảnh có ảnh → `living: true`.
- Hai cảnh ảnh liền nhau:
  - Cảnh sau dùng `motion: "continue"` nếu cảnh trước có camera lia.
  - Nếu không, xen kẽ `push_in` và `zoom_out`.
  - Chuyển cảnh mặc định `zoomthrough` khi cảnh sau là chi tiết của cảnh trước (Claude đánh dấu `chain`), ngược lại dùng `depthfade`.
- `particles` theo không khí của cảnh: Claude chọn trong danh sách. Mặc định `dust` cho ảnh thật, `mist` cho ảnh phong cảnh AI.
- Cảnh `photo` không bao giờ bị img2img hay bị vẽ đè.

### 5.7 Luồng trong app

```
Tạo script (Claude, như cũ + images)  → validate
   ↓
Lấy ảnh (job mới, chạy trong hàng đợi):
   ảnh thật: Commons → tải; không có → chuyển sang AI
   ảnh AI:   imagekit gen (theo thứ tự cảnh, để chain dùng được ảnh trước)
   mọi ảnh:  imagekit depth
   → script vN+1 với layer image → validate
   ↓
Duyệt script (cổng #1): mỗi thẻ cảnh có ảnh nhỏ + nhãn nguồn + nút:
   "Ảnh khác" (ứng viên Commons tiếp theo) · "Tạo lại AI" (seed mới) ·
   "Kéo thả ảnh của tôi" · "Dùng hình vẽ"
   Mỗi thao tác tạo một phiên bản script mới.
   ↓
Preview khung hình → Render (như cũ)
```

Trạng thái video thêm bước `FETCHING_IMAGES` giữa `GENERATING_SCRIPT` và `SCRIPT_REVIEW`. Màn hình chờ hiện "Ảnh k/N", ảnh vừa xong, và ước tính thời gian còn lại (~45 s/ảnh AI, ~10 s/ảnh thật). Huỷ được. Lỗi ở một cảnh không làm hỏng cả video: cảnh đó quay về `drawn`, có ghi chú trên thẻ.

Chat sửa script (F6.2): Claude nhận thêm `images` hiện tại và có thể đổi brief của cảnh, ví dụ "cảnh 3 dùng ảnh thật". Khi đó app chỉ lấy lại ảnh của những cảnh có brief thay đổi.

## 6. Thứ tự làm

1. **make-video-free M13** (worktree tách từ `develop`):
   - layer `image` (fill/frame/credit/label), schema 2.5 và validate;
   - `planes` cho living;
   - particles mới, `continue`/`push_in`, `zoomthrough`/`depthfade`;
   - spec Phụ lục A.8, ví dụ `examples/anh_that/` dùng ảnh tự tạo trong test (không bundle ảnh thật vào repo);
   - quality gates của repo đó.
2. **clip-publisher imagekit**: venv, `gen`, `depth`, `doctor`, Settings và Kiểm tra. Chủ kênh duyệt 4–6 ảnh mẫu phong cách sơn mài trước khi đi tiếp.
3. **clip-publisher Commons + image brief + job lấy ảnh + dựng script vN+1**.
4. **UI duyệt ảnh** trên thẻ cảnh.
5. **Đưa make-video-free vào dùng** (chủ kênh đã chọn 2026-11-25): merge nhánh M13 vào `develop`, rồi chuyển main checkout `~/Documents/Code/make-video-free` từ `feat/m7-narration` sang `develop`. Trước khi chuyển phải kiểm tra checkout sạch (không có thay đổi chưa commit), và không đụng `final/`, `output/`. clip-publisher bỏ chuỗi `"2.2"` cứng trong `prompt.go`, cho Claude dùng `"2.5"`.
6. Làm lại một video mẫu (ví dụ Hai Bà Trưng) end-to-end để chủ kênh xem.

## 7. Tiêu chí nghiệm thu

- make-video-free:
  - Script 2.0–2.4 cho lệnh FFmpeg và snapshot giống từng byte.
  - Layer `image` render đúng ở cả `fill` lẫn `frame`; ảnh `photo` không có grain.
  - Living với `planes`: lớp gần di chuyển nhiều hơn lớp xa, không lộ pixel trống ở mép. Frame đầu khớp preview (ΔE ≤ 2).
  - Mỗi chuyển cảnh mới render được, tổng thời lượng bằng Σ cảnh ± 0.1 s.
  - Không có import mạng hay ML trong `history_shorts/` (test guard có sẵn vẫn xanh).
- clip-publisher:
  - Test bằng fake `imagekit` và fake HTTP Commons (httptest). Không gọi model hay mạng thật trong test.
  - Ảnh có giấy phép NC/ND bị loại.
  - `illustration` + `claim` không bao giờ được tạo ra.
  - Phiên bản script và file ảnh không bị ghi đè.
  - Lỗi một cảnh → cảnh đó về `drawn`.
- Chủ kênh xem video mẫu và thấy: hình khớp kịch bản, có chiều sâu và chuyển động không khí, các cảnh chảy sang nhau.

## 8. Để người build quyết định

- Kích thước ảnh AI chính xác theo vùng cảnh, ngưỡng tách chiều sâu, mức mềm mép, `travel_px` cho ảnh (nên nhỏ hơn cảnh vẽ để không lộ chỗ lấp).
- Cách vẽ khung "hiện vật" (tái dùng khung vàng của chrome), cỡ chữ credit lấy từ theme.
- Thuật toán procedural cho `mist`/`smoke`/`rain`/`light_rays`.
- Cấu trúc package Go mới, schema SQLite cho cache Commons và bảng ảnh.
- Prompt phong cách sơn mài cố định: builder thử và đưa chủ kênh duyệt ở bước 2.

## 9. Các quyết định do Claude đề xuất (chủ kênh kiểm tra lại)

- App **tự chọn** ảnh đầu tiên và chủ kênh đổi ở bước duyệt, thay vì bắt chọn từng ảnh trước (PRD mục 9 ghi "chủ kênh chọn trong 3–5 ảnh"; ở đây vẫn chọn được, chỉ là có mặc định).
- Cho phép CC BY-SA kèm ghi chú; loại NC/ND.
- *(Sửa khi lập kế hoạch A)* Ảnh thật vẫn có grain mịn của theme (≤ 2.5 %, không đổi nội dung ảnh), vì muốn bỏ grain riêng cho ảnh thật thì phải thêm mask ở cả đường render tĩnh lẫn living.
- *(Sửa khi lập kế hoạch A)* `planes` chỉ dùng được với `fit: fill`. Ảnh thật trong khung hiện vật (`frame`) di chuyển như một lớp duy nhất theo camera và có hạt bay; nếu tách lớp thì ảnh sẽ trượt ra khỏi khung. Muốn có parallax cho ảnh thật thì phải dùng `fill`.
- *(Sửa khi lập kế hoạch A)* `continue`/`push_in` chỉ dùng trên slide `living`. Không commit ví dụ có ảnh vào make-video-free; test tự tạo ảnh tổng hợp.
- Không tìm thấy ảnh thật → tự chuyển sang AI, có ghi chú trên thẻ.
- Sinh ảnh dùng chung hàng đợi với render (1 job nặng một lúc).
- Schema make-video-free tăng lên `"2.5"`, milestone M13, Phụ lục A.8 (trên nền `develop`).
- Ảnh thật không tìm được cho cảnh có `claim` → quay về `drawn`, không chuyển sang AI.
- Đợt này sửa luôn CLAUDE.md quy tắc 1 và PRD C5 của clip-publisher cho khớp với những gì chủ kênh đã đồng ý.
