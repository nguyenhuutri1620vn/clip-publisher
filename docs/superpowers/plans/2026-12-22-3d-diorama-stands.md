# 3D: mô hình có giá đỡ, camera gần hơn, bỏ tiền cảnh

Ngày: 2026-12-22. Repo thực hiện: `~/Documents/Code/make-video-3d` (repo của mình, không phải 2 repo anh em chỉ-đọc).
clip-publisher gần như không đổi (chỉ prompt/hợp đồng đọc từ `make-video-3d/docs/contract.md`).

## Vấn đề hiện tại

- Nhân vật, cây, cờ, thuyền… là **tấm card 2D cắm thẳng xuống đất** (`scene.py` `_collect`), còn nhà/cổng/ngai là mesh.
  Card không có chân nên trông như dán lơ lửng; mỗi thứ một kiểu → cảm giác rời rạc.
- `dress.py` bước 4 (cỏ, đá, bụi thấp giữa camera và chủ thể) và bước 5 (khóm cây ở góc dưới, sát camera)
  tạo **tiền cảnh** chen vào giữa người xem và mô hình.
- Camera còn xa: mặc định `distance` 9, `MIN_DISTANCE` 5.5, `CORE` 5.5, `FILL` 0.95 (`compose.py`), `fov` 62.

## Hướng thiết kế: "sa bàn mô hình"

Mọi nhân vật và sự vật là **mô hình đứng trên giá đỡ** (như tượng/hình cắt sơn mài bày trên sa bàn):
cùng một ngôn ngữ đế → các vật "thuộc về" một bộ, hết rời rạc.

| Loại | Giá đỡ |
|---|---|
| Nhân vật (8 loại figure) | đế gỗ sơn mài hình bầu dục thấp (≈0.55 × 0.35 m, cao 0.08 m), viền vàng, + thanh chống nhỏ phía sau card |
| Card vật nhỏ: `tree`, `bamboo`, `shrub`, `rock`, `flag`, `scroll` | đế tròn/chữ nhật cùng chất liệu, cỡ theo `_footprint` |
| Mesh: `throne`, `desk`, `drum`, `stele`, `pillar`, `house`, `gate`, `tower` | bệ (plinth) chữ nhật thấp cùng chất liệu dưới chân (gate/house đã có nền đá → chỉ thêm viền đế) |
| `boat` trên nước | đế hình sóng/khay gỗ nổi trên mặt nước (người trên thuyền đứng trên thuyền, không thêm đế riêng) |
| Phông xa: `mountain`, `cloud`, `sun`, `moon`, `bird`, `wall`, `citadel`, `palace_wall` | **không** đế (là phông nền, không phải mô hình bày) |

Tất cả đế dựng bằng mesh có sẵn (`meshes.frustum` / `cylinder` / `box`), không thêm dependency.
Card được nâng lên đúng chiều cao đế; bóng tiếp xúc (`shadows`) tính theo đế, không theo card.

## Các bước

### 0. Dọn trạng thái repo
`make-video-3d` đang có thay đổi chưa commit (`scene.py` `_aboard` – người lên thuyền, + test).
Chạy test, commit riêng phần đó trước để thay đổi mới không trộn vào.

### 1. Bỏ tiền cảnh (`scene3d/dress.py`)
- Xoá bước 4 (cỏ/đá/bụi giữa camera và chủ thể) và bước 5 (khóm cây góc dưới).
- Giữ: núi xa, lùm cây/thuyền tầm giữa (sẽ có đế ở bước 2), chim, tường cung.
- Cập nhật docstring đầu file và test liên quan (`tests/test_scene3d.py`): không còn vật dress nào nằm
  giữa camera và target ở khoảng `< 0.95 · distance`.

### 2. Giá đỡ (`scene3d/stands.py` mới + `scene.py`)
- `stands.py`: `stand_for(obj) -> (Mesh | None, lift_m)` theo bảng trên; màu từ `palette.py`
  (gỗ sơn mài đen/đỏ thẫm, viền `gold`).
- `scene.py` `SlideScene.__init__`: với mỗi object có đế → thêm mesh đế vào `self.mesh`, nâng `pos.y` của
  card/mesh lên `lift`; vật ngồi ngai (`_seat`) và người trên thuyền (`_aboard`) **không** thêm đế riêng.
- Card nhân vật: thêm thanh chống mảnh (box) phía sau, nghiêng theo hướng card để đọc ra "hình cắt dựng đứng".
- Trường mới tuỳ chọn ở slide: `"stands": true` (mặc định) / `false` để tắt (vd. cảnh nội thất trừu tượng).
  Thêm vào `config.py` (đọc + validate) và `docs/contract.md`.
- Test: mỗi figure có đúng 1 đế, chân figure nằm ở `y = lift`; vật phông không có đế; `stands: false` → không đế.

### 3. Camera gần hơn (`compose.py`, `config.py`, `camera.py`)
- Mặc định `distance` 9 → **7**. (Đã thử `fov` 55 nhưng khung dọc 9:16 hẹp bắt camera lùi xa để giữ trọn người → giữ 62.)
- `compose.py`: `MIN_DISTANCE` 5.5 → **4.0**, `CORE` 5.5 → **4.5**, `FILL` 0.95 → **1.0**;
  `CLEARANCE` 3.0 → **2.2** (đã không còn tiền cảnh chắn).
- Hạ góc nhìn một chút: giữ tỉ lệ `height/distance` của script nhưng kẹp tối đa ≈ 0.45 để nhìn ngang tầm sa bàn,
  thấy rõ mặt trước của đế.
- Cập nhật "Good habits" trong `docs/contract.md` (khoảng cách gợi ý cho Claude giảm ≈ 25 %).
- Test: `frame_slide` không bao giờ đưa camera xa hơn script; với nhóm 2 người + ngai, `distance` sau khi
  khung ≤ 6.

### 4. Kiểm tra bằng mắt
- Render `examples/co_loa_3d` và video 78 trước/sau (`output/prev` vs mới), so khung hình đầu/giữa mỗi slide.
- Tiêu chí: mọi người/vật đứng trên đế cùng bộ; không còn vật nào chen ở mép dưới khung; chủ thể chiếm phần
  lớn khung, tiêu đề phía trên không bị đè.
- Chỉnh hằng số (cỡ đế, màu viền, distance) theo mắt rồi chốt.

### 5. Tài liệu + clip-publisher
- `make-video-3d/docs/design-diorama-stands.md` (ghi lý do, như `design-refined-lacquer.md`).
- `docs/contract.md`: mục `dress` bỏ "one foreground tree or bamboo", thêm `stands`, khoảng cách mới.
- clip-publisher: prompt tạo script 3D đọc contract nên tự cập nhật; chạy `go test ./...` để chắc fake/golden
  không lệ thuộc chữ cũ. Script 3D cũ vẫn render được (chỉ thay đổi cách vẽ, không đổi schema bắt buộc).

## Câu hỏi mở (đã chọn mặc định, đổi nếu anh muốn)

1. **Kiểu đế**: gỗ sơn mài đen viền vàng (mặc định) hay đế đá xám / đế gỗ mộc?
2. **Một sa bàn chung**: ngoài đế riêng từng vật, có muốn cả cảnh nằm trên một tấm sa bàn lớn có mép
   nhìn thấy (đúng kiểu mô hình trưng bày) không? Mặc định: **không**, vẫn giữ mặt đất/nước liền.
3. **Nhà, cổng, ngai** có cần đế không hay chỉ nhân vật + vật nhỏ? Mặc định: có (bệ thấp).
