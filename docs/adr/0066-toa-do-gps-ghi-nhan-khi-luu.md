# ADR-0066: Tọa độ GPS ghi nhận — bảo vệ ở tầng lưu trữ, thu gọn dữ liệu trả về và nhật ký khi xem

**Trạng thái:** Chấp nhận — AH-9; chủ repo duyệt phương án ngày 30/11/2026. **Ngày:** 30/11/2026.

**Liên quan:** [ADR-0004](0004-ma-hoa-phong-bi-theo-ho.md) (mã hóa phong bì theo hộ),
[ADR-0005](0005-rls-mot-policy-moi-bang.md) (RLS), [quy ước NĐ 13](../conventions/du-lieu-ca-nhan-nd13.md),
[sao lưu](../runbooks/backup.md).

## Bối cảnh

AH-9 AC2 yêu cầu "tọa độ GPS ghi nhận được mã hóa khi lưu". Tọa độ ghi nhận của vụ theo hộ nằm ở sổ vụ, nhật ký việc,
khai báo sản lượng (cột PostGIS/thập phân bản rõ), được bảo vệ bằng RLS theo tenant và HTX. Tọa độ còn dùng cho truy vấn
không gian (khoảng cách tới thửa, kiểm vị trí), in lên ảnh khi chụp, và chuyển sang pf/geo qua sự kiện. Trang quy ước NĐ 13
ghi điểm này là "chờ quyết định" (Q-32); nhóm dự án đề xuất ngày 15/11/2026: mã hóa ở mức lưu trữ của cơ sở dữ liệu,
không mã hóa từng trường, và ghi nhật ký khi xem.

Phương án mã hóa từng trường theo hộ (như định danh ở ADR-0004) làm mất truy vấn không gian trực tiếp, phải thêm cột tọa độ
làm thô cho bản đồ và thống kê, giải mã khi so khoảng cách, và đổi hợp đồng sự kiện giữa module — khối lượng lớn mà không
giảm rủi ro tương ứng khi đã có RLS, nhật ký truy cập và thu gọn dữ liệu.

## Quyết định

1. **Lưu:** tọa độ ghi nhận không mã hóa từng trường. Bảo vệ khi lưu bằng mã hóa ở tầng lưu trữ — ổ dữ liệu PostgreSQL và
   bản sao lưu/WAL lưu trữ phải mã hóa (yêu cầu triển khai, xem [backup.md](../runbooks/backup.md); cấu hình hạ tầng thật
   thuộc AH-40) — cộng RLS theo tenant/HTX hiện có.
2. **Thu gọn dữ liệu trả về:** phản hồi vụ theo hộ và bản ghi việc không trả kinh độ/vĩ độ (`gps.lon`, `gps.lat` luôn
   `null`), chỉ giữ cờ thiếu GPS, nguồn và độ chính xác. Web và app không hiển thị tọa độ từ các phản hồi này.
3. **Xem có nhật ký:** tọa độ chỉ trả qua `GET /v1/cooperatives/{ref}/households/{household_ref}/seasons/{season_ref}/locations`
   (người xem được vụ). Mỗi lần đọc ghi một dòng vào sổ chỉ ghi thêm `pf_coop.location_access` (người xem, vụ, hộ, số
   điểm, mục đích) trong cùng giao dịch; ghi sổ lỗi thì không trả tọa độ (đóng khi lỗi). Sổ không lưu tọa độ.
4. **Log:** tọa độ mang thẻ `pii:"true"`; archlint `agpiilog` chặn đưa vào log. Test tích hợp AH-9 kiểm log của máy chủ
   test không chứa tọa độ.

## Ngoài phạm vi

- Ranh giới thửa (pf/geo): là hình học dùng cho kiểm chồng lấn và bản đồ, không phải tọa độ ghi nhận; giữ RLS và mã hóa
  tầng lưu trữ.
- Luồng vụ theo thửa cũ (cropcycle) và đồng bộ kéo xuống cho thiết bị hiện trường: chưa phải luồng của Thành viên HTX
  (đồng bộ app cho Thành viên HTX ở AH-310); khi mở, áp cùng nguyên tắc thu gọn dữ liệu.
- Ảnh và EXIF: đã mã hóa phong bì ở `pf_files`, mở tệp đã ghi `pf_files.access_log`.

## Hệ quả

- Không đổi lược đồ sổ vụ, nhật ký, khai báo; thêm một sổ nhật ký truy cập.
- Màn nào cần xem vị trí (bản đồ điểm ghi nhận) gọi API `…/locations` và chấp nhận mỗi lần xem là một dòng nhật ký.
- Môi trường thật phải bật mã hóa ổ dữ liệu và bản sao lưu trước khi nghiệm thu LEGAL-01.
