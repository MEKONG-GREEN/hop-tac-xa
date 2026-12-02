# AH-9 — bảo vệ dữ liệu cá nhân và vị trí theo NĐ 13/2023

Căn cứ story (LEGAL-01, REQ-003, NFR-06, NFR-12), comment Jira 13/11/2026 (Q-32) và 15/11/2026 (phương án nhóm dự án), plan
được duyệt 30/11/2026. Các lý do tạm giữ ngày 15/11 đã hết: AH-293, AH-272, AH-273, AH-50, AH-285 đã có trên `dev-agent`.
Không đụng vùng vault. Đối chiếu đủ bốn AC ở [quy ước NĐ 13](../conventions/du-lieu-ca-nhan-nd13.md).

## Đã có trước gói này

- AC1: SĐT che ở máy chủ trên mọi danh sách; số đầy đủ chỉ ở thao tác có chủ đích của người có quyền, có nhật ký.
- AC2: họ tên, SĐT, CCCD, địa chỉ mã hóa theo hộ ở kho định danh (ADR-0004); ảnh và EXIF mã hóa ở `pf_files`.
- AC3: `vault.access_log`, `pf_accounts.pii_view`, `pf_files.access_log`.
- AC4: archlint `agpiilog`; log HTTP không ghi query string.

## Gói này

- **Tọa độ GPS ghi nhận** ([ADR-0066](../adr/0066-toa-do-gps-ghi-nhan-khi-luu.md)): không mã hóa từng trường; mã hóa tầng
  lưu trữ (yêu cầu triển khai, [backup.md](../runbooks/backup.md)) + RLS.
- **Thu gọn dữ liệu:** phản hồi vụ theo hộ (`HouseholdSeason.gps`) và bản ghi việc (`HouseholdTaskRecord.gps`) có
  `lon`/`lat` luôn `null`; giữ `gps_missing`, nguồn, độ chính xác. Web và app không hiển thị tọa độ từ các phản hồi này,
  nên không đổi giao diện.
- **API xem vị trí:** `GET /v1/cooperatives/{ref}/households/{household_ref}/seasons/{season_ref}/locations`
  (KHMV-FN-03-XEM R; HTX khác 404; `Cache-Control: no-store`). Trả điểm GPS của sự kiện vụ, bản ghi việc hiện hành, khai
  báo sản lượng hiện hành.
- **Sổ `pf_coop.location_access`** (migration `20261130063057`): chỉ ghi thêm, RLS tenant + phạm vi vụ theo hộ, đăng ký
  tham chiếu HTX (AH-283). Mỗi lần gọi API ghi một dòng (người xem, vụ, hộ, số điểm, mục đích) trong cùng giao dịch; ghi
  sổ lỗi thì không trả tọa độ. Không lưu tọa độ.
- **Keycloak và KEK:** chỉ ghi quyết định vào quy ước NĐ 13 (mã hóa tầng lưu trữ cho CSDL Keycloak; KMS/HSM ở môi trường
  thật, chốt ở AH-40).

## Ngoài phạm vi

Ranh giới thửa (pf/geo), luồng vụ theo thửa cũ và đồng bộ kéo xuống cho thiết bị hiện trường (AH-310), cấu hình hạ tầng
thật (AH-40).

## Kiểm chứng

- DB thật (`TestAH9_SeasonLocationsAndAccessLog`): phản hồi mở vụ, ghi việc, đọc vụ/checklist/danh sách không có tọa độ;
  `…/locations` trả đủ loại điểm; mỗi lần đọc một dòng sổ; Đại diện HTX đọc được; HTX khác 404 không ghi sổ; thu hồi quyền
  ghi sổ → lỗi, không trả tọa độ; log máy chủ test có ghi và không chứa tọa độ.
