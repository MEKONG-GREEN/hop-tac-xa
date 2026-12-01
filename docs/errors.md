# Mã lỗi (R-15)

Mọi lỗi trả về `application/problem+json` theo RFC 9457. Mỗi lỗi có:
- `type` = `https://errors.agrigreen.vn/<code>`;
- `code` ổn định;
- `trace_id` (R-63);
- `errors[]` liệt kê lỗi theo trường, khi kiểm dữ liệu vào.

**Mã lỗi là hợp đồng với client:** không đổi nghĩa, không tái sử dụng một mã cho việc khác.

| HTTP | code | Khi nào |
|---|---|---|
| 400 | `bad_request` | Thân không phải JSON, header sai dạng |
| 400 | `idempotency_key_required` | POST thiếu `Idempotency-Key` (R-51) |
| 401 | `unauthenticated` | Thiếu hoặc sai token, sai issuer/audience, hết hạn |
| 403 | `forbidden` | Thiếu vai |
| 403 | `mfa_required` | Bề mặt Admin khi token chưa qua yếu tố thứ hai |
| 403 | `self_approval_forbidden` | Tự phê duyệt thay đổi do chính mình đặt (R-56) |
| 403 | `module_not_enabled` | Route của một module `enable: per_tenant` đã tắt cho đơn vị (tenant) người gọi (R-MOD-08, W1.4). Thân có `module` (vd `pf/geo`). Module lõi/`always` không bao giờ trả mã này |
| 403 | `node_scope_required` | Người dùng có vai/cấp gắn Nút — quản lý HTX (`coop_manager`), cán bộ KN (`kn_officer`) không kèm vai tỉnh/quốc gia/`platform_admin`, ngữ cảnh phiên Cấp Xã (`kn_xa`) — mà không có đơn vị công tác (`org_ref`/Nút của lần gán). `db.ForModule` không mở giao dịch của module (FD, rủi ro R-5 của RLS `p_scope`, docs/design/cooperative.md §18.4). Cấp Tỉnh/Quốc gia/Admin và consumer/job không bị xét |
| 404 | `not_found` | Đường dẫn không tồn tại |
| 405 | `method_not_allowed` | Phương thức HTTP không được hỗ trợ |
| 409 | `idempotency_in_progress` | Yêu cầu cùng khóa đang chạy |
| 409 | `conflict` | Xung đột dữ liệu chung |
| 413 | `payload_too_large` | Vượt giới hạn thân request |
| 422 | `validation_failed` | Dữ liệu không hợp lệ, xem `errors[]` |
| 422 | `idempotency_key_reused` | Cùng khóa, khác nội dung, khác người gọi hoặc khác route |
| 500 | `internal_error` | Lỗi hệ thống. Chi tiết chỉ nằm trong log, tra theo `trace_id` |

**CORS (httpx.CORS, `AG_CORS_ORIGINS`):** preflight (`OPTIONS` + `Access-Control-Request-Method`) từ origin không nằm trong danh sách trả `403` **không có thân và không có mã** (trình duyệt không đọc được thân của preflight). Preflight hợp lệ trả `204`. Request thường từ origin lạ vẫn được xử lý và trả mã như trên nhưng không có header CORS.

## Mã của module

Mã lỗi của module có dạng `<module>.<lỗi>`.

**Module mới (từ 13/10/2026):** ghi mã vào tệp riêng `docs/errors/<cụm>-<module>.md` (vd `docs/errors/pf-price.md`), không thêm mục vào tệp này — tránh xung đột gộp giữa các gói song song. Quy ước và danh sách: [errors/README.md](errors/README.md). Các mục dưới đây giữ nguyên chỗ cũ (kiểm thử web đọc chúng).

| HTTP | code | Module |
|---|---|---|
| 404 | `party.consent_not_found` | pf/party |
| 409 | `party.consent_id_reused` | pf/party: `id` do client sinh đã dùng cho bản ghi khác. Qua pf/sync (entity `consent`) là mã trong kết quả `rejected`; các lỗi kiểm dữ liệu của Sink đồng ý trả `validation_failed` với `errors[]` (`op`, `payload`, `payload.subject_ref`, `purpose`…), thiếu vai `consent_writer` trả `forbidden` |
| 400 | `vault.purpose_required` | vault/identity: thao tác thiếu mục đích (header `X-Purpose` hoặc trường `purpose`), R-42 |
| 404 | `vault.not_found` | vault/identity: không có chủ thể trong tenant của token, hoặc tra cứu không thấy |
| 409 | `vault.duplicate` | vault/identity: trùng SĐT hoặc CCCD trong tenant; problem có thêm `ref` và `public_key` của chủ thể cũ |
| 410 | `vault.erased` | vault/identity: chủ thể đã bị xóa định danh (RB-3); khóa bí mật đã hủy |
| 422 | `vault.unwrap_failed` | vault/identity: `wrapped_dek` không mở được bằng khóa của chủ thể |
| 429 | `vault.quota_exceeded` | vault/identity: người yêu cầu vượt hạn mức Lookup/Resolve (`AG_VAULT_QUOTA_PER_HOUR`/`_BURST`); problem có `retry_after_s`. Mục đích ngoài danh mục của thao tác → 422 `validation_failed` (trường `purpose`); Resolve/Unwrap thiếu MFA khi `AG_VAULT_REQUIRE_MFA` bật → 403 `mfa_required` |
| 422 | `vault.section_invalid` | vault/identity (W11.22, vault 000004): ngăn hồ sơ không có, mục đích không phải mục đích của ngăn (`hrm.profile` ↔ ngăn `hrm.profile`, `hrm.sensitive` ↔ ngăn `hrm.sensitive`), trường không thuộc ngăn hoặc quá dài |
| 503 | `vault.profiles_unsupported` | client của kho: hiện thực được nối không có phần mở rộng hồ sơ (`client.Profiles`) — lỗi cấu hình |
| 502/503 | `vault.unavailable` | client của kho: kho định danh không phản hồi hoặc lỗi hệ thống |
| 404 | `masterdata.admin_unit_not_found` | pf/masterdata: không có đơn vị hành chính với mã đó tại thời điểm tra (hoặc đã bãi bỏ không có kế thừa) |
| 409 | `masterdata.admin_unit_conflict` | pf/masterdata: nhập danh mục có phiên bản `(code, valid_from)` đã có với nội dung khác — chỉ được đóng hiệu lực phiên bản đang mở |
| 409 | `masterdata.admin_unit_overlap` | pf/masterdata: phiên bản mới chồng lấp hiệu lực với phiên bản khác của cùng mã |
| 409 | `masterdata.admin_unit_name_taken` | AH-271: tên tỉnh hoặc tên xã trong cùng tỉnh đã có, kể cả mục ngừng sử dụng; so tên tiếng Việt không phụ thuộc locale DB |
| 409 | `masterdata.admin_unit_changed` | AH-271: phiên bản quản trị đã thay đổi; tải lại tên/trạng thái trước khi sửa |
| 422 | `masterdata.admin_unit_import_invalid` | AH-271: tệp tỉnh/xã sai mẫu Tên/Cấp/Tỉnh trực thuộc, có công thức hoặc vượt 500 dòng/2 MB; từ chối cả tệp |
| 422 | `masterdata.admin_unit_invalid_reference` | pf/masterdata: đơn vị cha không bao trọn khoảng hiệu lực, hoặc đơn vị kế thừa không có hiệu lực tại `valid_to` |
| 404 | `masterdata.catalog_not_found` | pf/masterdata: tên danh mục không tồn tại |
| 404 | `masterdata.catalog_item_not_found` | pf/masterdata: không có mục danh mục |
| 409 | `masterdata.catalog_item_exists` | pf/masterdata: mã đã có trong danh mục (kể cả mục đã ngừng dùng) |
| 409 | `masterdata.catalog_item_state` | pf/masterdata: ngừng dùng mục đã ngừng, hoặc dùng lại mục đang dùng |
| 422 | `masterdata.farm_stage_invalid` | pf/masterdata: loại máy gắn khâu sản xuất không có hoặc đã ngừng dùng |
| 409 | `masterdata.catalog_item_name_taken` | pf/masterdata (KN v7.7 FN-AD-04.05): danh mục đã có mục khác cùng tên (không phân biệt hoa/thường tiếng Việt). Loại cây (crop), giống (rice_variety), AH-2, và mùa vụ (season), AH-7: so theo tên đã bỏ khoảng trắng thừa, không phân biệt hoa/thường; loại cây trùng trong các loại cây, giống trùng trong cùng loại cây, mùa vụ trùng trong toàn danh mục mùa vụ; mục đã ẩn vẫn tính, mục đã xóa không tính |
| 409 | `masterdata.crop_type_has_visible_varieties` | pf/masterdata (AH-2): ẩn hoặc xóa loại cây khi còn giống đang hiển thị — detail nêu số giống |
| 409 | `masterdata.crop_type_hidden` | pf/masterdata (AH-2): hiện lại giống khi loại cây của giống đang ẩn |
| 409 | `masterdata.catalog_item_read_only` | pf/masterdata (AH-2): sửa, ẩn, xóa mục crop cũ có nhóm cha (không còn là loại cây) — chỉ xem |
| 422 | `masterdata.catalog_delete_unsupported` | pf/masterdata (AH-2): thao tác xóa chỉ có với loại cây (crop), giống (rice_variety) và mùa vụ (season, AH-7) |
| 503 | `masterdata.dependency_unavailable` | pf/masterdata (AH-2): không hỏi được nguồn tham chiếu của module khác khi xóa loại cây, giống, mùa vụ — không đổi gì |
| 422 | `masterdata.catalog_ref_invalid` | pf/masterdata (KN v7.7 FN-AD-04.05): cây trồng gắn nhóm không phải nhóm cấp 1 đang dùng (hoặc chính nó); sâu bệnh gắn cây trồng bị ảnh hưởng không có/đã ngừng dùng |
| 409 | `masterdata.cnts_stamp_taken` | pf/masterdata (W11.41, BRD CNTS FN-06): mã số khắc mộc dấu GS/GC đã thuộc cơ sở giết mổ khác (kể cả cơ sở đã ngừng dùng — mã là định danh, không tái dùng); `field` chỉ mã → cơ sở đang giữ |
| 422 | `masterdata.cnts_commune_invalid` | pf/masterdata (W11.41, FN-06 BR-02): cơ sở giết mổ trỏ mã không phải xã/phường/đặc khu có hiệu lực tại ngày áp dụng (`valid_from`) |
| 404 | `masterdata.param_not_found` | pf/masterdata: không có phiên bản tham số ĐÃ PHÊ DUYỆT có hiệu lực tại thời điểm tra |
| 404 | `masterdata.param_version_not_found` | pf/masterdata: không có phiên bản tham số |
| 409 | `masterdata.param_invalid_transition` | pf/masterdata: trạng thái không cho phép (gửi duyệt khi không phải nháp; duyệt/từ chối khi chưa gửi hoặc đã quyết định) |
| 403 | `masterdata.param_not_setter` | pf/masterdata: gửi duyệt phiên bản do người khác đặt |
| 422 | `masterdata.param_threshold_order` | pf/masterdata: mốc ngưỡng CGH (QT-02) lệch thứ tự so với hai mốc đã duyệt tại ngày hiệu lực — phải Cần chú ý < Đủ < Thừa (kiểm khi đề xuất và khi duyệt) |
| 422 | `masterdata.param_correction_required` | pf/masterdata: đã có bản duyệt cùng `effective_from` — phải nêu `correction_reason` (bản ghi bù) |
| 422 | `masterdata.param_percent_thresholds` | pf/masterdata: bộ ngưỡng % của quy chuẩn hiển thị GIS (`geo.hub_capacity_warn_pct` < `geo.hub_capacity_full_pct`) lệch thứ tự hoặc ngoài 0–100 % — "Ngưỡng % phải tăng dần và nằm trong khoảng 0–100%." (GIS US-CFG-01 AC-2; kiểm khi đề xuất và khi duyệt). Mã màu sai định dạng trả `validation_failed` trường `text`: "Mã màu không đúng định dạng HEX (ví dụ: #1E90FF)." |
| 404 | `masterdata.param_no_default` | pf/masterdata: khóa không có giá trị mặc định nhúng để "Khôi phục mặc định" (GIS US-CFG-02 AC-2) |
| 422 | `masterdata.catalog_import_invalid` | pf/masterdata: tệp nhập danh mục (HTX US-CAT-02; CSV UTF-8 hoặc .xlsx) sai mẫu — thiếu cột `catalog`/`code`/`name`, ô công thức, quá 500 dòng hoặc 2 MB — từ chối cả tệp (dòng lỗi riêng lẻ nằm trong `rows[].reason`, không phải lỗi HTTP) |
| 404 | `masterdata.catalog_import_not_found` | pf/masterdata: không có lần nhập danh mục với mã đó trong tenant |

Tự phê duyệt hoặc tự từ chối phiên bản tham số của chính mình trả mã chung `self_approval_forbidden` (R-56).
| 404 | `party.org_not_found` | pf/party: không có tổ chức/HTX, hoặc nằm ngoài phạm vi đọc (không lộ sự tồn tại) |
| 409 | `party.org_code_taken` | pf/party: mã tổ chức đã dùng trong tenant |
| 409 | `party.tax_code_taken` | pf/party: mã số thuế đã gắn với HTX khác trong tenant; `existing_ref` là HTX đang giữ |
| 422 | `party.invalid_hierarchy` | pf/party: cấp trên không hợp lệ cho loại tổ chức, tạo vòng khi di chuyển, hoặc đơn vị hành chính không thuộc địa bàn cấp trên; KN v7.7 FN-AD-04.02: di chuyển Nút cấp 1 (TTKNQG), cấp 2 (TTKN tỉnh) sang cha khác, bảo đảm Nút xã cho Nút không phải TTKN tỉnh |
| 409 | `party.org_state_conflict` | pf/party: trạng thái không cho phép (đã vô hiệu hóa, đang hoạt động, HTX đã ngừng, không có thay đổi) |
| 409 | `party.org_has_active_children` | pf/party: vô hiệu hóa tổ chức còn tổ chức con đang hoạt động; `active_children` là số con |
| 403 | `party.out_of_scope` | pf/party: ghi ngoài phạm vi TW → Tỉnh → Xã của người gọi (ADR-0009) |
| 503 | `party.dependency_unavailable` | pf/party: chưa nối hoặc không gọi được masterdata / kho định danh (kể cả `GET /v1/me` của cán bộ TTKN tỉnh khi chưa nối danh mục đơn vị hành chính); `GET /v1/cooperatives/{ref}/deactivation-preview` không đọc được vụ/nhật ký của pf/cropcycle (HTX US-HTXSTATUS-01 AC-1) |
| 422 | `party.import_invalid` | pf/party: tệp nhập (nông hộ, cây tổ chức; CSV UTF-8 hoặc .xlsx) sai mẫu — thiếu cột bắt buộc, sai định dạng, không phải UTF-8, tệp .xls cũ, ô công thức (không tính công thức; `detail` nêu ô), quá số dòng/dung lượng — từ chối cả tệp |
| 409 | `party.cooperative_name_taken` | pf/party: "Tên HTX này đã tồn tại, vui lòng chọn tên khác." — sao chép hồ sơ HTX (`POST /v1/cooperatives/{ref}/copy`, HTX US-HTX-03 AC-3) hoặc dòng nhập HTX (`POST /v1/cooperatives/import`, lý do theo dòng) trùng tên HTX đã có (không phân biệt hoa thường); `existing_ref` là HTX đang giữ tên |
| 409 | `party.cooperative_profile_pending` | pf/party, AH-283: ý định sửa hồ sơ chưa hoàn tất ở các owner. Giữ nguyên dữ liệu và Idempotency-Key để thử lại thao tác trước; không mở thao tác mới trên cùng HTX. |
| 503 | `vault.household_scope_unavailable` | vault/identity, AH-285: không xác minh được phạm vi định danh hộ từ owner; không trả PII hoặc suy thiếu nguồn thành quyền xem toàn bộ. |
| 409 | `vault.household_national_id_taken` | AH-285: CCCD đã tồn tại trong tenant; không tạo/sửa hộ, không trả tham chiếu của hộ đang giữ CCCD. |
| 409 | `vault.household_phone_taken` | AH-285: SĐT đã được sử dụng; phân biệt với CCCD trùng. |
| 409 | `party.cooperative_in_use` | pf/party, AH-283: không xóa HTX đã phát sinh dữ liệu. `detail` nêu chính xác số hộ và tài khoản, kể cả hộ ngừng hoạt động và tài khoản lịch sử; các trường `pending_accounts`, `has_sharing`, `has_business` giải thích nguồn chặn khác. |
| 409 | `party.cooperative_profile_changed` | pf/party, AH-283: `expected_revision` không còn là phiên bản hiện tại; tải lại hồ sơ trước khi sửa. |
| 409 | `party.household_phone_taken` | pf/party: sao chép nông hộ với SĐT/CCCD đã có trong kho định danh — trong `POST /v1/households/copy` thành lý do dòng "SĐT đã tồn tại" (HTX US-HH-02 AC-4) |
| 409 | `party.household_has_production` | AH-285: hộ có bất kỳ lịch sử vụ hoặc phiếu thu gom do owner công bố; chặn xóa, gợi ý Ngừng tham gia. |
| 404 | `party.household_contact_unavailable` | pf/party: `GET /v1/households/{ref}/contact` — chủ hộ chưa có SĐT hợp lệ hoặc đã xóa định danh (HTX US-HH-03) |
| 404 | `party.household_not_found` | pf/party: `POST /v1/households/{ref}/membership` — nông hộ không có hoặc ngoài phạm vi (không lộ sự tồn tại); KN v7.7: cả `PUT /v1/kn/households/{ref}`, `GET …/log` ngoài phạm vi ngữ cảnh phiên |
| 403 | `party.read_only` | pf/party (KN v7.7 FN-XA-03.03): ngữ cảnh phiên Cấp Tỉnh (`kn_tinh`) hoặc Cấp Quốc gia (`kn_tw`) ghi vào `/v1/kn/cooperatives*`, `/v1/kn/households*` — chỉ xem (BRD §5.1) |
| 422 | `party.support_reason_required` | pf/party (KN v7.7): chế độ hỗ trợ Admin ghi HTX/nông hộ thiếu lý do (header `X-AG-Reason` ≥ 10 ký tự, FN-AD-04.07). KN v7.7 (P7) cũng dùng lại `party.out_of_scope` (thêm HTX / lọc `commune` ngoài xã phụ trách), `party.org_not_found` (HTX ngoài phạm vi ngữ cảnh phiên), `party.org_state_conflict` (sửa HTX đã vô hiệu hóa qua `PUT /v1/kn/cooperatives/{ref}`) |
| 409 | `party.membership_unchanged` | pf/party: nông hộ đã ở đúng trạng thái thành viên HTX yêu cầu |
| 422 | `party.membership_reason_required` | pf/party: đổi thành viên HTX phải nêu lý do 10–500 ký tự |
| 404 | `party.share_grant_not_found` | pf/party (ADR-0020): không có cấp quyền chia sẻ trong tenant bên cấp của người gọi (bên nhận không xem được sổ của bên cấp) |
| 409 | `party.share_grant_state` | pf/party (ADR-0020): chỉ duyệt được bản `proposed` còn hạn; bản đã thu hồi không thao tác được nữa. W4.1: `POST /v1/share-grants/{id}/reviews` chỉ nhận cấp phép đang hiệu lực |
| 503 | `share.read_log_unavailable` | internal/shared/shareread (W4.2, ADR-0030 mục 4): yêu cầu có `X-Purpose` đã đọc tại chỗ dữ liệu của đơn vị khác qua cấp phép chia sẻ (nhánh `p_share` của RLS) nhưng không ghi được sự kiện gộp `pf.party.share_read.recorded` — phản hồi bị bỏ, không trả dữ liệu (đóng khi lỗi). Thử lại |
| 422 | `party.share_table_not_shared` | pf/party (W4.1, ADR-0030 mục 2–3): `POST /v1/share-grants` với `grant_class = intra_platform` — `module_table` (`<module>:<share>`) không có trong `shares` của `module.yaml` module chủ (danh mục `modreg`), hoặc module không tồn tại. Chỉ bảng khai `shares` mới mang nhánh `share_scope` (R-DB-08) |
| 403 | `party.share_grant_missing` | pf/party (ADR-0020): bề mặt đối tác `/v1/partner/*` — tenant người gọi không có cấp quyền chia sẻ ĐANG HIỆU LỰC (đã duyệt, trong hạn, chưa thu hồi) có loại dữ liệu này, hoặc `grantor` không cấp cho tenant người gọi. Cũng trả cho `GET /v1/cropcycle/htx-collection/responses` (bí danh). G5 (ADR-0022): `GrantLookup.ActiveGrant` của Public API trả mã này khi bên thứ ba không có cấp quyền `dp_*` đang hiệu lực tại thời điểm gọi, hoặc khi loại không phải `dp_*` (cổng không vai OIDC chỉ mở cho sản phẩm dữ liệu) — `cmd/api-public` đổi thành 403 `apiclient.forbidden`. W5.5 (ADR-0033 §2): cổng tích hợp còn mở loại feed lớp partner (`party/port.FeedKinds` — `cooperative_directory`, `plot_directory`); `GET /v1/feeds/{feed}` của feed lớp partner trả NGUYÊN mã này (không đổi thành `apiclient.forbidden`) khi bên gọi không có / đã bị thu hồi cấp quyền `grant_kind` — bộ điều hợp feed của `mkg/fieldops` dựa vào mã này để xóa bản sao danh bạ |
| 422 | `party.share_grantor_ambiguous` | pf/party (ADR-0020): nhiều tenant bên cấp cùng cấp loại dữ liệu này cho tenant người gọi — truyền tham số `grantor` |
| 404 | `party.partner_not_found` | pf/party (ADR-0020): `GET /v1/partner/cooperatives/{ref}` — bên cấp không có HTX này (lần đọc vẫn được ghi sổ) |
| 503 | `party.partner_audit_unavailable` | pf/party (ADR-0020): không ghi được sổ đọc `pf_party.partner_read_log` — bề mặt đối tác (`/v1/partner/*`) và Public API (`api-public`, K-05) không trả dữ liệu chưa ghi sổ |
| 404 | `party.department_not_found` | pf/party (KN v7.7 FN-AD-04.03): không có phòng ban (hoặc đã xóa khi tra theo mã) |
| 409 | `party.department_code_taken` | pf/party (FN-AD-04.03): mã phòng ban đã có trong đơn vị — kể cả phòng ban đã xóa (mã không tái sử dụng) |
| 409 | `party.department_state` | pf/party (FN-AD-04.03): phòng ban đã ở trạng thái yêu cầu, hoặc đã xóa |
| 409 | `party.department_in_use` | pf/party (FN-AD-04.03): xóa phòng ban còn tài khoản hoặc dữ liệu (`accounts`, `records` trong thân lỗi) — chuyển Ngưng hoạt động |
| 409 | `party.department_not_open` | pf/party (UR-KT-02): menu/ngữ cảnh của phòng ban chưa "Đang áp dụng" |
| 422 | `party.department_unit_invalid` | pf/party (FN-AD-04.03): phòng ban chỉ khai báo cho Nút cấp 1 (TTKNQG) hoặc cấp 2 (TTKN tỉnh) đang hoạt động |
| 404 | `party.region_not_found` | pf/party (KN v7.7 FN-AD-04.02): không có khu vực |
| 409 | `party.region_code_taken` | pf/party (FN-AD-04.02): mã khu vực đã có trong tỉnh |
| 409 | `party.region_state` | pf/party (FN-AD-04.02): khu vực đã ở trạng thái yêu cầu; gán lại đúng khu vực hiện tại; bỏ gán xã chưa có khu vực |
| 409 | `party.region_in_use` | pf/party (FN-AD-04.02): ngừng dùng khu vực còn xã được gán (`communes` trong thân lỗi) |
| 422 | `party.region_node_invalid` | pf/party (FN-AD-04.02): gán khu vực cho Nút không phải xã (extension_team) đang hoạt động, hoặc khu vực không đang dùng / không thuộc tỉnh của xã |
| 404 | `party.module_not_found` | pf/party (W1.4, R-MOD-08): `POST /v1/modules/{zone}/{name}/enablement`, `GET …/log` — tên module không có trong danh mục (module.yaml) |
| 409 | `party.module_always_on` | pf/party (W1.4): bật/tắt module `enable: always` (lõi, `mkg/*`, `pf/extdata`) — chỉ module `per_tenant` bật/tắt theo đơn vị |
| 409 | `party.module_enablement_state` | pf/party (W1.4): module đã ở trạng thái yêu cầu (bật module đang bật — kể cả mặc định chưa có dòng sổ — hoặc tắt module đang tắt) |
| 403 | `party.menu_audience_forbidden` | pf/party (UR-KT-02): người gọi xin menu của vai KN mình không có (Admin xem được mọi cấp — FN-AD-04.07), hoặc khác ngữ cảnh phiên |
| 404 | `party.seed_unavailable` | pf/party (KN v7.7): không có dữ liệu nền (khu vực) cho tỉnh này — hiện chỉ An Giang (91), tạm chờ Q-04 |
| — | `party.valve_share_grant_missing` | pf/party (ADR-0020), lỗi consumer (không phải HTTP): phong bì van MKG (`hub_facility`, `hub_capacity`, `collection_schedule`, `htx_collection_statement`, `mrv_collection_evidence`) mang tenant chưa được bên cấp nào cấp loại `valve_*` tương ứng → consumer `pf.geo.hub_valve` / `pf.cropcycle.htx_collection_valve` / `pf.mrv.collection_evidence` trả lỗi, giao lại rồi DLQ (R-62). Duyệt cấp quyền rồi chuyển lại từ DLQ (xử lý idempotent) |
| 403 | `sync.device_unregistered` | pf/sync: thiếu/sai header `X-Device-Id`, thiết bị chưa đăng ký trong tenant, hoặc đăng ký bởi tài khoản khác |
| 403 | `sync.device_revoked` | pf/sync: thiết bị đã bị thu hồi — app **xóa dữ liệu cục bộ** và khóa token; đăng ký lại cùng mã cũng trả mã này |
| 409 | `sync.device_taken` | pf/sync: `device_id` đã được tài khoản khác đăng ký |
| 404 | `sync.device_not_found` | pf/sync (Admin): không có thiết bị trong tenant |
| 409 | `sync.device_already_revoked` | pf/sync (Admin): thiết bị đã bị thu hồi trước đó |
| 400 | `sync.cursor_invalid` | pf/sync: con trỏ pull bị sửa (HMAC sai), sai định dạng, hoặc của thiết bị/tenant khác — pull lại không có `cursor` |
| — | `sync.unknown_entity` | pf/sync push: mã trong kết quả `rejected` của một bản ghi — entity không có module nhận |
| — | `sync.sink_failed` | pf/sync push: mã trong kết quả `rejected` — module nhận lỗi hệ thống; máy **giữ và tự gửi lại**, không bắt người dùng tạo bản ghi bù |
| 404 | `sync.conflict_not_found` | pf/sync (Admin): không có xung đột |
| 409 | `sync.conflict_state` | pf/sync (Admin): xung đột đã được đóng |
| 422 | `sync.conflict_resolution_invalid` | pf/sync (Admin, US-SYNC-03): `resolution = keep_version` mà `resolved_record_id` không phải bản ghi của xung đột, hoặc `correction` trỏ lại bản ghi của xung đột |
| 422 | `sync.file_checksum_mismatch` | pf/sync → pf/evidence (W6.5): SHA-256 của `blob` khác `meta.sha256_ciphertext` |
| 409 | `sync.file_ref_taken` | pf/sync → pf/evidence (W6.5): `file_ref` đã dùng cho tệp có bản mã khác |
| 404 | `sync.file_not_found` | pf/sync → pf/evidence (W6.5): không có tệp minh chứng trong tenant |
| 400 | `sync.purpose_required` | pf/sync → pf/evidence (W6.5): đọc tệp minh chứng thiếu header `X-Purpose` (R-42) |
| 403 | `sync.purpose_not_allowed` | pf/sync → pf/evidence (W6.5): mục đích không phải `mrv.evidence` hoặc `extension.field_support` |
| 403 | `sync.consent_missing` | pf/sync → pf/evidence (W6.5): chủ thể chưa đồng ý (hoặc đã rút) cho mục đích đọc tệp |
| 503 | `sync.dependency_unavailable` | pf/sync: chưa cấu hình kho đối tượng hoặc kho định danh |
| 422 | `mrv.consent_missing` | pf/mrv: minh chứng gắn `household_ref` nhưng nông hộ chưa đồng ý mục đích `mrv.evidence` (mục 10.5). Đồng bộ ngoại tuyến trả `rejected` với cùng mã |
| 403 | `mrv.out_of_scope` | pf/mrv: thu minh chứng hoặc xuất gói cho đơn vị ngoài phạm vi TW → Tỉnh → Xã của người gọi (ADR-0009) |
| 422 | `mrv.catalog_version_unavailable` | pf/mrv: loại minh chứng chưa có phiên bản danh mục ĐÃ DUYỆT, hoặc `catalog_version` ghim tới phiên bản không tồn tại/chưa duyệt |
| 404 | `mrv.catalog_version_not_found` | pf/mrv: không có phiên bản danh mục (Admin API), hoặc chưa có bản đã duyệt (Application API) |
| 409 | `mrv.catalog_invalid_transition` | pf/mrv: trạng thái phiên bản danh mục không cho phép (gửi duyệt khi không phải nháp; duyệt/từ chối khi chưa gửi hoặc đã quyết định) |
| 403 | `mrv.catalog_not_setter` | pf/mrv: gửi duyệt phiên bản danh mục do người khác đặt |
| 404 | `mrv.evidence_not_found` | pf/mrv: không có minh chứng, hoặc nằm ngoài phạm vi đọc (không lộ sự tồn tại); `supersedes_id` không tồn tại |
| 409 | `mrv.evidence_id_reused` | pf/mrv: `id` do máy sinh đã dùng cho bản ghi khác |
| 409 | `mrv.evidence_superseded` | pf/mrv: sửa sai hoặc duyệt một phiên bản đã có bản ghi bù mới hơn — thao tác trên bản hiện hành |
| 409 | `mrv.review_exists` | pf/mrv: phiên bản minh chứng đã có quyết định duyệt; sửa sai tạo phiên bản mới chờ duyệt lại |
| 403 | `mrv.reviewer_is_capturer` | pf/mrv: người duyệt đã thu (hoặc sửa) một phiên bản của chính chuỗi minh chứng này |
| 404 | `mrv.export_not_found` | pf/mrv: không có yêu cầu xuất, hoặc bộ lọc của job vượt phạm vi người gọi |
| 409 | `mrv.export_not_ready` | pf/mrv: gói chưa dựng xong (`queued`) hoặc job hỏng (`failed`) |
| 503 | `mrv.dependency_unavailable` | pf/mrv: chưa nối phạm vi, kiểm đồng ý hoặc kho đối tượng |
| 404 | `mrv.season_not_found` | pf/mrv G3: vụ chưa được liên kết (chưa nhận `pf.cropcycle.season.*`) hoặc nằm ngoài phạm vi đọc (không lộ sự tồn tại) |
| 404 | `mrv.farm_log_not_found` | pf/mrv G3: nhật ký HTX (`log_ref`) chưa được liên kết vào vụ này |
| 409 | `mrv.comparison_exists` | pf/mrv G3 (KN US-MRV-02): cặp nhật ký ↔ minh chứng đã có kết quả đối chiếu — sửa bằng bản ghi bù (`supersedes_id` + `correction_reason`) |
| 409 | `mrv.comparison_superseded` | pf/mrv G3: `supersedes_id` trỏ tới kết quả đối chiếu đã có bản ghi bù mới hơn |
| 404 | `mrv.comparison_not_found` | pf/mrv G3: `supersedes_id` không tồn tại hoặc không thuộc cặp nhật ký ↔ minh chứng này |
| 404 | `mrv.method_not_found` | pf/mrv G3 (Admin API): không có phiên bản phương pháp ước tính |
| 409 | `mrv.method_invalid_transition` | pf/mrv G3: phiên bản phương pháp đã duyệt/từ chối (bất biến) |

Tự phê duyệt phiên bản danh mục trường MRV của chính mình trả mã chung `self_approval_forbidden` (R-56).
| 404 | `content.document_not_found` | pf/content: không có tài liệu, chưa xuất bản/đã gỡ (bề mặt người đọc), hoặc ngoài phạm vi (không lộ sự tồn tại) |
| 404 | `content.library_item_not_found` | pf/content (US-LIB-05): bỏ lưu tài liệu chưa có trong danh mục cá nhân |
| 404 | `content.version_not_found` | pf/content: không có phiên bản với số đó |
| 403 | `content.out_of_scope` | pf/content: soạn/duyệt ngoài phạm vi TW → Tỉnh → Xã (cán bộ tỉnh soạn phạm vi toàn quốc hoặc tỉnh khác; người duyệt tỉnh xuất bản tài liệu toàn quốc) |
| 403 | `content.kind_not_allowed` | pf/content: TTKN tỉnh soạn quy trình kỹ thuật chuẩn (KN BR-06 — tỉnh dùng loại `supplement`) |
| 409 | `content.invalid_transition` | pf/content: trạng thái không cho phép (gửi duyệt khi không phải bản nháp mới nhất, xuất bản khi chưa gửi duyệt, soạn tiếp khi đang chờ duyệt, gỡ lần hai) |
| 422 | `content.parent_invalid` | pf/content: bản bổ sung địa phương không gắn quy trình chuẩn quốc gia đã xuất bản |
| 422 | `content.tag_invalid` | pf/content: nhãn phân loại không có hoặc đã ngừng dùng trong danh mục pf/masterdata |
| 422 | `content.audience_invalid` | pf/content: mã đơn vị của phạm vi áp dụng không có, sai cấp, hoặc các xã khác tỉnh |
| 422 | `content.attachment_not_found` | pf/content: phiên bản chọn tệp không thuộc tài liệu |
| 413 | `content.file_too_large` | pf/content: tệp vượt 15 MB |
| 415 | `content.file_type_not_allowed` | pf/content: loại tệp không nhận (đính kèm: PDF, .docx, JPEG/PNG/WebP, MP4; trích: Word/PDF) — theo chữ ký nội dung, không theo tên |
| 422 | `content.checksum_mismatch` | pf/content: SHA-256 khai báo không khớp nội dung tệp |
| 422 | `content.extract_unsupported` | pf/content: không trích được chữ — PDF ảnh scan (không có lớp chữ, không OCR), PDF mã hóa, phông PDF không giải mã được, tệp .doc cũ; lý do ở `detail` — soạn thủ công |
| 422 | `content.extract_failed` | pf/content: tệp Word/PDF hỏng, không đọc được, hoặc Word không có chữ — soạn thủ công (HTX US-CMS-02 AC-2) |
| 503 | `content.dependency_unavailable` | pf/content: chưa nối ScopeResolver (pf/party), danh mục (pf/masterdata) hoặc kho đối tượng |

Người duyệt xuất bản phiên bản do chính mình soạn trả mã chung `self_approval_forbidden` (R-56).
| 404 | `extension.task_not_found` | pf/extension: không có nhiệm vụ hỗ trợ, hoặc nằm ngoài phạm vi xã/tỉnh (không lộ sự tồn tại) |
| 409 | `extension.task_state_conflict` | pf/extension: trạng thái nhiệm vụ không cho phép sự việc này (vd tiếp nhận khi chưa được giao, thao tác trên nhiệm vụ đã hoàn thành) |
| 403 | `extension.not_assignee` | pf/extension: tiếp nhận/cập nhật/hoàn thành nhiệm vụ không được giao cho mình |
| 422 | `extension.assignee_invalid` | pf/extension: người được giao chưa có trong danh bạ, đã ngừng, hoặc không phụ trách xã (hay tỉnh) của nhiệm vụ |
| 403 | `extension.out_of_scope` | pf/extension: ghi hoặc xem ngoài phạm vi TW → Tỉnh → Xã của người gọi (ADR-0009); quản lý HTX tạo yêu cầu cho HTX khác |
| 404 | `extension.directive_not_found` | pf/extension: không có chỉ đạo, hoặc người gọi không phải người nhận/giám sát vùng nhận |
| 403 | `extension.not_directive_target` | pf/extension: xác nhận đã đọc chỉ đạo mà mình không thuộc danh sách nhận |
| 422 | `extension.no_directive_targets` | pf/extension: vùng đã chọn chưa có cán bộ nào trong danh bạ — không ban hành chỉ đạo rỗng |
| 404 | `extension.report_not_found` | pf/extension: không có báo cáo hiện trường (hoặc ngoài phạm vi) |
| 409 | `extension.period_closed` | pf/extension: kỳ báo cáo đã chốt ở tỉnh — không nhận báo cáo mới, chỉ bản ghi bù có lý do (KN US-DASH-02 AC-2); kèm `period`, `province_code` |
| 422 | `extension.correction_reason_required` | pf/extension: bản ghi bù (`supersedes_id` / op `correct`) thiếu lý do hoặc lý do dưới 10 ký tự |
| 409 | `extension.report_superseded` | pf/extension: sửa trên phiên bản báo cáo không còn hiện hành |
| 422 | `extension.catalog_code_invalid` | pf/extension: mã giống/vụ/sâu bệnh không có hoặc đã ngừng dùng trong danh mục dùng chung (FR-01 BR-01) |
| 422 | `extension.cooperative_invalid` | pf/extension: HTX không tồn tại, đã ngừng hoạt động hoặc không thuộc xã đã chọn |
| 422 | `extension.unit_invalid` | pf/extension: mã đơn vị hành chính không còn hiệu lực hoặc sai cấp (nhiệm vụ/báo cáo gắn xã; chốt kỳ theo tỉnh) |
| 404 | `extension.staff_not_found` | pf/extension: cán bộ chưa có (hoặc đã ngừng) trong danh bạ trực |
| 404 | `extension.contact_unavailable` | pf/extension: cán bộ trong danh bạ chưa khai số điện thoại ở tài khoản (hoặc tài khoản đã khóa) — không gọi/nhắn 1 chạm được (US-DIR-02) |
| 403 | `extension.farmer_household_required` | pf/extension: tài khoản nông dân chưa liên kết nông hộ nào (HTX US-SUPPORT-01) |
| 422 | `extension.household_invalid` | pf/extension: `household_ref` của yêu cầu hỗ trợ không thuộc tài khoản, hoặc tài khoản có nhiều nông hộ mà không chọn |
| 404 | `extension.support_request_not_found` | pf/extension: không có yêu cầu hỗ trợ |
| 409 | `extension.id_reused` | pf/extension: `id` do máy sinh đã dùng cho bản ghi khác |
| 503 | `extension.dependency_unavailable` | pf/extension: chưa nối pf/party (phạm vi) hoặc pf/masterdata (đơn vị, danh mục); consumer `pf.extension.gps_log` chưa nối log GPS pf/geo (sự kiện được giao lại) |
| 404 | `extension.program_report_not_found` | pf/extension: không có báo cáo tiến độ Đề án (FR-03), hoặc ngoài phạm vi đọc |
| 409 | `extension.program_report_approved` | pf/extension: phiên bản tiến độ Đề án đã được duyệt |
| 404 | `extension.schedule_not_found` | pf/extension (KN v7.7 P5): không có lịch công tác, hoặc ngoài phạm vi (Cấp Xã: không phải lịch của mình; Cấp Tỉnh: khác phòng ban/tỉnh) — không lộ sự tồn tại |
| 409 | `extension.schedule_state_conflict` | pf/extension: trạng thái lịch không cho phép thao tác (vd lưu nháp khi đang Chờ duyệt/Đã duyệt — điều chỉnh bằng Gửi duyệt; duyệt lịch không ở Chờ duyệt); kèm `status` |
| 409 | `extension.schedule_version_conflict` | pf/extension: `base_version`/`version` khác phiên bản hiện hành (máy ngoại tuyến hoặc người duyệt xem bản cũ) — tải lại; kèm `current_version` |
| 409 | `extension.week_locked` | pf/extension: tuần đã kết thúc — lịch bị khóa, chỉ xem (FN-TI-02.07, FN-XA-03.08) |
| 403 | `extension.not_schedule_approver` | pf/extension: người duyệt không phải Cấp Tỉnh cùng phòng ban, cùng tỉnh, có cấp quản lý được duyệt (Q-05), hoặc lịch cán bộ tỉnh khi cấu hình tự duyệt (Q-16) |
| 403 | `extension.schedule_context_required` | pf/extension: tài khoản chưa có phòng ban/tỉnh, hoặc Cấp Xã chưa có xã phụ trách (tiên quyết FN-XA-03.08) |
| 404 | `extension.schedule_no_previous` | pf/extension: "Sao chép tuần trước" khi tuần trước chưa có lịch có mục |
| 403 | `self_approval_forbidden` | pf/extension: duyệt / yêu cầu chỉnh sửa lịch công tác của chính mình (R-56; DB cũng chặn bằng CHECK) |
| 404 | `extension.report_batch_not_found` | pf/extension (KN v7.7 P4): không có đợt phát hành, hoặc ngoài tỉnh/phòng ban của ngữ cảnh — không lộ sự tồn tại |
| 404 | `extension.report_task_not_found` | pf/extension: không có công việc nộp biểu, đợt đã thu hồi, hoặc ngoài xã phụ trách/tỉnh/phòng ban |
| 404 | `extension.report_period_not_found` | pf/extension: không có kỳ báo cáo, hoặc ngoài phạm vi |
| 404 | `extension.submission_not_found` | pf/extension: không có bài nộp |
| 404 | `extension.consolidation_not_found` | pf/extension: kỳ × biểu chưa có lần tổng hợp ("Cập nhật") hoặc `run_id` không thuộc kỳ/biểu |
| 422 | `extension.form_not_assigned` | pf/extension: mẫu chưa gán cho loại báo cáo của phòng ban (FN-AD-04.06) hoặc chưa có phiên bản phát hành áp dụng tại kỳ đầu |
| 422 | `extension.form_no_structure` | pf/extension: mẫu chưa có cột nhập liệu — chặn phát hành (FN-TI-02.02) |
| 422 | `extension.period_slots_exceeded` | pf/extension: số kỳ của đợt vượt số khe kỳ trên một dòng của mẫu nhiều kỳ (PL 01, 01B, 02, 07; tạm theo seed, chờ khách Q-01) |
| 422 | `extension.provincial_import_invalid` | pf/extension: tệp nạp Tỉnh giao (`POST /v1/extension/report-batches/provincial-import`, W11.02) không đọc được (không phải CSV UTF-8/.xlsx, ô công thức, quá 500 dòng/2 MB), thiếu cột "Mã xã", không nhận ra cột Tỉnh giao nào hoặc hai cột trùng một cột Tỉnh giao — từ chối cả tệp; dòng lỗi riêng lẻ trả trong `rows` |
| 422 | `extension.grid_import_invalid` | pf/extension BF-TT-FORMS (UP-04) Nhập từ Excel trên màn nhập biểu Cấp Xã: tệp không đọc được (.xls cũ, zip hỏng, CSV không UTF-8, quá 4 MB/2000 dòng) hoặc không có hàng chữ cái cột (A, B, C…) của tệp "Tải mẫu Excel" |
| 422 | `extension.no_communes` | pf/extension: chưa chọn xã nhận, hoặc mã xã không phải Nút xã đang hoạt động của tỉnh |
| 409 | `extension.batch_has_submissions` | pf/extension: thu hồi đợt khi đã có xã gửi báo cáo |
| 409 | `extension.batch_withdrawn` | pf/extension: đợt đã thu hồi |
| 409 | `extension.deadline_no_future_period` | pf/extension: sửa hạn nộp khi mọi kỳ đã đến hạn/đã chốt (chỉ áp cho kỳ chưa đến hạn) |
| 409 | `extension.period_closed` | pf/extension: kỳ đã chốt — gửi/sửa bị từ chối nếu chưa mở lại cho xã/biểu (FN-XA-03.02, FN-TI-02.04 AC) |
| 409 | `extension.period_not_closed` | pf/extension: mở lại kỳ chưa chốt |
| 422 | `extension.submission_invalid` | pf/extension: "Gửi báo cáo" vi phạm yêu cầu của mẫu; `issues` là vấn đề tại ô (mã `reports.cell_*`, `reports.rule_failed`) — không ghi |
| 409 | `extension.task_not_submitted` | pf/extension: rà soát/xác nhận khi xã chưa gửi (hoặc đang Yêu cầu điều chỉnh) |
| 409 | `extension.adjustment_after_close` | pf/extension: yêu cầu điều chỉnh sau chốt kỳ — phải mở lại kỳ trước (FN-TI-02.04 phụ) |
| 403 | `extension.read_only` | pf/extension: Cấp Quốc gia chỉ xem (BRD §4.2) |
| 403 | `extension.out_of_scope` | pf/extension: xã/tỉnh ngoài phạm vi của ngữ cảnh phiên, hoặc ngữ cảnh không gắn tỉnh/phòng ban |
| 422 | `extension.support_reason_required` | pf/extension: chế độ hỗ trợ Admin ghi thiếu lý do (FN-AD-04.07) |
| 404 | `extension.material_record_not_found` | pf/extension KN v7.7 (FN-XA-03.06): bản ghi vật tư không có, của tenant khác, ngoài phạm vi xã hoặc của phòng ban khác |
| 422 | `extension.material_unknown` | pf/extension KN v7.7: vật tư không có / đã ngừng dùng trong danh mục masterdata `material`, hoặc mục danh mục thiếu `attrs.unit` (lỗi theo trường `lines.<i>.material_code`) |
| 422 | `extension.material_quantity_invalid` | pf/extension KN v7.7: số lượng sai theo ĐVT — âm, > 1 000 000 000, ĐVT đếm được (`bao, cái, chai, gói, con, chiếc, cây, hộp`) mà không nguyên, hoặc > 4 chữ số lẻ (tạm, chờ khách); lỗi theo trường `lines.<i>.quantity` / `quantity` |
| 422 | `extension.material_import_invalid` | pf/extension BF-TT-MAT (TT-12) Nạp Excel vật tư: tệp không đọc được (ô công thức, .xls cũ, quá 2 MB/200 dòng) hoặc thiếu cột bắt buộc "Vật tư", "Số lượng"; lỗi từng dòng trả trong `lines[].reason`, không chặn cả tệp |
| 409 | `extension.material_superseded` | pf/extension KN v7.7: sửa (`POST /v1/kn/materials/{id}/correct`) một bản ghi đã bị bản bù khác thay — hãy sửa bản hiện hành |
| 404 | `extension.kn_attrs_cooperative_not_found` | pf/extension BF-SRV-KN-ATTRS (TT-10): HTX không có, không phải HTX, của tenant khác hoặc ngoài xã phụ trách (`/v1/kn/machine-profiles/{cooperative_ref}`) |
| 404 | `extension.kn_attrs_plot_not_found` | pf/extension BF-SRV-KN-ATTRS (TT-11): thửa không có, của tenant khác hoặc ngoài xã phụ trách (`/v1/kn/plot-profiles/{plot_ref}`) |
| 409 | `extension.kn_attrs_plot_retired` | pf/extension BF-SRV-KN-ATTRS (TT-11): đặt cây trồng cho thửa đã ngừng dùng |
| 422 | `extension.kn_attrs_year_invalid` | pf/extension BF-SRV-KN-ATTRS (TT-10): năm sản xuất không phải số nguyên hoặc ngoài 1900 – năm hiện tại (giờ Việt Nam); lỗi theo trường `lines.<loại máy>.year_made` |
| 422 | `extension.kn_attrs_machine_type_unknown` | pf/extension BF-SRV-KN-ATTRS (TT-10): loại máy không có / đã ngừng dùng trong danh mục masterdata `machine_type` (trường `lines.<loại máy>.machine_type`) |
| 422 | `extension.kn_attrs_crop_unknown` | pf/extension BF-SRV-KN-ATTRS (TT-11): cây trồng không có / đã ngừng dùng trong danh mục masterdata `crop` (trường `crop_code`) |
| 403 | `self_approval_forbidden` | pf/extension (P4): người đã nhập thay bản nộp (on_behalf_of) tự rà soát/xác nhận/chốt kỳ có bản đó (gap §4.6) |

Vật tư KN v7.7 dùng lại `extension.read_only` (Cấp Quốc gia ghi vật tư), `extension.out_of_scope`, `extension.support_reason_required`, `extension.dependency_unavailable` (chưa nối danh mục vật tư / đơn vị hành chính).

Đồng bộ ngoại tuyến (`task_update`, `field_report`, KN v7.7 `report_submission`): lỗi nghiệp vụ trả trong `results[].code` với `status = rejected` theo cùng các mã trên; bản ghi gửi lặp (`idem_key` đã ghi) trả `duplicate`.

| 404 | `mechanization.owner_not_found` | pf/mechanization: không có chủ sở hữu máy, hoặc ngoài phạm vi đọc |
| 404 | `mechanization.machine_not_found` | pf/mechanization: không có máy, hoặc HTX của máy ngoài phạm vi đọc |
| 404 | `mechanization.area_not_found` | pf/mechanization: không có bản ghi diện tích vụ |
| 404 | `mechanization.run_not_found` | pf/mechanization: chưa có kết quả cân đối đã lưu cho vụ/`run_id` (báo cáo không tính lại — chạy `POST /balance-runs`) |
| 404 | `mechanization.forecast_not_found` | pf/mechanization (FN-09): không có lần dự báo đã lưu với `id` này (chạy `POST /v1/mechanization/forecasts` trên Admin API) |
| 409 | `mechanization.serial_taken` | pf/mechanization: Số máy/SN đã có trong tenant (kể cả máy đã vô hiệu hóa); `existing_code` là mã máy đang giữ, lý do nêu HTX (FN-05 BR-01) |
| 409 | `mechanization.chassis_taken` | pf/mechanization: Số khung đã có trong tenant |
| 409 | `mechanization.owner_duplicate` | pf/mechanization: chủ sở hữu trùng định danh (SĐT qua chỉ mục mù của kho định danh), hoặc HTX đã có hồ sơ chủ loại HTX; `existing_code` là Mã CSH đang giữ |
| 409 | `mechanization.owner_has_machines` | pf/mechanization: vô hiệu hóa chủ sở hữu còn máy đang hoạt động mà chưa xác nhận `with_machines`; `active_machines` là số máy (FN-04 BR-05) |
| 409 | `mechanization.state_conflict` | pf/mechanization: trạng thái không cho phép (đã vô hiệu hóa, đang hoạt động, không có thay đổi, đã khóa/chưa khóa, chỉ khóa được bản ghi nhập tay) |
| 422 | `mechanization.cooperative_invalid` | pf/mechanization: HTX không tồn tại, không phải HTX, hoặc đã ngừng hoạt động |
| 403 | `mechanization.out_of_scope` | pf/mechanization: ghi dữ liệu của HTX ngoài phạm vi TW → Tỉnh → Xã của người gọi (ADR-0009) |
| 503 | `mechanization.dependency_unavailable` | pf/mechanization: chưa nối hoặc không gọi được pf/party, pf/masterdata hoặc kho định danh (kể cả consumer `pf.mechanization.area_sync`, CGH FN-07 — sự kiện được giao lại rồi vào DLQ) |
| 422 | `mechanization.import_invalid` | pf/mechanization: tệp nhập máy sai mẫu (thiếu cột bắt buộc, có cột "Mã máy"/"Khâu", sai CSV/.xlsx, ô công thức, quá 500 dòng) — từ chối cả tệp |
| 403 | `mechanization.read_only` | pf/mechanization (KN v7.7 FN-XA-03.04): ngữ cảnh phiên Cấp Tỉnh hoặc Cấp Quốc gia ghi `PUT /v1/kn/machine-counts/{ref}` — chỉ xem |
| 422 | `mechanization.support_reason_required` | pf/mechanization (KN v7.7): chế độ hỗ trợ Admin ghi khai báo máy thiếu lý do (header `X-AG-Reason` ≥ 10 ký tự) |
| 404 | `mechanization.cooperative_not_found` | pf/mechanization (KN v7.7 FN-XA-03.04): HTX không có, không phải HTX, hoặc ngoài phạm vi ngữ cảnh phiên (không lộ sự tồn tại) |
| 422 | `mechanization.machine_type_unknown` | pf/mechanization (KN v7.7 FN-XA-03.04): loại máy không thuộc danh mục masterdata `machine_type` hoặc đã ngừng dùng; `machine_type` là mã gửi |
| 422 | `mechanization.machine_type_duplicate` | pf/mechanization (KN v7.7 FN-XA-03.04): cùng loại máy xuất hiện hai lần trong một lần lưu — "cập nhật dòng đã có"; `machine_type` là mã trùng |
| 422 | `mechanization.machine_quantity_invalid` | pf/mechanization (KN v7.7 FN-XA-03.04): số lượng âm, không nguyên, không phải số JSON hoặc > 1.000.000; `errors[].field` = `lines[i].quantity` |

KN v7.7 (P7) dùng lại `mechanization.out_of_scope` (lọc `commune` ngoài phạm vi ngữ cảnh phiên) và `mechanization.cooperative_invalid` (khai báo máy cho HTX đã ngừng hoạt động).

Phản hồi phát lại theo Idempotency-Key có header `Idempotent-Replayed: true`.

### pf/reports

| HTTP | code | Ý nghĩa |
|---|---|---|
| 404 | `reports.template_not_found` | pf/reports: không có mẫu báo cáo với mã này (cả mẫu hệ thống lẫn phiên bản của tenant) |
| 409 | `reports.template_retired` | pf/reports: mẫu đã ngừng dùng — không xuất, không lập lịch, không ngừng lại lần nữa |
| 404 | `reports.dispatch_not_found` | pf/reports (KN v7.7 P4): không có lần xuất/gửi báo cáo Chi cục (hoặc tệp), hoặc ngoài tỉnh/phòng ban |
| 404 | `reports.link_not_found` | pf/reports (A4, 03/10/2026): `GET /v1/public/report-links/{token}` — mã thông báo sai định dạng, không có, hoặc bị sửa (băm không khớp; ghi sổ `dispatch_link_access` outcome `invalid`) |
| 410 | `reports.link_expired` | pf/reports (A4): liên kết tải Chi cục quá hạn `reports.dispatch_link_ttl_hours` (mặc định 168 giờ = 7 ngày); đề nghị đơn vị gửi lại |
| 410 | `reports.link_revoked` | pf/reports (A4): Admin đã thu hồi liên kết tải của lần gửi (`POST /v1/reports/dispatches/{id}/revoke-links`, Admin API) |
| 404 | `reports.dispatch_recipient_not_found` | pf/reports: người nhận Chi cục không có/đã ngừng dùng/khác tỉnh |
| 409 | `reports.dispatch_recipient_duplicate` | pf/reports: địa chỉ hộp thư đã có trong danh bạ đang dùng |
| 409 | `reports.dispatch_no_data` | pf/reports: kỳ chưa có lần tổng hợp — bấm "Cập nhật" ở Báo cáo tổng hợp các xã trước |
| 409 | `reports.gsheet_disabled` | pf/reports: tạo link Google Sheet khi bộ chuyển đang TẮT (mặc định; ADR-0026 "Đề xuất", RB-7) |
| 409 | `reports.dispatch_sending` | pf/reports: đang gửi — chờ kết quả rồi mới gửi lại (quá hạn nhận việc `AG_REPORT_DISPATCH_LEASE`, mặc định 15 phút → "Gửi lại" tiếp tục cùng lượt, P0-WORKER-REPORTS) |
| 422 | `reports.dispatch_no_recipients` | pf/reports: chưa chọn người nhận và chưa có người nhận mặc định |
| 422 | `reports.gsheet_valve_blocked` | pf/reports: van mặc định chặn — mẫu có cột không phải số/nhãn tổ chức, không được đưa ra ngoài lãnh thổ |
| 422 | `reports.format_unsupported` | pf/reports: mẫu không hỗ trợ định dạng đã chọn (`xlsx`/`pdf`) |
| 404 | `reports.export_not_found` | pf/reports: không có việc xuất, hoặc người gọi không phải người yêu cầu và phạm vi không bao trọn |
| 409 | `reports.export_not_ready` | pf/reports: việc xuất chưa xong hoặc đã hỏng — chưa có tệp để tải |
| 429 | `reports.export_quota_exceeded` | pf/reports: vượt hạn mức xuất trong ngày (giờ Việt Nam) của người gọi — tham số `reports.daily_export_quota`, mặc định 50 (mục 18 DLP) |
| 403 | `reports.out_of_scope` | pf/reports: đơn vị ngoài phạm vi TW → Tỉnh → Xã của người gọi, hoặc tài khoản chưa gắn đơn vị (ADR-0009); mẫu `htx.production`: quản lý HTX lọc/lập lịch HTX khác hoặc tài khoản chưa gắn HTX (HTX US-DASH-02/03) |
| 422 | `reports.recipient_not_in_cooperative` | pf/reports: lịch của quản lý HTX (`POST /v1/reports/schedules` Application API) có người nhận không thuộc `GET /v1/reports/recipients` (tài khoản đang bật, email đã xác minh của HTX); title "Email đăng ký nhận báo cáo không hợp lệ hoặc gửi thất bại, vui lòng kiểm tra lại." (HTX US-DASH-03 AC-2) |
| 404 | `reports.schedule_not_found` | pf/reports: không có lịch gửi, hoặc ngoài phạm vi xem |
| 422 | `reports.unit_invalid` | pf/reports: mã đơn vị hành chính không còn hiệu lực hoặc không phải tỉnh/xã |
| 503 | `reports.dependency_unavailable` | pf/reports: chưa nối pf/party, pf/masterdata, kho đối tượng hoặc cổng dữ liệu của module nguồn |
| 404 | `reports.form_not_found` | pf/reports KN v7.7: không có mẫu báo cáo dạng lưới với id này trong tenant |
| 404 | `reports.form_version_not_found` | pf/reports: không có phiên bản; hoặc người không phải Admin đọc/tính phiên bản nháp/chờ phát hành |
| 409 | `reports.form_code_taken` | pf/reports: mã mẫu (vd T01) đã có trong phòng ban — mẫu thuộc đúng một phòng ban |
| 409 | `reports.form_draft_exists` | pf/reports: mẫu đang có phiên bản nháp hoặc chờ phát hành — mỗi mẫu một phiên bản đang soạn |
| 409 | `reports.form_version_locked` | pf/reports: chỉ sửa được phiên bản nháp; đã đề nghị → rút đề nghị để sửa; đã phát hành là bất biến (trigger DB chặn cả SQL trực tiếp) |
| 409 | `reports.form_not_proposed` | pf/reports: phát hành/rút đề nghị một phiên bản chưa ở trạng thái chờ phát hành |
| 409 | `reports.form_not_published` | pf/reports: ngừng dùng một phiên bản chưa phát hành |
| 409 | `reports.form_not_assigned` | pf/reports: mẫu chưa gán loại báo cáo của phòng ban — không đề nghị/phát hành được (FN-AD-04.06) |
| 422 | `reports.form_effective_invalid` | pf/reports: thiếu “áp dụng từ kỳ” hoặc sớm hơn phiên bản đã phát hành (kỳ đã có số liệu giữ phiên bản cũ) |
| 409 | `reports.form_retired` | pf/reports: mẫu đã ngừng dùng — không tạo nháp, không gán, không phát hành |
| 409 | `reports.form_already_assigned` | pf/reports: mẫu đã gán loại báo cáo này |
| 404 | `reports.form_assignment_not_found` | pf/reports: không có gán đang hiệu lực với id này |
| 422 | `reports.form_import_invalid` | pf/reports: tệp không phải .xlsx, không có sheet, không nhận ra khung tiêu đề/dòng dữ liệu (lần nạp lỗi vẫn ghi `form_import`) |
| 422 | `reports.form_invalid` | pf/reports: định nghĩa lưới sai cấu trúc (`errors[].field` = `definition.<đường dẫn>` hoặc `ops[i]`): cột không liên tục từ A, loại/kiểu sai, vùng gộp chồng/ngoài khung, khối kỳ lệch… |
| 422 | `reports.formula_invalid` | pf/reports: công thức sai cú pháp hoặc ngoài tập con (SUM MIN MAX AVERAGE COUNT ROUND ROUNDUP ROUNDDOWN ABS IF IFERROR AND OR NOT ISBLANK ISNUMBER; XREF chỉ trong ràng buộc) |
| 422 | `reports.formula_invalid_ref` | pf/reports: công thức tham chiếu ô không tồn tại, hoặc xóa cột đang được công thức tham chiếu — không lưu |
| 422 | `reports.formula_cycle` | pf/reports: công thức các cột tham chiếu vòng |

Vấn đề tại ô khi tính lưới (`POST /v1/reports/form-versions/{id}/evaluate`, cổng `port.FormEngine.Evaluate` của P4) trả trong `issues[]`, không phải mã lỗi HTTP: `reports.row_invalid`, `reports.cell_unknown_column`, `reports.cell_not_editable` (cột cố định/Tỉnh giao/công thức), `reports.cell_period_closed` (cột của kỳ không mở), `reports.cell_invalid_type`, `reports.cell_out_of_range`, `reports.cell_required` (chỉ khi gửi), `reports.rule_failed` (ràng buộc của mẫu, vd T03 Σ trà = DT xuống giống PL 01), mức `warning`: `reports.formula_error` (#DIV/0!…), `reports.rule_error`. `valid = false` khi có vấn đề mức error → không cho gửi.

Việc xuất hỏng vĩnh viễn ghi `error_code` trên việc xuất (vd `mechanization.run_not_found` khi vụ chưa có kết quả cân đối đã lưu, `reports.object_conflict` khi đã có tệp khác nội dung dưới cùng khóa).

### pf/simulation

| HTTP | code | Ý nghĩa |
|---|---|---|
| 404 | `simulation.hub_not_found` | pf/simulation: không có Hub ứng viên (trong tenant) |
| 409 | `simulation.hub_retired` | pf/simulation: Hub ứng viên đã ngừng dùng — không gán vào kịch bản được |
| 404 | `simulation.scenario_not_found` | pf/simulation: không có kịch bản (trong tenant) |
| 404 | `simulation.hub_not_attached` | pf/simulation: Hub chưa gán (hoặc đã gỡ) khỏi kịch bản |
| 422 | `simulation.scenario_without_hubs` | pf/simulation: kịch bản chưa có Hub nào — không chạy mô phỏng |
| 422 | `simulation.baseline_scenario_invalid` | pf/simulation: kịch bản baseline (baseline_mode = scenario) không tồn tại |
| 404 | `simulation.simulation_not_found` | pf/simulation: không có việc mô phỏng / ảnh chụp (cũng cho /v1/jobs/{id}) |
| 409 | `simulation.result_not_ready` | pf/simulation: việc chưa có kết quả (queued/running/failed) |
| 409 | `simulation.params_unapproved` | pf/simulation: CGH FN-01 BR-04 — còn tham số chưa có phiên bản phê duyệt trong ảnh chụp; trường mở rộng `unapproved_parameters` |
| 409 | `simulation.not_accepting_result` | pf/simulation (Internal API): việc không ở trạng thái chờ kết quả (chưa có ảnh chụp) |
| 409 | `simulation.snapshot_mismatch` | pf/simulation (Internal API): phong bì kết quả mang snapshot_sha256 khác ảnh chụp đã ghim |
| 422 | `simulation.result_invalid` | pf/simulation (Internal API): phong bì kết quả không đúng contracts/optimizer/result.v1 |
| 500 | `simulation.snapshot_integrity` | pf/simulation: ảnh chụp đọc lại không khớp băm đã lưu |
| 503 | `simulation.dependency_unavailable` | pf/simulation: chưa nối nguồn cung HTX × vụ (SupplySource; G2 đợt 2 nối ở `assembly.SupplySource` từ pf/cropcycle + pf/party + pf/geo + pf/masterdata) — việc mô phỏng hỏng với mã này |
| 422 | `simulation.supply_invalid` | pf/simulation: nguồn cung trả dữ liệu không hợp lệ (âm, tháng vụ sai) |
| 422 | `simulation.no_supply` | pf/simulation: không có HTX có toạ độ nằm trong bán kính phục vụ của các Hub |
| 403 | `simulation.internal_forbidden` | pf/simulation: Internal API chỉ nhận client mTLS có CN/SAN thuộc AG_INTERNAL_CLIENT_NAMES |

Việc mô phỏng hỏng ghi `error_code` trên việc: mã `simulation.*` (lỗi dựng ảnh chụp) hoặc `optimizer.*` do optimizer báo (`optimizer.snapshot_invalid`, `optimizer.snapshot_incomplete`, `optimizer.solver_unavailable`).

### pf/geo
| HTTP | code | Ý nghĩa |
|---|---|---|
| 404 | `geo.plot_not_found` | pf/geo: không có thửa, hoặc nằm ngoài phạm vi đọc (xã/HTX) — không lộ sự tồn tại |
| 404 | `geo.conflict_not_found` | pf/geo: không có xung đột ranh giới trong phạm vi |
| 404 | `geo.admin_boundary_not_found` | pf/geo: chưa nhập ranh giới hành chính cho mã đơn vị |
| 409 | `geo.overlap_cross_coop` | pf/geo: ranh giới chồng lấn thửa của **HTX khác** vượt ngưỡng `geo.overlap_tolerance_pct` (mặc định 1 %, tính theo thửa nhỏ hơn) — chặn lưu, không bỏ qua được (KN US-PLOT-03); `overlaps` liệt kê `plot_ref`, `code`, `overlap_pct`. Cũng trả khi `/assign` sang HTX làm phát sinh chồng lấn khác HTX |
| 409 | `geo.overlap_needs_confirm` | pf/geo: chồng lấn thửa **cùng HTX** hoặc với thửa nháp chưa gán HTX; `needs_confirm = true`, `overlaps`. Gửi lại với `confirm_overlap: true` để lưu — xung đột `same_coop_overlap` được mở để xem xét (HTX US-PLOT-04 AC-2) |
| 409 | `geo.area_deviation_needs_confirm` | pf/geo: diện tích đo lệch so với `declared_area_ha` quá `geo.area_deviation_max_pct` (mặc định 5 %, HTX US-PLOT-02 AC-3); có `deviation_pct`, `needs_confirm`. Gửi lại với `confirm_overlap: true` |
| 409 | `geo.version_conflict` | pf/geo: `supersedes_id` không phải phiên bản ranh giới hiện hành; problem có `current_boundary_id`, `current_version` |
| 409 | `geo.plot_state_conflict` | pf/geo: thửa đã ngừng dùng, hoặc gán trùng trạng thái hiện tại |
| 409 | `geo.plot_exists` | pf/geo: `plot_ref` do máy sinh đã được dùng |
| 409 | `geo.plot_overlap` | pf/geo KN v7.7 (FN-XA-03.05, `/v1/kn/plots…`): ranh giới mới/sửa chồng lấn thửa đã có (vượt `geo.overlap_tolerance_pct`) — trực tuyến CHẶN mọi chồng lấn, không có xác nhận giữ nguyên; problem có `overlaps: [{plot_ref, code, area_ha, overlap_pct, geometry}]` (`geometry` = phần chồng lấn, GeoJSON). Đồng bộ ngoại tuyến không dùng mã này (→ `conflict`) |
| 403 | `geo.read_only` | pf/geo KN v7.7: Cấp Quốc gia (`kn_tw`) chỉ xem — ghi thửa qua `/v1/kn/plots…` hoặc đẩy `plot_boundary` bị từ chối |
| 422 | `geo.support_reason_required` | pf/geo KN v7.7: chế độ hỗ trợ Admin ghi thửa thiếu lý do (≥ 10 ký tự, FN-AD-04.07). KN v7.7 cũng dùng lại `geo.out_of_scope` (xã ngoài phạm vi ngữ cảnh khi vẽ/lọc/xuất), `geo.plot_not_found` (thửa ngoài phạm vi xã hoặc của phòng ban khác), `geo.dependency_unavailable` (có `farmer_name` mà chưa nối kho định danh) |
| 409 | `geo.conflict_state` | pf/geo: xung đột đã được xử lý |
| 403 | `geo.out_of_scope` | pf/geo: ghi ngoài phạm vi xã của người gọi, hoặc quản lý HTX thao tác trên thửa/HTX khác (HTX US-PLOT-01 AC-4) |
| 422 | `geo.too_few_points` | pf/geo: dưới 3 điểm phân biệt, hoặc các điểm thẳng hàng (BRD v7.7 FN-XA-03.05, quyết định A2 03/10/2026; trước đó 4 điểm) |
| 422 | `geo.invalid_geometry` | pf/geo: hình không hợp lệ theo PostGIS (tự cắt — hình nơ bướm, vòng sai), không phải vùng khép kín, quá 5.000 đỉnh |
| 422 | `geo.crs_unsupported` | pf/geo: hệ toạ độ khác WGS84 (EPSG:4326) — thành phần `crs` khác; `.prj` của Shapefile là VN-2000, hệ chiếu phẳng, hệ khác hoặc thiếu `.prj`; hoặc toạ độ ngoài miền kinh/vĩ độ. Hệ thống không tự chuyển VN-2000 — chuyển sang EPSG:4326 trước khi tải lên |
| 422 | `geo.area_out_of_range` | pf/geo: diện tích trắc địa ngoài 0,001–1.000 ha |
| 422 | `geo.outside_commune` | pf/geo: phần thửa nằm ngoài ranh giới xã (đã nhập) vượt ngưỡng; có `outside_pct` |
| 422 | `geo.household_invalid` | pf/geo: nông hộ gán cho thửa không tồn tại, đã ngừng hoạt động hoặc không là thành viên của HTX được gán (khi đã nối pf/party) |
| 422 | `geo.cooperative_invalid` | pf/geo: HTX không tồn tại, đã ngừng hoạt động hoặc ngoài phạm vi (khi đã nối pf/party) |
| 422 | `geo.format_invalid` | pf/geo: tệp nhập không đọc được, không có đối tượng, hoặc quá 200 đối tượng; Shapefile: không phải gói .zip, thiếu .shp/.dbf, nhiều lớp, số bản ghi .dbf khác .shp |
| 422 | `geo.format_unsupported` | pf/geo: không nhận ra định dạng tệp — hỗ trợ GeoJSON, KML, Shapefile (.zip) |
| 503 | `geo.dependency_unavailable` | pf/geo: chưa nối hoặc không gọi được pf/party (phạm vi), pf/masterdata (đơn vị hành chính, tham số); vai `farmer` đọc `GET /v1/geo/gps-fixes` khi chưa nối liên kết tài khoản ↔ nông hộ (pf/accounts) |
| 404 | `geo.cooperative_boundary_not_found` | pf/geo G2: HTX chưa có ranh giới, hoặc ranh giới nằm ngoài phạm vi đọc (xã; quản lý HTX: HTX khác) — không lộ sự tồn tại |
| 409 | `geo.cooperative_boundary_exists` | pf/geo G2: HTX đã có ranh giới — sửa bằng `POST /v1/geo/cooperative-boundaries/{ref}/versions` (kèm `supersedes_id`, `correction_reason`); problem có `current_boundary_id`, `current_version`, `status` (GIS US-BND-02/03) |
| 404 | `geo.facility_not_found` | pf/geo G2: không có kho/Hub/nhà máy của tenant với ref/mã này |
| 409 | `geo.facility_code_exists` | pf/geo G2: mã kho/Hub (hoặc `ref` do máy sinh) đã được dùng — mã giữ mãi, kể cả khi đã ngừng dùng |
| 404 | `geo.hub_not_found` | pf/geo G2: chưa nhận hub MKG này qua van công bố (`hub_facility`) nên chưa nhập tay sức chứa được |
| 404 | `geo.road_not_found` | pf/geo G2: không có tuyến đường bộ |
| 409 | `geo.feature_state_conflict` | pf/geo G2: trạng thái ranh giới HTX / kho-Hub / tuyến không cho phép thao tác (sửa khi đã ngừng dùng, ngừng dùng hai lần, khôi phục khi chưa ngừng dùng) |
| 409 | `geo.capacity_nothing_to_release` | pf/geo G2: không có số sức chứa Admin nhập (manual/import) đang áp dụng để nhả (BR-52) |
| 405 | `geo.gps_log_read_only` | pf/geo G2: "Dữ liệu log chỉ đọc, không thể chỉnh sửa hoặc xóa." — mọi PUT/PATCH/DELETE vào log GPS, kể cả Admin (HTX US-GPS-03 AC-1) |

Thông báo nghiệp vụ G2 nằm ở `detail` của `validation_failed` (422), đúng câu chữ backlog GIS: kho/Hub thiếu tên hoặc địa chỉ (= `province_code` + `commune_code`; pf không lưu địa chỉ chữ, R-04) → "Vui lòng nhập đầy đủ Tên Hub và Địa chỉ."; sức chứa ≤ 0 hoặc sai định dạng số → "Sức chứa phải là số lớn hơn 0." (US-BND-05/06 AC-2/AC-3); tuyến thiếu tên hoặc phân loại → "Vui lòng nhập đầy đủ Tên tuyến và Phân loại."; tải trọng tối đa ≤ 0 hoặc sai định dạng → "Tải trọng tối đa phải là số lớn hơn 0." (US-ROAD-02/03 AC-2); ranh giới HTX thiếu HTX → "Vui lòng nhập đầy đủ Tên HTX và Địa chỉ." (US-BND-02 AC-2 — tên, địa chỉ HTX nằm ở sổ pf/party). Ranh giới HTX, khuôn viên kho và tuyến dùng chung `geo.invalid_geometry`, `geo.crs_unsupported`, `geo.area_out_of_range` (ranh giới HTX: 0,01–100.000 ha), `geo.version_conflict` (problem có `current_boundary_id` / `current_event_id` / `current_segment_id`).

Cổng `geo.GpsLog.RecordFix` (module khác gọi, không qua HTTP) trả lỗi bọc `port.ErrGpsFixInvalid` khi dữ liệu sai (thiếu actor, mục đích/nguồn lạ, không có toạ độ mà không phải chọn lô thủ công kèm `plot_ref`, `captured_at` ở tương lai) — module gọi không nên thử lại; lỗi khác (DB) thì đưa vào hàng đợi của mình và gọi lại cùng ID.

Đồng bộ ngoại tuyến `plot_boundary` (docs/dev/sync-contract.md): không chặn được máy — chồng lấn HTX khác, sửa trên phiên bản cũ, hoặc chồng lấn cùng HTX chưa xác nhận **không** bị từ chối; bản ghi được giữ, trả `status = conflict` kèm `conflict_id`. Chồng lấn cùng HTX có `confirm_overlap: true` → `accepted` (xung đột vẫn mở để xem xét). Lệch diện tích khai báo không chặn. Bản ghi sai trả `rejected` với các mã ở trên.

### pf/cropcycle

| HTTP | code | Ý nghĩa |
|---|---|---|
| 404 | `cropcycle.sop_not_found` | pf/cropcycle: không có mẫu/phiên bản SOP, hoặc (Application API) mẫu chưa ban hành / mẫu riêng của HTX khác |
| 409 | `cropcycle.sop_name_taken` | pf/cropcycle: "Tên SOP này đã tồn tại, vui lòng chọn tên khác." — so tên đã chuẩn hóa (chữ thường, gộp khoảng trắng), kể cả khi nhân bản (HTX US-CAT-01 AC-6, US-CAT-03 AC-3); `errors[].field` = `name` (AH-308 AC4) |
| 409 | `cropcycle.sop_code_taken` | pf/cropcycle: mã mẫu SOP đã dùng |
| 422 | `cropcycle.sop_step_order` | pf/cropcycle: "Thứ tự bước không hợp lệ, vui lòng kiểm tra lại." — thứ tự giai đoạn (`stages[i].seq`), việc (`steps[j].seq`, `stage_seq` không giảm) hoặc `task_seq` trong giai đoạn không liên tục 1..n; `errors[].field` chỉ rõ trường sai (HTX US-CAT-01 AC-6, AH-8) |
| 422 | `cropcycle.sop_harvest_step_missing` | pf/cropcycle: phát hành quy trình không có việc loại `thu_hoach` |
| 422 | `cropcycle.sop_empty` | pf/cropcycle: phát hành quy trình chưa có giai đoạn hoặc việc nào, hoặc có giai đoạn chưa có việc (`errors[].field` = `stages` hoặc `stages[i]`; AH-8) |
| 422 | `cropcycle.sop_harvest_window` | pf/cropcycle: việc Thu hoạch cuối (việc `thu_hoach` có thứ tự lớn nhất) có cửa sổ Mở, Không ngày hoặc mốc NTH/NTT nên không có ngày thu hoạch dự kiến (`errors[].field` = `steps[j].window`; BRD FN-01 EX-05, Q-06, AH-8) |
| 409 | `cropcycle.sop_state` | pf/cropcycle: sửa phiên bản đã phát hành (tạo phiên bản mới), hai bản nháp cùng lúc, thao tác trên mẫu đã ngừng dùng |
| 422 | `cropcycle.sop_not_published` | pf/cropcycle: ghim vào vụ một phiên bản chưa phát hành hoặc của mẫu đã ngừng dùng |
| 422 | `cropcycle.no_sop_for_variety` | pf/cropcycle: giống chưa gắn mẫu SOP đã ban hành — chọn `sop_version_id` khi mở vụ (HTX US-SEASON-01 AC-1) |
| 422 | `cropcycle.binding_invalid` | pf/cropcycle: chỉ gắn giống với mẫu SOP **hệ thống** đã ban hành |
| 409 | `cropcycle.straw_factor_taken` | FN-11: Giống này đã có hệ số |
| 404 | `cropcycle.straw_factor_not_found` | FN-11: Giống chưa có hệ số được cấu hình |
| 409 | `cropcycle.straw_factor_concurrent` | FN-11: Hệ số đã thay đổi; tải lại trước khi sửa |
| 404 | `cropcycle.season_not_found` | pf/cropcycle: không có vụ trong phạm vi đọc |
| 404 | `cropcycle.plot_not_found` | pf/cropcycle: pf/geo không có thửa |
| 422 | `cropcycle.plot_invalid` | pf/cropcycle: thửa chưa gán HTX (nháp), đã ngừng dùng hoặc không có diện tích |
| 403 | `cropcycle.out_of_scope` | pf/cropcycle: "Nông hộ hoặc lô ruộng này không thuộc phạm vi quản lý của bạn." — quản lý HTX ghi cho HTX khác, nông dân ghi cho hộ khác (HTX US-SEASON-02 AC-2) |
| 403 | `cropcycle.read_only` | pf/cropcycle: cán bộ KN chỉ được đọc dữ liệu mùa vụ |
| 422 | `cropcycle.sowing_date_out_of_window` | pf/cropcycle: "Ngày gieo sạ phải trong khoảng 15 ngày trước đến 30 ngày sau ngày hiện tại." (ngày nghiệp vụ giờ Việt Nam, HTX US-SEASON-01 AC-2) |
| 409 | `cropcycle.season_already_open` | pf/cropcycle: "Lô ruộng đang canh tác vụ khác, không thể mở vụ mới." (HTX US-SEASON-04); có `open_season_ref` |
| 404 | `cropcycle.household_not_found` | pf/cooperative: hợp đồng vụ theo hộ AH-63 — hộ hoặc HTX không có trong phạm vi của phiên; không phân biệt hộ không tồn tại với hộ ngoài phạm vi. |
| 422 | `cropcycle.household_inactive` | pf/cooperative AH-63/AH-64 — hộ đã ngừng tham gia, không mở vụ mới; vụ đang chạy vẫn được đọc/tiếp tục. |
| 422 | `cropcycle.household_land_unknown` | pf/cooperative AH-63/AH-64 — chưa khai báo diện tích đất của hộ, không suy thành 0 hoặc cho phép mở vụ. |
| 409 | `cropcycle.household_area_exceeded` | pf/cooperative AH-63/AH-64 — diện tích yêu cầu vượt số còn lại tại thời điểm khóa hộ; trả `remaining_area_ha` và có thể kèm `active_area_ha`, `land_area_ha`. Giữ form và dùng số server để thử lại. |
| 422 | `cropcycle.no_active_sop_for_crop` | pf/cooperative AH-63/AH-64 — không có SOP đang áp dụng riêng của giống hoặc SOP chung phù hợp loại cây. |
| 422 | `cropcycle.task_season_state` | AH-88: vụ đã dừng hoặc đóng, không cho thêm việc. |
| 422 | `cropcycle.task_stage_locked` | AH-88: sau thu hoạch chỉ ghi việc chưa xong của giai đoạn cuối. |
| 409 | `cropcycle.task_already_resolved` | AH-88: việc đã xong hoặc bỏ qua; tải lại checklist. |
| 409 | `cropcycle.sop_available` | AH-162: loại cây/giống đã có SOP đang áp dụng — chọn SOP thay vì tự tạo quy trình. |
| 409 | `cropcycle.season_has_logs` | AH-175: vụ đã có nhật ký không đổi giống/SOP (KH-10) — dừng vụ và mở vụ mới. |
| 409 | `cropcycle.batch_task_mismatch` | AH-176: ghi nhiều vụ — vụ không dùng cùng SOP gốc hoặc không có việc cùng tên, loại; trả trong kết quả từng vụ (skipped), không phải lỗi của cả thao tác. |
| 409 | `cropcycle.plan_step_resolved` | AH-113: tùy chỉnh quy trình của vụ — việc đã xong không sửa, đổi chỗ, bỏ được; việc tự thêm đã có nhật ký không xóa được. |
| 409 | `cropcycle.plan_step_skipped` | AH-113: việc của SOP đã bỏ qua khỏi quy trình của vụ. |
| 409 | `cropcycle.plan_season_closed` | AH-113: chỉ tùy chỉnh quy trình của vụ đang canh tác. |
| 404 | `cropcycle.task_record_not_found` | AH-126: không thấy nhật ký việc trong vụ của hộ (hoặc ngoài phạm vi). |
| 409 | `cropcycle.task_record_changed` | AH-126: bản ghi đã được sửa ở nơi khác; tải lại rồi sửa tiếp. |
| 409 | `cropcycle.task_record_voided` | AH-126: bản ghi đã bị xóa/bỏ tích; không sửa tiếp được. |
| 409 | `cropcycle.task_season_changed` | AH-88: expected_season_event_id không còn hiện hành; tải lại trước khi xác nhận. |
| 409 | `cropcycle.task_zero_confirmation_required` | AH-99: xác nhận liều bằng 0 hoặc không sử dụng vật tư khuyến cáo trước khi lưu. |
| 404 | `cropcycle.calendar_not_found` | AH-58: không có lịch trong tenant/HTX/phạm vi người nhận hiện tại; Member không đọc lịch đã hủy. |
| 409 | `cropcycle.calendar_changed` | AH-58: expected_event_id khác phiên bản hiện hành, tải lại trước khi sửa/hủy. |
| 409 | `cropcycle.calendar_cancelled` | AH-58: không sửa/phát lại lịch đã hủy; giữ lịch sử. |
| 409 | `cropcycle.previous_season_not_completed` | pf/cropcycle: sao chép cấu hình vụ trước khi vụ gần nhất chưa hoàn thành (HTX US-SEASON-03 AC-2) |
| 409 | `cropcycle.no_previous_season` | pf/cropcycle: thửa chưa có vụ để sao chép cấu hình |
| 422 | `cropcycle.cooperative_inactive` | pf/cropcycle: HTX không tồn tại hoặc đã ngừng hoạt động |
| 422 | `cropcycle.catalog_invalid` | pf/cropcycle: mã giống / vụ / máy không có hoặc đã ngừng dùng trong danh mục masterdata |
| 409 | `cropcycle.season_not_open` | pf/cropcycle: "Lô ruộng này chưa được mở vụ. Vui lòng mở vụ trước khi ghi nhật ký." (HTX US-LOG-02 AC-2); cũng khi vụ đã đóng |
| 409 | `cropcycle.season_state` | pf/cropcycle: sửa/hủy vụ không còn mở; khai sản lượng lần hai (dùng bản ghi bù) |
| 409 | `cropcycle.concurrent_edit` | pf/cropcycle: `supersedes_id` không phải phiên bản hiện hành (vụ, nhật ký, sản lượng); có `current_*` |
| 422 | `cropcycle.locked_fields` | pf/cropcycle: "Tọa độ GPS và thời gian không thể chỉnh sửa sau khi lưu." (HTX US-LOG-01 AC-3) |
| 404 | `cropcycle.log_not_found` | pf/cropcycle: không có nhật ký trong phạm vi |
| 409 | `cropcycle.log_state` | pf/cropcycle: duyệt nhật ký không ở trạng thái chờ duyệt (bị thay, đã duyệt, chờ bổ sung) |
| 403 | `cropcycle.self_review` | pf/cropcycle: người ghi phiên bản nhật ký không được tự duyệt |
| 422 | `cropcycle.batch_empty` | pf/cropcycle: lượt ghi hàng loạt không còn lô hợp lệ; có `skipped` (HTX US-LOG-03 AC-2) |
| 409 | `cropcycle.harvest_too_early` | pf/cropcycle: "Lô ruộng chưa đến giai đoạn thu hoạch, chưa thể khai báo sản lượng." — trước ngày sạ + offset − cửa sổ của bước thu hoạch SOP đã ghim; có `harvest_open_date` (HTX US-YIELD-01 AC-1) |
| 409 | `cropcycle.phi_violation` | pf/cropcycle: ngày thu hoạch trước khi hết thời gian cách ly của lần phun thuốc gắn bước SOP có `phi_days`; có `earliest_harvest_date` |
| 422 | `cropcycle.yield_negative` | pf/cropcycle: sản lượng âm |
| 409 | `cropcycle.yield_anomaly` | pf/cropcycle: sản lượng 0 hoặc năng suất vượt ngưỡng theo giống (`cropcycle.yield_anomaly_max_t_per_ha[:giống]`, mặc định 12 t/ha); `needs_confirm`, `anomaly_kind`, `yield_t_per_ha`, `threshold_t_per_ha`. Gửi lại với `confirm_anomaly: true` (HTX US-YIELD-03) |
| 404 | `cropcycle.harvest_not_found` | pf/cropcycle: không có khai báo sản lượng trong phạm vi |
| 422 | `cropcycle.import_invalid` | pf/cropcycle: tệp nhập sản lượng không đọc được, có công thức, quá 200 dòng / 2 MB, thiếu cột mã lô/mã vụ hoặc sản lượng |
| 409 | `cropcycle.id_reused` | pf/cropcycle: `id`/`season_ref` do máy sinh đã dùng cho bản ghi khác |
| 404 | `cropcycle.collection_statement_not_found` | pf/cropcycle (G3-2): không có bảng kê thu gom MKG trong phạm vi (quản lý HTX chỉ thấy bảng kê của HTX mình) |
| 409 | `cropcycle.collection_statement_stale` | pf/cropcycle (G3-2): phản hồi theo `revision` cũ — MKG đã gửi bản sửa; `current_revision` là bản hiện hành |
| 403 | `cropcycle.collection_manager_only` | pf/cropcycle (G3-2): chỉ `coop_manager` của đúng HTX (`org_ref`) được xác nhận/tranh chấp bảng kê |
| 503 | `cropcycle.dependency_unavailable` | pf/cropcycle: chưa nối hoặc không gọi được pf/geo, pf/party, pf/masterdata, liên kết tài khoản ↔ nông hộ (vai `farmer`); consumer `pf.cropcycle.gps_log` chưa nối log GPS pf/geo (sự kiện được giao lại). G5: nguồn sản phẩm `collection_volume` chưa nối `geoport.PlotFacts` / `AdminUnits` hoặc không đọc được |

Nhãn vị trí (HTX US-GPS-01/02): `location_status` = `match` (≤ `cropcycle.gps_match_tolerance_m`, mặc định 50 m) | `mismatch` | `missing`; nguồn `gps_source` luôn có. Thiếu GPS hoặc không đo được **không** chặn lưu.

### pf/notify

| HTTP | code | Ý nghĩa |
|---|---|---|
| 404 | `notify.notification_not_found` | pf/notify: không có thông báo, của người khác, ngoài phạm vi hoặc thông báo chủ đề cũ hơn 90 ngày — không lộ sự tồn tại |
| 403 | `notify.device_unregistered` | pf/notify: `POST /v1/devices/{id}/push-token` với thiết bị chưa đăng ký ở pf/sync (`POST /v1/devices`) hoặc đăng ký bởi tài khoản khác |
| 403 | `notify.device_revoked` | pf/notify: gắn token cho thiết bị đã bị thu hồi — app xóa dữ liệu cục bộ, sinh mã thiết bị mới |
| 403 | `notify.out_of_scope` | pf/notify: `POST /v1/sync/nudge` với `unit` ngoài phạm vi người gọi |
| 404 | `notify.nudge_target_not_found` | pf/notify: `device_id` không có token đẩy đang dùng hoặc ngoài phạm vi (trừ vai `device_admin`, `platform_admin`) |
| 429 | `notify.nudge_rate_limited` | pf/notify: đích đã được yêu cầu đồng bộ trong 5 phút qua, hoặc người gọi vượt 30 lần/giờ; có `retry_after_s` và header `Retry-After` |
| 422 | `notify.nudge_entity_unknown` | pf/notify: `entities[]` của `POST /v1/sync/nudge` có tên không phải entity chiều xuống của pf/sync (KN US-SYNC-02) |
| 503 | `notify.dependency_unavailable` | pf/notify: chưa nối sổ thiết bị của pf/sync; hoặc chưa nối danh bạ Thành viên HTX (pf/accounts) cho cổng `MemberNotifier` (AH-22) |
| 422 | `notify.member_notice_invalid` | pf/notify: cổng `MemberNotifier` (AH-22) từ chối nội dung thông báo cho Thành viên HTX; `errors[].field` nêu trường sai. Bên phát sinh hiện lỗi cho người thao tác |
| 422 | `notify.recipient_not_representative` | pf/notify: cổng `RepresentativeNotifier` (AH-279) có người nhận không phải Đại diện HTX đang hoạt động của HTX; cả lần gọi bị từ chối, không tạo thông báo nào |
| 422 | `notify.recipient_not_member` | pf/notify: cổng `MemberNotifier` (AH-22) có người nhận không phải Thành viên HTX đang hoạt động của HTX; cả lần gọi bị từ chối, không tạo thông báo nào |

Consumer `pf.notify.egress_anomaly` (G5, ADR-0024) không trả mã HTTP: payload `pf.metering.egress.anomaly_detected` hỏng → lỗi consumer, giao lại rồi vào `pf.notify.egress_anomaly.dlq` (R-62); giao lặp → inbox bỏ qua (R-61).
### pf/weather

| HTTP | code | Ý nghĩa |
|---|---|---|
| 422 | `weather.connection_failed` | pf/weather: "Kiểm tra kết nối" hoặc "Lưu" cấu hình thời tiết không gọi được nhà cung cấp; `detail` nêu lý do (khóa API sai, vượt hạn mức, nhà cung cấp không phản hồi, dữ liệu trả về sai) — cấu hình không được lưu. Cũng trả khi nguồn chưa được phép ở môi trường này (production thiếu `AG_WEATHER_OPEN_METEO_URL`/`AG_WEATHER_SOURCE_ADR`, ADR-0065) |
| 503 | `weather.secret_unavailable` | pf/weather: lưu khóa API khi máy chủ chưa đặt `AG_WEATHER_SECRET_KEY` (hoặc khóa đã lưu không giải mã được bằng khóa hiện tại) |
| 503 | `weather.dependency_unavailable` | pf/weather: chưa nối danh sách HTX có tọa độ của pf/cooperative |

Phạm vi theo vai dùng mã chung: Admin gọi `GET /v1/weather/today|calendar` thiếu `cooperative_ref` → 422 `validation_failed` (trường `cooperative_ref`, "Chọn HTX"); Đại diện HTX, Thành viên HTX hỏi HTX khác → 403 `forbidden`; tài khoản chưa gắn HTX → 403 `node_scope_required`; vai khác → 403.

### pf/accounts

Tài khoản cán bộ quản lý trong Keycloak qua Admin REST (KN US-ADM-01..03, HTX US-ACC-01/02, US-HTXSTATUS-01..03, CGH FN-01). Lỗi không bao giờ chứa họ tên, email, SĐT hay thân phản hồi của Keycloak (R-14).

| HTTP | code | Ý nghĩa |
|---|---|---|
| 403 | `accounts.out_of_scope` | pf/accounts: tổ chức (`org_ref`) hoặc tài khoản đích ngoài phạm vi TW → Tỉnh → Xã của người gọi; tổ chức cấp quốc gia chỉ người có phạm vi toàn quốc thao tác |
| 403 | `accounts.role_not_grantable` | pf/accounts: vai cần cấp, hoặc một vai tài khoản đích đang có, nằm ngoài ma trận cấp vai của người gọi (quản trị tỉnh chỉ `kn_officer`, `coop_manager`); tài khoản `platform_admin` chỉ `platform_admin` thao tác; vai không có trong realm |
| 409 | `accounts.role_module_not_enabled` | pf/accounts (W1.4, R-MOD-08): vai THÊM MỚI (tạo tài khoản, `POST …/assignment`) mà mọi module khai nó trong `permissions` (module.yaml) đều là `per_tenant` và đã tắt cho tenant người gọi; hoặc gán vai trò KN (`kn_tw`/`kn_tinh`/`kn_xa`) khi `pf/extension` đã tắt. Thân có `role`, `modules`. Gỡ hoặc giữ vai đang có vẫn được |
| 403 | `accounts.self_action` | pf/accounts: tự khóa, mở khóa hoặc đổi đơn vị/vai của chính mình |
| 404 | `accounts.user_not_found` | pf/accounts: không có người dùng Keycloak, hoặc người dùng thuộc tenant khác (không lộ sự tồn tại) |
| 409 | `accounts.user_exists` | pf/accounts: tên đăng nhập hoặc email đã có trong realm |
| 409 | `accounts.phone_taken` | pf/accounts: "Số điện thoại này đã được đăng ký cho một tài khoản khác." (trong tenant) |
| 409 | `accounts.state_conflict` | pf/accounts: khóa tài khoản đã khóa, mở tài khoản đang hoạt động, gửi liên kết cho tài khoản đang khóa |
| 409 | `accounts.org_inactive` | pf/accounts: gán tài khoản vào tổ chức đã vô hiệu hóa, hoặc mở khóa khi tổ chức của tài khoản đang vô hiệu hóa (kích hoạt lại tổ chức sẽ tự mở) |
| 422 | `accounts.org_invalid` | pf/accounts: không có tổ chức với `org_ref` trong tenant |
| 422 | `accounts.import_invalid` | pf/accounts: tệp nhập không phải CSV/XLSX đọc được, thiếu cột bắt buộc (`email`, `org_ref`, `roles`, `full_name` hoặc `first_name`/`last_name`), không có dòng dữ liệu hoặc quá 200 dòng — từ chối cả tệp. Cũng dùng cho nạp tài khoản KN nhiều vai trò (`POST /v1/accounts/kn-users/import`, W11.02): thiếu cột Họ tên/Email/Vai trò/Mã Nút, ô công thức, quá 300 dòng |
| 422 | `accounts.household_invalid` | pf/accounts: tài khoản nông dân — nông hộ không có, đã ngừng, chưa là thành viên HTX đang hoạt động, hoặc SĐT không khớp nông hộ nào |
| 422 | `accounts.phone_household_mismatch` | pf/accounts: SĐT không phải SĐT chủ hộ của `household_ref` đã chọn (tra chỉ mục mù kho định danh) |
| 409 | `accounts.farmer_exists` | pf/accounts: nông hộ đã có tài khoản nông dân đang dùng |
| 404 | `accounts.farmer_not_found` | pf/accounts: không có tài khoản nông dân hoặc ngoài HTX/phạm vi của người gọi |
| 503 | `accounts.activation_link_unavailable` | pf/accounts: Keycloak chưa có phần mở rộng phát liên kết hành động (`AG_KC_ACTION_LINK_URL`) — tài khoản vẫn được tạo, phát lại lượt kích hoạt sau |
| 404 | `accounts.staff_not_found` | pf/accounts: danh bạ cán bộ HTX — tài khoản không thuộc HTX của nông dân (HTX US-SUPPORT-02) |
| 404 | `accounts.contact_unavailable` | pf/accounts: cán bộ HTX chưa có SĐT hợp lệ — app ẩn nút gọi nhanh (HTX US-SUPPORT-02 AC-2) |
| 422 | `validation_failed` | pf/accounts: lý do khóa/mở khóa dưới 20 ký tự; email/SĐT/tên đăng nhập sai dạng; thiếu vai; vai sai loại tổ chức (`coop_manager` → "Vui lòng chọn HTX liên kết.") |
| 502 | `accounts.email_failed` | pf/accounts: Keycloak không gửi được email liên kết (SMTP lỗi) khi gửi lại; khi tạo tài khoản thì trả 201 với `activation_email_sent = false` |
| 503 | `accounts.dependency_unavailable` | pf/accounts: chưa cấu hình `AG_KC_*`, Keycloak không phản hồi hoặc từ chối tài khoản dịch vụ, chưa nối pf/party; không đọc được trạng thái tài khoản ở CSDL (mọi API cần đăng nhập, AH-301) |
| 410 | `accounts.reset_link_invalid` | pf/accounts (#255, ADR-0057): `POST /v1/public/password-reset/confirm` — mã sai/bị sửa, đã dùng, hết hạn (30 phút), đang được xác nhận song song hoặc tài khoản đã bị khóa; một mã chung, không phân biệt lý do |
| 422 | `accounts.password_policy` | pf/accounts (#255): mật khẩu mới không đạt chính sách realm (≥ 12 ký tự, khác tên đăng nhập, không trùng 5 mật khẩu gần nhất); liên kết đặt lại vẫn dùng lại được |
| 401 | `accounts.login_failed` | pf/accounts (FN-01/EX-02, ADR-0060): `POST /v1/public/auth/login` — sai tên đăng nhập, SĐT, mật khẩu hoặc mã OTP, kể cả tài khoản có OTP mà không gửi mã (một mã chung, không phân biệt lý do; mã định danh không tồn tại và SĐT khớp nhiều tài khoản cho phản hồi giống hệt). Thân có `remaining_attempts` (số lần thử còn lại) và `detail` "Sai tài khoản hoặc mật khẩu. Còn n lần thử." |
| 423 | `accounts.login_temporarily_locked` | pf/accounts (FN-01/BR-06, QTPQ-Q-03): khóa đăng nhập tạm — 5 lần sai liên tiếp khóa 15 phút, hai lần sai cách nhau dưới 1 giây khóa 60 giây. Thân có `retry_after_minutes` (làm tròn lên), header `Retry-After` (giây); không kiểm mật khẩu trong lúc khóa. Khác trạng thái "Đã khóa" của FN-07; Admin mở sớm bằng nút Mở khóa |
| 403 | `accounts.login_setup_required` | pf/accounts (FN-01, ADR-0060): đăng nhập đúng mật khẩu nhưng tài khoản còn việc lần đầu (đổi mật khẩu tạm, đăng ký TOTP) hoặc có vai bắt TOTP mà chưa đăng ký OTP — không phát token; hoàn tất ở trang xác thực của Keycloak (đến khi có màn đổi mật khẩu lần đầu AH-269) |
| 409 | `accounts.working_role_required` | FN-07/AH-270, realm HTX riêng: tài khoản Đại diện + Thành viên chưa chọn vai làm việc; chọn một vai có trong token và gửi `X-HTX-Role`. Thiếu lựa chọn không cấp quyền đọc/ghi nghiệp vụ; giữ nguyên actor, tenant, HTX và MFA. |
| 409 | `accounts.working_role_revoked` | FN-TK-01/EX-03, AC-06 (AH-222), realm HTX: `X-HTX-Role` là Đại diện HTX hoặc Thành viên HTX không còn trong token đã làm mới (vai bị ngừng trong lúc dùng). Web và app đọc lại vai từ token: còn một vai thì dùng luôn, còn hai vai thì về màn Chọn vai trò; câu "Vai trò đang dùng đã bị ngừng. Chọn lại vai trò làm việc." Lựa chọn Admin không có trong token vẫn là 403 `forbidden`. API và Vault trả cùng mã |
| 403 | `accounts.no_active_role` | FN-TK-01/EX-02 (AH-222), realm HTX: tài khoản không còn vai App HTX nào — "Tài khoản chưa được gán vai trò. Liên hệ quản trị viên." Ở `POST /v1/public/auth/login` chỉ báo sau khi mật khẩu đúng, không phát token và thu hồi phiên vừa phát; ở API và Vault cho token không có vai HTX |
| 403 | `accounts.temporary_password_expired` | FN-TK-02/AC-04, BR-03 (AH-223), realm HTX: `POST /v1/public/auth/login` — mật khẩu tạm đúng nhưng đã cấp quá 72 giờ (createdDate của thông tin xác thực ở Keycloak) mà chưa đổi; không phát token, không đổi mật khẩu. Không đọc được mốc cấp → coi như hết hạn. Lấy lại bằng "Quên mật khẩu?" (OTP SMS) hoặc nhờ người cấp tài khoản đặt lại |
| 409 | `accounts.last_representative` | FN-TK-02/EX-04 (AH-223), FN-07: khóa Đại diện HTX đang hoạt động cuối cùng của một HTX, hoặc chuyển tài khoản đó sang HTX khác — "HTX sẽ không còn người duyệt kết quả lô". Chưa đổi gì; gửi lại với query `confirm_no_representative=true` và `Idempotency-Key` mới. Bước hỏi lại trên giao diện, không phải bất biến dữ liệu |
| 503 | `accounts.login_unavailable` | pf/accounts (FN-01, ADR-0060): đăng nhập riêng chưa cấu hình (thiếu `AG_KC_LOGIN_*`, `AG_LOGIN_ID_KEY` hoặc `AG_KC_ADMIN_URL`) — fail-closed, không chạy ở chế độ nới lỏng |
| 401 | `accounts.login_otp_invalid` | pf/accounts (ADR-0061): bước 2 đăng nhập của Admin — mã OTP trong email sai. Thân có `remaining_attempts` và `detail` "Mã OTP không đúng. Còn n lần thử."; sai lần thứ 5 thì mã bị hủy (trả `accounts.login_otp_expired`) |
| 410 | `accounts.login_otp_expired` | pf/accounts (ADR-0061): mã OTP email đã quá 5 phút, đã dùng, đã bị hủy (sai 5 lần) hoặc đã có mã mới — đăng nhập lại để nhận mã mới |
| 403 | `accounts.login_otp_email_missing` | pf/accounts (ADR-0061): Admin đúng mật khẩu nhưng tài khoản chưa có email đã xác minh để nhận mã OTP — không gửi, không phát token; quản trị hệ thống đặt email trong Keycloak |
| 429 | `accounts.login_otp_rate_limited` | pf/accounts (ADR-0061): đã gửi 10 mã OTP trong một giờ cho tài khoản. Thân có `retry_after_minutes`, header `Retry-After` (giây) |
| 503 | `accounts.login_otp_unavailable` | pf/accounts (ADR-0061): không gửi được mã OTP — chưa cấu hình SMTP (`AG_SMTP_HOST`) cho api-platform hoặc máy chủ thư từ chối. Fail-closed: không báo "đã gửi", không phát token |
| 401 | `accounts.session_expired` | pf/accounts (FN-01, ADR-0060): `POST /v1/public/auth/refresh` — phiên Keycloak đã hết hoặc bị thu hồi (đăng xuất, khóa tài khoản); đăng nhập lại |

KN v7.7 gói P1 — gán vai trò nhiều vai × Nút × phòng ban × xã (FN-AD-04.04), ngữ cảnh phiên `X-AG-Context` (FN-CH-00.01), chế độ hỗ trợ (FN-AD-04.07):

| HTTP | code | Ý nghĩa |
|---|---|---|
| 404 | `accounts.assignment_not_found` | lần gán vai trò không có, thuộc tài khoản khác/tenant khác, hoặc đã hết hiệu lực (khi chọn ngữ cảnh) |
| 409 | `accounts.assignment_duplicate` | tài khoản đã có vai trò này trên cùng Nút (đang hoạt động) |
| 409 | `accounts.assignment_state` | sửa/thu hồi lần gán đã thu hồi; sửa mà không có thay đổi |
| 409 | `accounts.prerequisite_missing` | UR-AD-04: Nút không tồn tại, không thuộc đơn vị cấp 1/2, hoặc đơn vị chưa khai báo phòng ban — khai báo cơ cấu tổ chức và phòng ban trước |
| 422 | `accounts.department_invalid` | phòng ban không thuộc đơn vị của Nút hoặc đã bị xóa (`department_code` trong `errors`) |
| 422 | `accounts.department_required` | chọn ngữ cảnh / mở hỗ trợ: thiếu phòng ban hoặc phòng ban không thuộc vai trò |
| 409 | `accounts.department_not_open` | phòng ban chưa ở trạng thái Đang áp dụng (chưa mở / ngưng) — không chọn được |
| 422 | `accounts.commune_invalid` | xã phụ trách không thuộc Nút tỉnh của vai trò Cấp Xã |
| 409 | `accounts.duplicate_identity` | SĐT hoặc email đã là tên đăng nhập/email/SĐT của tài khoản khác (đăng nhập bằng email hoặc SĐT) |
| 403 | `accounts.kn_admin_grant` | vai trò Admin chỉ `platform_admin` gán/thu hồi, cho tài khoản đã có vai realm `platform_admin` (MFA) |
| 503 | `accounts.profile_update_unavailable` | kho tài khoản (Keycloak) chưa hỗ trợ sửa thông tin |
| 403 | `accounts.data_consent_required` | pf/accounts (AH-23, REQ-011): tài khoản HTX (`coop_manager`) chưa đồng ý phiên bản nội dung hiện hành mà gọi route nhận ảnh/GPS (`POST /v1/files`, `/v1/sync/push`, `/v1/cropcycle/seasons…`, `/v1/cropcycle/farm-logs…`, `/v1/plots…`); cả yêu cầu bị từ chối. Mở lại màn Đồng ý thu thập dữ liệu (`GET/POST /v1/me/data-consent`) |
| 409 | `accounts.data_consent_version_stale` | `POST /v1/me/data-consent`: `version` khác phiên bản hiện hành (nội dung vừa đổi) — đọc lại rồi xác nhận |
| 503 | `accounts.data_consent_unconfigured` | thiếu/sai tham số `accounts.data_consent.version` hoặc `accounts.data_consent.text:<mã>` (pf/masterdata) — fail-closed: route nhận ảnh/GPS của tài khoản HTX vẫn bị chặn |
| 428 | `accounts.context_required` | route KN v7.7 cần header `X-AG-Context` (chưa chọn vai trò + phòng ban) |
| 403 | `accounts.context_invalid` | `X-AG-Context` không phải UUID, không tồn tại trong tenant, hoặc thuộc người khác (chống giả header) |
| 403 | `accounts.context_expired` | ngữ cảnh quá 24 giờ hoặc lần gán hết hiệu lực — chọn lại |
| 403 | `accounts.context_revoked` | vai trò đã thu hồi/đổi vai, phòng ban không còn trong vai trò hoặc không còn Đang áp dụng, tài khoản bị khóa, phiên hỗ trợ đã kết thúc |
| 403 | `accounts.account_locked` | tài khoản bị khóa — "Tài khoản đã bị khóa, vui lòng liên hệ Admin để mở khóa." Ở `POST /v1/public/auth/login` (FN-01/EX-03): mã định danh khớp tài khoản đã bị khóa (FN-07) thì báo "Tài khoản đã bị khóa. Liên hệ người đã cấp tài khoản để mở khóa." dù mật khẩu đúng hay sai. Mọi API cần đăng nhập (Application và Admin API, FN-01/EX-06, AH-301) trả mã này kèm câu EX-03 khi token còn hạn thuộc tài khoản đang Đã khóa — web và app xóa phiên rồi về màn đăng nhập |
| 403 | `mfa_required` | ngữ cảnh Admin và chế độ hỗ trợ bắt buộc token có yếu tố thứ hai |
| 422 | `accounts.support_reason_required` | thao tác ghi trong chế độ hỗ trợ thiếu header `X-AG-Reason` (≥ 10 ký tự, UTF-8 mã hóa phần trăm) |
| 404 | `accounts.support_session_not_found` | phiên hỗ trợ không có hoặc của Admin khác |
| 409 | `accounts.support_session_ended` | thoát phiên hỗ trợ đã kết thúc |
| 403 | `accounts.context_read_only` | W11.07: thao tác ghi trong ngữ cảnh chỉ xem (Lãnh đạo đơn vị ở phòng ban ngoài lần gán, nhóm Ban Giám đốc) — chặn ở middleware cho mọi route; đổi ngữ cảnh vẫn được |
| 422 | `accounts.internal_unit_invalid` | W11.07: thuộc tính vai trỏ đơn vị nội bộ không có trong đơn vị của lần gán hoặc đã ngừng |
| 422 | `accounts.facility_invalid` | W11.41: `facility_refs` của phạm vi Cấp Xã trỏ ref không phải cơ sở giết mổ đang dùng của danh mục CNTS (pf/masterdata) |
| 422 | `accounts.facility_commune_mismatch` | W11.42: cơ sở giết mổ trong `facility_refs` của lần gán Cấp Xã không thuộc xã phụ trách nào của lần gán (xã của cơ sở theo danh mục CNTS hôm nay) |
| 404 | `accounts.internal_unit_not_found` | W11.07: đơn vị nội bộ không có |
| 409 | `accounts.internal_unit_code_taken` | W11.07: mã đơn vị nội bộ đã có trong đơn vị (mã không tái sử dụng) |
| 409 | `accounts.internal_unit_state` | W11.07: ngừng đơn vị đã ngừng / dùng lại đơn vị đang dùng |
| 422 | `accounts.internal_unit_org_invalid` | W11.07: đơn vị nội bộ chỉ khai cho Nút cấp 1/2 (TTKNQG, TTKN tỉnh) đang hoạt động |
| 422 | `accounts.internal_unit_department_invalid` | W11.07: phòng ban của đơn vị loại phòng không phải phòng ban (chưa xóa) của cùng đơn vị |
| 404 | `accounts.delegation_not_found` | W11.07: ủy quyền không có, hoặc người thu hồi không phải người giao (không lộ ủy quyền của người khác) |
| 403 | `accounts.delegation_forbidden` | W11.07: người ủy quyền không phải lãnh đạo phòng Cấp Tỉnh, ngữ cảnh chỉ xem/hỗ trợ, hoặc phòng ban khác phòng ban của phiên |
| 422 | `accounts.delegation_grantee_invalid` | W11.07: người nhận không có vai Cấp Tỉnh còn hiệu lực (tới hết hạn ủy quyền) cùng đơn vị, cùng phòng ban |
| 409 | `accounts.delegation_state` | W11.07: thu hồi ủy quyền đã thu hồi hoặc đã hết hạn |

Nhập hàng loạt: lý do theo dòng dùng nhãn "Thiếu Email", "Sai định dạng Email", "Sai định dạng vai trò", "SĐT đã tồn tại", "Tên đăng nhập hoặc Email đã tồn tại", "Trùng với dòng N trong tệp", "Tổ chức ngoài phạm vi phụ trách", "Vai trò vượt quyền cấp của bạn". Thao tác loạt trả `code` của từng tài khoản trong `items[]`.

### mkg/hub (API nội bộ MKG — `cmd/api-internal`, `contracts/openapi/mkg-internal.yaml`)

| HTTP | code | Khi nào |
|---|---|---|
| 404 | `hub.facility_not_found` | Cơ sở không có (hoặc chưa được duyệt lần nào) trong tenant của token |
| 404 | `hub.version_not_found` | Không có phiên bản dữ liệu chủ số `{version}` của cơ sở |
| 404 | `hub.lot_not_found` | Không có lô trong tenant; lô vào của mẻ không tồn tại |
| 404 | `hub.movement_not_found` | Không có dịch chuyển tồn cần bù |
| 403 | `self_approval_forbidden` | Người duyệt phiên bản dữ liệu chủ là người đề xuất (R-56; DB chặn lần hai bằng CHECK) |
| 409 | `hub.code_taken` | Mã cơ sở đã dùng bởi cơ sở khác (hiện hành hoặc đang chờ duyệt) |
| 409 | `hub.pending_version_exists` | Cơ sở đang có một phiên bản chờ duyệt — duyệt/từ chối trước khi đề xuất tiếp |
| 409 | `hub.version_not_pending` | Phiên bản đã được duyệt hoặc từ chối |
| 409 | `hub.facility_inactive` | Nhận lô hoặc chạy mẻ ở cơ sở đã ngừng dùng |
| 409 | `hub.insufficient_stock` | Không đủ tồn THEO LÔ (xuất, lấy vào mẻ, hoặc bù làm tồn âm) — không có lô thì không có hàng |
| 409 | `hub.already_corrected` | Dịch chuyển đã có dòng bù; sai tiếp thì ghi nghiệp vụ mới |
| 409 | `hub.id_reused` | `id` lô do thiết bị sinh đã dùng cho bản ghi khác |
| 422 | `validation_failed` | Dữ liệu vào sai (khối lượng không phải chuỗi thập phân ≤ 3 chữ số, độ ẩm ngoài 0..100, tọa độ ngoài WGS84, thiếu lý do thay đổi ≥ 10 ký tự, từ chối thiếu lý do, `event_time` ở tương lai), xem `errors[]` |
| 422 | `hub.ratio_invalid` | Tỷ lệ nguồn của lô không hợp lệ: Σ khác 1 chính xác, > 6 chữ số, ≤ 0, trộn `mass_kg` với `ratio`, phần đóng góp < 0.000001 |
| 422 | `hub.negative_loss` | Mẻ có khối lượng ra lớn hơn khối lượng vào |
| 422 | `hub.lot_other_facility` | Lô vào mẻ / lô chỉ định khi xuất không thuộc cơ sở của thao tác |
| 422 | `hub.duplicate_lot_input` | Một lô xuất hiện hai lần trong cùng mẻ / phiếu xuất |
| 422 | `hub.allocation_mismatch` | Phân bổ tay theo lô có tổng khác lượng xuất |
| 422 | `hub.correction_unsupported` | Bù trực tiếp chỉ cho `receive` và `dispatch`; dòng của mẻ biến đổi sửa bằng mẻ bù (câu hỏi mở Q-MKG-05) |
| 422 | `hub.parent_invalid` | Cơ sở cha không phải hub hiện hành khác chính nó |
| 422 | `hub.boundary_invalid` | Ranh giới không phải Polygon/MultiPolygon WGS84 hợp lệ |
| 500 | `hub.valve_denied` | Van công bố từ chối payload (hợp đồng thiếu/chưa duyệt, trường ngoài hợp đồng) — lỗi lập trình, không có gì được ghi |
| 404 | `hub.param_set_not_found` | G3: bộ tham số không phải `risk` / `weigh` |
| 404 | `hub.param_version_not_found` | G3: không có phiên bản tham số số `{version}` |
| 409 | `hub.param_pending_exists` | G3: bộ tham số đang có phiên bản chờ duyệt |
| 409 | `hub.weigh_ticket_unknown` | G3 (Q-MKG-04): nhận lô với `weigh_ticket_ref` mà hub chưa nhận sự kiện phiếu cân HUB_IN — thử lại sau |
| 409 | `hub.weigh_ticket_used` | G3: phiếu cân đã dùng cho lần nhận khác (hoặc đã áp vào lô nhập tay) |
| 422 | `hub.weigh_ticket_lot_mismatch` | G3: `id` lô khác `lot_ref` của phiếu cân |
| 422 | `hub.weigh_mass_mismatch` | G3: `mass_kg` khác khối lượng phiếu cân (để trống để lấy theo phiếu); nhận chuyển kho: khác Σ phiếu |
| 422 | `hub.weigh_ticket_required` | G3: tham số `hub.weigh.v1` bật `ticket_required` — cần `weigh_ticket_ref`, hoặc `manual_reason` (10..500 ký tự) khi cân hỏng |
| 404 | `hub.stocktake_not_found` | G3 (Q-MKG-06): không có phiên kiểm kê trong tenant |
| 409 | `hub.stocktake_pending_exists` | G3: cơ sở đang có phiên kiểm kê chờ duyệt — duyệt/từ chối, hoặc đếm lại với `supersedes_id` + `reason` |
| 409 | `hub.stocktake_not_pending` | G3: phiên kiểm kê đã duyệt / từ chối / bị thay |
| 409 | `hub.stocktake_stale` | G3: tồn theo sổ đã đổi kể từ lúc đếm — đếm lại |
| 422 | `hub.stocktake_lines_invalid` | G3: dòng kiểm kê lặp dạng hàng hoặc thiếu một dạng hàng đang có tồn |
| 403 | `self_approval_forbidden` | G3: người duyệt phiên kiểm kê là người đếm; người duyệt tham số là người đặt (R-56; DB chặn lần hai bằng CHECK) |
| 404 | `hub.transfer_not_found` | G3 (Q-MKG-10): không có phiếu chuyển kho |
| 409 | `hub.transfer_not_in_transit` | G3: phiếu chuyển đã nhận |
| 422 | `hub.transfer_same_facility` | G3: cơ sở đích trùng cơ sở đi |
| 422 | `hub.transfer_wrong_facility` | G3: nhận ở cơ sở không phải đích của phiếu chuyển |
| 422 | `hub.transfer_ticket_invalid` | G3: phiếu cân không phải phiếu HUB_IN (đến) của một lô nguồn thuộc phiếu chuyển, hoặc lặp |

Thông báo hàng đến (G4, proto FM-05, `GET /v1/hub/arrivals`): `status` khác `expected | arrived | cancelled` hoặc `facility_id` / `cursor` không phải UUID → 422 `validation_failed`. Mốc chuyến tới lệch thứ tự hay lặp (consumer `mkg.hub.trip_milestone`) không phải lỗi: trạng thái chỉ tiến `expected → arrived`, `cancelled` chỉ từ `expected`, mốc cũ bị bỏ qua.

### mkg/measurement (API nội bộ MKG — `cmd/api-internal`, `contracts/openapi/mkg-internal.yaml`)

| HTTP | code | Khi nào |
|---|---|---|
| 404 | `measurement.lot_not_found` | Lô chưa có phiếu cân (hoặc chưa được đối soát) trong tenant của token |
| 404 | `measurement.ticket_not_found` | Không có phiếu cân |
| 404 | `measurement.device_not_found` | Không có thiết bị cân / kỳ đăng ký |
| 404 | `measurement.session_not_found` | Không có phiên cân |
| 404 | `measurement.version_not_found` | Không có phiên bản dung sai / định mức hao hụt số `{seq}` |
| 404 | `measurement.dispute_not_found` | Không có hồ sơ tranh chấp |
| 404 | `measurement.import_not_found` | Không có lần nhập số cân của khách |
| 403 | `self_approval_forbidden` | Người duyệt thiết bị / dung sai / định mức là người đề xuất (R-56; DB chặn lần hai bằng CHECK) |
| 409 | `measurement.device_taken` | `device_id` đã đăng ký ở tài khoản khác (một thiết bị gắn một tenant mãi mãi) |
| 409 | `measurement.pending_exists` | Thiết bị đang có đề xuất đăng ký chờ duyệt |
| 409 | `measurement.not_pending` | Đề xuất không còn chờ duyệt |
| 409 | `measurement.device_not_active` | Thiết bị / kỳ đăng ký không hiệu lực (chưa duyệt, đã thu hồi, đã có kỳ mới) |
| 409 | `measurement.session_conflict` | Thiết bị (kỳ) đang có phiên mở, hoặc `counter_from` không lớn hơn `counter_to` của phiên đã đóng trước |
| 409 | `measurement.session_closed` | Phiên cân đã đóng |
| 409 | `measurement.reconciliation_incomplete` | Lô chưa đủ phiếu để đối soát (HUB: đủ ba điểm; DIRECT: CUSTOMER_IN) |
| 409 | `measurement.dispute_transition` | Thao tác không hợp lệ ở trạng thái hồ sơ (vd kết luận khi chưa xem xét; thêm bằng chứng khi đã đóng) |
| 409 | `measurement.no_hub_in` | Lập bằng chứng MRV khi lô chưa có phiếu HUB_IN |
| 409 | `measurement.no_plot_sources` | Lô không có nguồn thửa (hoặc chưa nối nguồn gốc lô mkg/hub) |
| 409 | `measurement.no_customer_in` | G3-2: lập bằng chứng MRV cho lô DIRECT khi chưa có phiếu CUSTOMER_IN |
| 409 | `measurement.collection_link_conflict` | G3-2: lệnh gom đã gắn với lô cân khác, hoặc lô đã gắn lệnh gom khác mà không có lý do đổi (mở phiên cân có `collection_order_ref`, `POST …/lots/{id}/collection`) |
| 422 | `measurement.invalid_ticket` | Phiếu vi phạm hợp đồng TicketWriter: đã có phiếu hiệu lực ở điểm cân (cần `supersedes_id`), phiếu bù trỏ phiếu khác lô/điểm hoặc đã bị bù, HUB_IN/HUB_OUT trên lô DIRECT, tuyến khác tuyến của lô, nhập tay thiếu bằng chứng/lý do, `id` đã dùng |
| 422 | `measurement.window_incomplete` | Cửa sổ số đo có bộ đếm thiếu (không bao giờ nội suy) |
| 422 | `validation_failed` | Dữ liệu vào sai (khối lượng không phải chuỗi ≤ 3 chữ số, phần trăm ngoài 0..100 hoặc > 2 chữ số, khóa Ed25519 không 32 byte, `cert_sha256` không phải hex 64, lý do < 10 ký tự, ngưỡng nghiêm trọng < ngưỡng cờ, khoảng ẩm không liền nhau) |
| 500 | `measurement.valve_denied` | Van công bố từ chối payload `mrv_collection_evidence` (hợp đồng thiếu, trường ngoài hợp đồng) — không có gì được ghi |

### mkg/measurement — ingest (`cmd/ingest`, `POST /v1/ingest/batches` qua mTLS)

Agent biên nhận `200` + `{device_id, epoch, high_water_counter}` khi lô đã commit (gửi lặp cùng lô trả đúng xác nhận cũ) và chỉ xóa đệm tới `high_water_counter`. `429` và `5xx` → gửi lại sau; mọi `4xx` khác → **không** gửi lại, cách ly lô và báo động (ADR-0019).

| HTTP | code | Khi nào |
|---|---|---|
| 400 | `edge.decode` | Thân không phải lô `agrigreen.edge.batch.v1`: JSON hỏng, khóa lạ, thiếu khóa (kể cả `ntp_offset_ms`), dữ liệu thừa |
| 422 | `edge.format` · `edge.device_id` · `edge.epoch` · `edge.counter_range` · `edge.ntp_offset` · `edge.reading` | Lô sai ràng buộc hợp đồng (`edgewire.Validate`; mã như `contracts/edge/batch.v1.vectors.json`) |
| 422 | `edge.key_id` | `key_id` của lô không khớp khóa nguồn đã duyệt của kỳ `(device_id, epoch)` |
| 422 | `edge.signature` | Chữ ký Ed25519 sai dạng hoặc không hợp lệ với khóa đã duyệt |
| 401 | `ingest.client_cert_required` | Không có chứng thư mTLS client (listener đã chặn ở bắt tay; mã này là lớp phòng thủ thứ hai) |
| 403 | `ingest.device_mismatch` | `device_id` của lô không trùng CN/SAN của chứng thư client (R-16) |
| 403 | `ingest.unknown_device` | `(device_id, epoch)` chưa đăng ký hoặc chưa được duyệt trong sổ thiết bị |
| 403 | `ingest.cert_mismatch` | Chứng thư client hợp lệ với CA nhưng không phải chứng thư đã duyệt của kỳ (SHA-256 DER khác) |
| 403 | `ingest.device_revoked` | Thiết bị đã bị thu hồi — lô đã nhận trước đó giữ nguyên (RB-1) |
| 409 | `ingest.epoch_superseded` | Kỳ đăng ký đã được thay; bộ đếm của kỳ cũ không bao giờ nhận thêm — đăng ký kỳ mới |
| 409 | `ingest.batch_conflict` | Đã có lô cùng `(device_id, epoch, counter_from)` nhưng khác `payload_sha256`/`counter_to` — báo động (thiết bị hỏng hoặc bị giả), không ghi gì |
| 409 | `ingest.counter_regression` | Lô chồng lấn hoặc lùi bộ đếm so với lô cuối đã nhận của `(device_id, epoch)`. Khoảng trống thì được nhận và giám sát báo mất lô |
| 413 | `payload_too_large` | Thân vượt `edgewire.MaxBodyBytes` (1 MiB) |
| 429 | `ingest.rate_limited` | Vượt tốc độ theo thiết bị (`AG_INGEST_RATE_PER_MIN`, `AG_INGEST_RATE_BURST`); có `Retry-After` |

Mã của vòng tích phân (không trả qua HTTP; nhãn `code` của metric `ag.ingest.integrations` và log `event=ingest.integrate`): `ingest.window_incomplete` (cửa sổ thiếu bộ đếm — thử lại, báo động sau `AG_INGEST_STUCK_AFTER`), `ingest.no_stable_readings`, `ingest.non_positive_net` (tổng ≤ bì), `ingest.window_too_large`, `ingest.window_corrupt`, `measurement.invalid_ticket` (TicketWriter từ chối).

### mkg/fieldops (API nội bộ MKG — `cmd/api-internal`, `contracts/openapi/mkg-internal.yaml`)

| HTTP | code | Khi nào |
|---|---|---|
| 400 | `fieldops.cursor_invalid` | Con trỏ pull bị sửa, cắt, hoặc của thiết bị/tài khoản khác — pull lại không có `cursor` |
| 403 | `self_approval_forbidden` | Người duyệt lệnh gom là người lập (hoặc người sửa kế hoạch gần nhất); người duyệt / từ chối phiên bản tham số (`baling_deadline_days`) là người đề xuất — R-56; DB chặn lần hai bằng CHECK |
| 403 | `fieldops.device_mismatch` | Thiếu header `X-Device-Id`, hoặc `device_id` của lô đồng bộ khác header |
| 404 | `fieldops.order_not_found` | Không có lệnh gom trong tenant của token |
| 404 | `fieldops.roll_count_not_found` | Không có bản ghi đếm cuộn cần bù |
| 404 | `fieldops.crew_not_found` | Không có tổ gom (đường dẫn `/v1/fieldops/crews/{id}`) trong tenant của token |
| 404 | `fieldops.param_not_found` | Khóa tham số lạ (G3 chỉ có `baling_deadline_days`) hoặc không có phiên bản cần quyết định |
| 409 | `fieldops.order_transition` | Chuyển trạng thái không hợp lệ (sửa kế hoạch sau khi duyệt, duyệt lệnh không còn `planned`, đóng lệnh chưa giao tổ, hủy lệnh đã đóng/hủy) |
| 409 | `fieldops.order_not_open` | Ghi số / mở ca trên lệnh chưa duyệt, đã đóng hoặc đã hủy |
| 409 | `fieldops.stage_already_counted` | Công đoạn này của thửa đã có số — sửa bằng bản ghi bù |
| 409 | `fieldops.already_corrected` | Bản ghi đã bị bù; bù bản ghi hiệu lực mới nhất |
| 409 | `fieldops.id_reused` | `id` do máy sinh đã dùng cho bản ghi khác (khác `idem_key`) |
| 409 | `fieldops.nothing_to_confirm` | Thửa chưa có số xếp ghe/xe nên chưa có bảng kê để HTX xác nhận |
| 409 | `fieldops.statement_stale` | Xác nhận theo `statement_revision` cũ — MKG đã sửa số sau đó |
| 409 | `fieldops.crew_inactive` | Giao việc cho tổ gom đã ngừng hoạt động (proto FM-07) — bật lại tổ hoặc chọn tổ khác |
| 409 | `fieldops.crew_over_capacity` | Tải/ngày của tổ (các lệnh `assigned` khác + việc này) vượt `capacity_per_day` ít nhất một ngày (proto FM-06); `detail` nêu ngày và tải. Giám sát giao tay được vượt khi ghi `override_reason`; xác nhận gợi ý (`mode = suggested`) không bao giờ vượt |
| 409 | `fieldops.crew_code_taken` | Mã tổ gom đã dùng cho tổ khác trong tenant |
| 409 | `fieldops.crew_version_conflict` | `expected_version` khác phiên bản hiện hành của tổ — tải lại rồi sửa |
| 409 | `fieldops.crew_transition` | Ngừng tổ đã ngừng, bật lại tổ đang hoạt động |
| 409 | `fieldops.param_already_decided` | Phiên bản tham số đã được duyệt hoặc từ chối |
| 422 | `validation_failed` | Dữ liệu vào sai (thiếu `rolls`, `loose_kg` khi có cuộn, lý do < 10 ký tự, ngày không phải YYYY-MM-DD, khung > 90 ngày, `event_time` ở tương lai…), xem `errors[]` |
| 422 | `fieldops.plot_not_in_order` | Thửa không thuộc lệnh gom |
| 422 | `fieldops.previous_stage_missing` | Công đoạn trước chưa có số (proto FM-03) |
| 422 | `fieldops.stage_exceeds_previous` | Số cuộn nhiều hơn công đoạn trước (proto FM-04) — đếm lại hoặc bù công đoạn trước |
| 422 | `fieldops.discrepancy_reason_required` | Số cuộn ít hơn công đoạn trước mà thiếu `discrepancy_reason` (proto FM-04) |
| 422 | `fieldops.unit_mismatch` | Công đoạn trước đếm cuộn mà công đoạn sau ghi rơm rời (hoặc ngược lại) |
| 422 | `fieldops.next_stage_conflict` | Bản bù làm công đoạn sau vi phạm FM-04 — bù công đoạn sau trước |
| 422 | `fieldops.htx_not_found` | Application API không có (hoặc chưa chia sẻ — câu hỏi RB-2) HTX, hoặc HTX đã vô hiệu hóa |
| 422 | `fieldops.plot_not_found` | Application API không có (hoặc chưa chia sẻ) thửa |
| 422 | `fieldops.plot_other_htx` | Thửa không thuộc HTX của lệnh gom, là thửa nháp hoặc đã ngừng dùng |
| 422 | `fieldops.before_harvest` | Số cuộn công đoạn `bale` có ngày (giờ VN của `event_time`) trước ngày gặt của thửa (proto FM-01) — mốc là ngày mở cửa sổ gặt của vụ (`harvest_open_date`, không có thì ngày gặt dự kiến). Vụ đọc qua bề mặt partner `GET /v1/partner/season-harvest-dates` (ADR-0020, cấp quyền `season_harvest_dates`), mất kết nối thì dùng bảng đệm. Chưa biết ngày gặt → KHÔNG lỗi, bản ghi gắn cờ `harvest_check.check = unknown/unavailable` và cảnh báo |
| 422 | `fieldops.crew_unknown` | `crew_ref` khi giao việc không có trong sổ tổ gom của tenant |
| 422 | `fieldops.workload_required` | Giao / gợi ý thiếu khối lượng việc theo đơn vị năng lực của tổ (`expected_bales` với tổ `bales`, `expected_ha` với tổ `ha`) |
| 500 | `fieldops.valve_denied` | Van công bố từ chối payload — lỗi lập trình, không có gì được ghi |
| 503 | `fieldops.directory_unavailable` | Không gọi được Application API (chưa cấu hình tài khoản dịch vụ MKG, lỗi mạng, token); W5.5: nguồn `AG_FIELDOPS_DIRECTORY_SOURCE=feed` mà chưa cấu hình feed của cổng tích hợp (tiến trình không khởi động — không tới được lời gọi) |

Kết quả theo bản ghi của `POST /v1/fieldops/sync/push` dùng thêm `fieldops.unknown_entity` (entity khác `roll_count`) và `fieldops.sink_failed` (lỗi hệ thống — máy giữ và tự gửi lại).

Số hiệu ghe (G4, trường tùy chọn `vessel_code` của bản ghi đếm, proto FM-05): gửi ở công đoạn khác `boat_load`, dài quá 32 ký tự (sau chuẩn hóa) hoặc có ký tự ngoài chữ / số / `.` `-` `/` → 422 `validation_failed` (`errors[].field = vessel_code`, hoặc `payload.vessel_code` qua sync push — kết quả `rejected`).

Cảnh báo không chặn (mảng `warnings` của kết quả ghi, không phải lỗi): `fieldops.harvest_date_unknown`, `fieldops.harvest_date_unavailable` (FM-01, chưa biết ngày gặt), `fieldops.planned_before_harvest` (ngày bắt đầu dự kiến trước ngày gặt), `fieldops.baling_deadline_at_risk` (ngày kết thúc dự kiến sau hạn cuộn FM-02), `fieldops.crew_over_capacity_override` (giám sát giao vượt năng lực kèm lý do, FM-06).

### mkg/logistics (API nội bộ MKG — `cmd/api-internal`, `contracts/openapi/mkg-internal.yaml`, tag logistics)

| HTTP | code | Khi nào |
|---|---|---|
| 403 | `forbidden` | Thiếu vai: lập / hủy chuyến, gán phương tiện, lập chặng, hoàn tất, danh mục ghe, đề xuất tham số cần `dispatcher`; mốc chuyến cần `driver` (hoặc `dispatcher`); duyệt tham số cần `chief_accountant` |
| 403 | `self_approval_forbidden` | Người duyệt / từ chối phiên bản tham số cước là người đề xuất (R-56); DB chặn lần hai bằng CHECK |
| 403 | `logistics.not_assigned_driver` | G4 tích hợp: người chỉ có vai `driver` ghi mốc cho chuyến không giao cho mình (`driver_ref` ≠ `sub` của token). Điều phối ghi được cho mọi chuyến |
| 404 | `logistics.trip_not_found` | Không có chuyến trong tenant của token; người chỉ có vai `driver` đọc chuyến không giao cho mình (không lộ sự tồn tại) |
| 404 | `logistics.vessel_not_found` | Không có phương tiện trong danh mục của tenant |
| 404 | `logistics.param_not_found` | Khóa tham số lạ hoặc không có phiên bản cần quyết định |
| 404 | `logistics.route_snapshot_not_found` | Chặng không có ảnh chụp định tuyến (km nhập tay) hoặc không thuộc kế hoạch hiệu lực |
| 404 | `logistics.file_not_found` | G4 (L-11): `file_ref` không phải tệp đã tải qua `POST /v1/logistics/files` trong tenant; tải nội dung tệp không có ở kho |
| 404 | `logistics.trip_document_not_found` | Bản bù chứng từ chuyến có `supersedes_id` không phải chứng từ của chuyến này |
| 409 | `logistics.trip_transition` | Chuyển trạng thái bị cấm — chỉ tiến `planned → departed → arrived → completed`, hủy từ `planned`/`departed`; mốc tài xế đi từng bậc. DB chặn lần hai (trigger `trip_forward_only` trên `trip_current`) |
| 409 | `logistics.trip_closed` | Thao tác trên chuyến đã hoàn tất / đã hủy (gán phương tiện, lập chặng, mốc) |
| 409 | `logistics.vessel_code_taken` | Số hiệu (đã chuẩn hóa: bỏ khoảng trắng, chữ hoa) đã có trong danh mục (proto GH-01) |
| 409 | `logistics.vessel_version_stale` | `expected_version` khác phiên bản hiện hành của phương tiện |
| 409 | `logistics.param_decided` | Phiên bản tham số đã được duyệt hoặc từ chối |
| 422 | `validation_failed` | Dữ liệu vào sai (phương thức, tọa độ, kg, lý do < 10 ký tự, `event_time` ở tương lai, loại đơn giá không có đơn giá, mốc chuyến chỉ có một trong `lat`/`lng`, `accuracy_m` âm hoặc không kèm tọa độ, `assigned_to_me` ≠ true/false, `updated_since` không phải RFC 3339…), xem `errors[]` |
| 422 | `logistics.manual_km_reason_required` | `manual_km` không kèm `manual_reason` (10–500 ký tự) |
| 422 | `logistics.correction_reason_required` | Hoàn tất lại chuyến đã `completed` (bản bù) mà thiếu `correction_reason` |
| 413 | `logistics.file_too_large` | Tệp chứng từ chuyến > 15 MB |
| 415 | `logistics.file_type` | Tệp không phải PDF / JPEG / PNG / WebP (nhận diện theo nội dung, không theo Content-Type client khai) |
| 422 | `logistics.file_checksum` | `sha256` khai báo khác SHA-256 nội dung tệp |
| 503 | `logistics.file_store_unavailable` | Chưa cấu hình kho đối tượng trong lãnh thổ (`AG_S3_*` / `AG_OBJSTORE_DIR`) — tải / đọc tệp chứng từ không được |

Chứng từ chuyến (G4, L-11, `POST /v1/logistics/trips/{id}/documents`): người chỉ có vai `driver` ghi cho chuyến không giao cho mình → 403 `logistics.not_assigned_driver`; chuyến đã hủy → 409 `logistics.trip_closed`; `kind`/`signer_role` lạ, `signed_at` ở tương lai, bản bù thiếu `correction_reason` → 422 `validation_failed`.

Định tuyến **không bao giờ** là lỗi của API: nền tảng lỗi, thiếu cấp quyền `waterway_routes` (403 của `/v1/partner/waterway/route`) hoặc mạng không có đường → chặng dự phòng Haversine × #10 (nhãn `haversine`). Cảnh báo không chặn (mảng `warnings` / `flags`): `no_vehicle`, `no_route`, `vessel_unregistered`, `vessel_inactive`, `registration_expired`, `registration_expiring` (GH-02), `payload_exceeded` (FM-05, > 1,1 × tải), `weigh_variance` (lệch cân > 5 %), `routing_unavailable`, `no_waterway_route`, `waterway_suggested` (decideMode), `rolls_corrected`.

Thông báo cảnh báo L-08 (job `logistics_alerts`, `GET /v1/logistics/alert-notices`, không phải lỗi): `trip_unweighed` (xuống ghe quá `logistics.trip.unweighed_alert_hours` chưa cân), `registration_expired`, `registration_expiring` (GH-02).

### mkg/orders (API nội bộ MKG — `cmd/api-internal`, `contracts/openapi/mkg-internal.yaml`, tag `orders`)

| HTTP | code | Khi nào |
|---|---|---|
| 403 | `self_approval_forbidden` | Người duyệt hợp đồng / đơn mua / phiếu nhận / phiên bản tham số, hoặc người xác nhận đơn bán vượt ngưỡng giá, là người lập — R-56; DB chặn lần hai bằng CHECK |
| 403 | `orders.price_approval_required` | Xác nhận đơn bán có giá lệch giá bảng / chiết khấu vượt ngưỡng (`orders.sales.price_approval_delta_pct`, `orders.sales.discount_approval_pct` — tạm, chờ khách, mặc định 0) mà người gọi không có vai `sales_approver` |
| 404 | `orders.contract_not_found` | Không có hợp đồng / phiên bản trong tenant của token |
| 404 | `orders.no_contract` | `GET /v1/orders/contract-terms`: HTX không có hợp đồng mua rơm hiệu lực tại ngày đó (port `ErrNoContract` — quyết toán không đoán giá, proto PM-03) |
| 404 | `orders.po_not_found` | Không có đơn mua |
| 404 | `orders.receipt_not_found` | Không có phiếu nhận hàng |
| 404 | `orders.sales_order_not_found` | Không có đơn bán |
| 404 | `orders.delivery_not_found` | Không có giao nhận |
| 404 | `orders.param_not_found` | Khóa tham số lạ hoặc không có phiên bản cần quyết định |
| 404 | `orders.file_not_found` | G4: không có tệp chứng từ (`GET /v1/orders/files/{id}`, nội dung không có ở kho) |
| 409 | `orders.contract_overlap` | proto CT-01: HTX đã có hợp đồng hiệu lực chồng thời gian (khi lập, và kiểm lại khi duyệt) — chấm dứt hợp đồng cũ trước |
| 409 | `orders.contract_transition` | Sửa hợp đồng không hiệu lực / đang có phiên bản chờ duyệt; duyệt phiên bản không `pending`; chấm dứt hợp đồng không có phiên bản hiệu lực |
| 409 | `orders.po_transition` | Duyệt đơn mua không ở `draft`; hủy đơn đã hủy / bị từ chối hoặc đã có phiếu nhận hiệu lực |
| 409 | `orders.po_not_approved` | Lập phiếu nhận hàng cho đơn mua chưa duyệt |
| 409 | `orders.receipt_not_weighed` | Duyệt phiếu nhận `awaiting_weigh` (chưa có phiếu cân HUB_IN của lô) |
| 409 | `orders.receipt_transition` | Thao tác trên phiếu nhận đã duyệt / từ chối (bù số nhận, quyết định lại) |
| 409 | `orders.order_transition` | Đơn bán chỉ chuyển tiến (proto advanceSalesOrder): lùi / lặp trạng thái, hủy sau khi đang giao, lập lịch giao cho đơn chưa xác nhận |
| 409 | `orders.delivery_transition` | Xuất giao lượt không `planned`; chấp nhận lượt chưa `dispatched`; bù giao nhận chưa `accepted`; hủy / từ chối sai trạng thái |
| 409 | `orders.customer_in_missing` | Chấp nhận (hoặc bù) giao nhận khi chưa có phiếu cân CUSTOMER_IN của lô — khối lượng chấp nhận chỉ lấy từ measurement, không nhập tay |
| 409 | `orders.param_already_decided` | Phiên bản tham số đã được duyệt hoặc từ chối |
| 422 | `validation_failed` | Dữ liệu vào sai: proto CT-02 (giá / cam kết ≤ 0, kết thúc trước bắt đầu), CT-03 (cách tính khác `per_tonne`/`per_bale`), khối lượng / đơn giá ≤ 0, số cuộn lẻ, chiết khấu ngoài 0..<100, lý do < 10 ký tự, rơm theo kg mà nhập tay `received_qty`, đơn giá khác hợp đồng…, xem `errors[]` |
| 422 | `orders.basis_mismatch` | Đơn vị đơn mua rơm khác cách tính của hợp đồng hiệu lực (per_tonne ↔ kg, per_bale ↔ bale) |
| 422 | `orders.price_required` | Đơn mua rơm không có hợp đồng hiệu lực tại ngày dự kiến nhận và không nhập đơn giá — hệ thống không đoán giá |
| 422 | `orders.ticket_unknown` | Bù giao nhận với `customer_in_ticket_ref` chưa nhận từ measurement, hoặc không phải CUSTOMER_IN của cùng lô |
| 413 | `orders.file_too_large` | G4: tệp chứng từ > 15 MB |
| 415 | `orders.file_type` | Tệp không phải PDF / JPEG / PNG / WebP (nhận diện theo nội dung) |
| 422 | `orders.file_checksum` | `sha256` khai báo khác SHA-256 nội dung tệp |
| 422 | `orders.file_purpose` | `file_ref` đã tải cho mục đích khác (biên bản chênh lệch phiếu nhận ↔ chứng từ giao nhận). `file_ref` chưa đăng ký (tệp ở hệ thống khác, bản ghi trước G4) vẫn được nhận — tương thích ngược |
| 503 | `orders.file_store_unavailable` | Chưa cấu hình kho đối tượng trong lãnh thổ (`AG_S3_*` / `AG_OBJSTORE_DIR`) cho tệp chứng từ |

Cảnh báo không chặn (trường của phiếu nhận, không phải lỗi): `needs_variance_report = true` + `audit_note` khi |nhận − đặt| / đặt × 100 > `orders.receipt.po_variance_warn_pct` (mặc định 3, tạm chờ khách — proto `RECEIPT_VARIANCE_TOLERANCE_PCT`); duyệt vẫn được, biên bản chênh lệch ghi qua `POST /v1/orders/receipts/{id}/variance-report`. Phiếu cân HUB_IN bị bù SAU KHI phiếu nhận đã duyệt → bản bù phiếu nhận (`corrected`, vẫn `approved`) + bản bù khoản phải trả đơn mua khác (`supersedes_id`, RB-1) — không phải lỗi.

Cảnh báo không chặn của đơn bán (mảng `warnings` + `stock_check`, O-05 proto stockWarning): `orders.stock_shortage` — tồn hub của dạng hàng (mọi cơ sở, `hub/port.Stock`) < khối lượng đơn; `orders.sales.stock_shortage_blocking` = 0 nên lập / xác nhận vẫn được. `stock_check.source = unavailable` khi chưa đọc được hub (không cảnh báo).
### mkg/costing (API nội bộ MKG — `cmd/api-internal`, `contracts/openapi/mkg-internal.yaml`, tag costing)

| HTTP | code | Khi nào |
|---|---|---|
| 404 | `costing.period_not_found` | Không có kỳ giá thành trong tenant của token |
| 404 | `costing.job_not_found` | Không có job đóng kỳ |
| 404 | `costing.entry_not_found` | Không có bút toán giá thành (điều chỉnh) |
| 404 | `costing.allocation_not_found` | Không có kết quả phân bổ (đọc / tính lại) |
| 404 | `costing.lot_not_found` | Lô chưa có bút toán giá thành |
| 404 | `costing.conversion_not_found` | Lệnh gom chưa có quy đổi cuộn → tấn (thiếu số cuộn hoặc phiếu cân HUB_IN / CUSTOMER_IN) |
| 404 | `costing.settlement_not_found` | Không có quyết toán HTX |
| 404 | `costing.param_not_found` | Khóa tham số giá thành không có (`costing.*` — `costing/port.Param*`) |
| 404 | `costing.param_version_not_found` | Không có phiên bản tham số `{seq}` |
| 403 | `self_approval_forbidden` | Duyệt tham số / quyết toán do chính mình đặt / lập, hoặc người đóng kỳ đã lập bút toán điều chỉnh của kỳ (R-56; DB chặn lần hai bằng CHECK / trigger) |
| 409 | `costing.period_not_open` | Bút toán / quyết toán / doanh thu carbon vào kỳ không mở (đang đóng, đã đóng, đã posted — trigger DB); đóng kỳ không ở trạng thái `open`. Kỳ đã đóng KHÔNG mở lại: sai sót ghi bằng bút toán điều chỉnh ở kỳ đang mở |
| 409 | `costing.period_not_ended` | Đóng kỳ trước khi hết tháng (giờ Việt Nam) |
| 409 | `costing.period_not_closed` | Đọc kết quả đóng kỳ của kỳ chưa đóng (port: `ErrPeriodNotClosed`) |
| 409 | `costing.entry_superseded` | Điều chỉnh bút toán đã bị bút toán khác thay — điều chỉnh bút toán hiệu lực |
| 409 | `costing.allocation_superseded` | Tính lại kết quả phân bổ đã bị tính lại — tính lại kết quả hiệu lực |
| 409 | `costing.settlement_exists` | Lệnh gom đã có quyết toán gốc (proto PM-01: một lệnh gom một quyết toán) |
| 409 | `costing.settlement_not_ready` | Duyệt khi chưa có giá (PM-03), còn chờ cân đủ mọi ghe (PM-02), hoặc số tiền ≤ 0 |
| 409 | `costing.settlement_frozen` | Hủy / duyệt lại quyết toán đã duyệt — khoản phải trả chỉ hoàn bằng quyết toán điều chỉnh (bút toán đảo) |
| 409 | `costing.settlement_paid` | Hủy quyết toán đã trả — lập quyết toán điều chỉnh |
| 409 | `costing.settlement_transition` | Thao tác không hợp lệ ở trạng thái quyết toán (nhập giá khi đã có hợp đồng, trả khi chưa duyệt, điều chỉnh khi chưa duyệt…) |
| 409 | `costing.param_pending_exists` | Khóa tham số đang có phiên bản chờ duyệt |
| 409 | `costing.param_not_pending` | Phiên bản tham số đã được quyết định |
| 422 | `costing.carbon_split_invalid` | Tỷ lệ chia carbon đang áp dụng (nông hộ + cơ quan + VVB) không bằng 100 |
| 422 | `validation_failed` | Dữ liệu vào sai (tiền không phải chuỗi ≤ 2 chữ số, khối lượng ≤ 3 chữ số, mã kỳ không phải YYYY-MM, nhóm chi phí không ghi tay được, lý do < 10 ký tự, giá ≤ 0, tham số ngoài miền — vd ẩm độ chỉ `none` tới khi có công thức C-4) |
| 503 | `costing.contracts_unavailable` | Chưa đọc được hợp đồng mua rơm (`orders/port.Contracts` chưa nối hoặc lỗi) — lập quyết toán không đoán giá |
Danh sách G4 (`GET /v1/costing/lots`, `/v1/costing/carbon-revenue`, `/v1/costing/period-close-jobs`): `cursor`, `period_ref`, `period_id` không phải UUID hoặc `status` lạ → 422 `validation_failed`.

### mkg/acctbridge (API nội bộ MKG — `cmd/api-internal`, `contracts/openapi/mkg-internal.yaml`)

| HTTP | code | Khi nào |
|---|---|---|
| 403 | `self_approval_forbidden` | Kế toán trưởng duyệt bút toán do chính mình dựng (bút toán tự dựng khi đóng kỳ có người dựng = người đóng kỳ; dựng lại tay = người yêu cầu), hoặc duyệt / từ chối phiên bản ánh xạ do chính mình đề xuất — R-56; DB chặn lần hai bằng CHECK |
| 404 | `acctbridge.journal_not_found` | Không có bút toán tổng hợp trong tenant của token |
| 404 | `acctbridge.job_not_found` | Không có job dựng / đẩy |
| 404 | `acctbridge.mapping_not_found` | Không có phiên bản ánh xạ tài khoản cần quyết định |
| 404 | `acctbridge.period_unknown` | Yêu cầu dựng lại cho kỳ chưa từng nhận sự kiện `mkg.costing.period.closed` |
| 409 | `acctbridge.journal_not_built` | Duyệt bút toán không ở trạng thái `built` (đã duyệt, đã bị bản dựng lại thay thế…) |
| 409 | `acctbridge.journal_not_retryable` | Đẩy lại bút toán không ở trạng thái `push_failed` (lỗi tạm thời được thử lại tự động theo lịch) |
| 409 | `acctbridge.journal_pushed_immutable` | Duyệt / dựng lại bút toán đã đẩy sang phần mềm kế toán — không bao giờ sửa; điều chỉnh bằng bút toán điều chỉnh của costing ở kỳ sau |
| 409 | `acctbridge.rebuild_no_change` | Dựng lại khi bút toán hiện hành đã dựng theo đúng lần đóng kỳ và phiên bản ánh xạ hiện hành |
| 409 | `acctbridge.mapping_pending` | Đề xuất phiên bản ánh xạ khi đang có phiên bản chờ duyệt |
| 409 | `acctbridge.mapping_decided` | Phiên bản ánh xạ đã được duyệt hoặc từ chối |
| 422 | `validation_failed` | Bảng ánh xạ sai (tài khoản không phải số hiệu, Nợ = Có, trùng nhóm × chiều, `dimension_on` lạ), lý do < 10 ký tự, `effective_from` không phải YYYY-MM-DD, `status` lọc lạ |
| 422 | `acctbridge.format_unsupported` | Tải tệp xuất với `format` khác `csv` / `xml` |

Mã kết quả của job và lần đẩy (cột `failure_code` / `error_code`, không phải lỗi HTTP): `acctbridge.mapping_missing` (chưa có phiên bản ánh xạ được duyệt hiệu lực đến cuối kỳ, hoặc thiếu quy tắc cho một nhóm × chiều), `acctbridge.period_not_closed` (costing trả kỳ chưa đóng / không có), `acctbridge.source_mismatch` (lần đóng kỳ hoặc `result_set_sha256` của costing khác sự kiện), `acctbridge.empty_period` (không có số phát sinh), `acctbridge.journal_pushed_immutable` (sự kiện đóng kỳ mới cho kỳ đã đẩy), `acctbridge.journal_not_pushable` (bút toán bị thay thế trước khi đẩy), `acctbridge.adapter_unavailable` (đích tạm không nhận — hẹn thử lại giãn cách), `acctbridge.adapter_rejected` (đích từ chối — DLQ), `acctbridge.retry_exhausted` (hết `acctbridge.push.retry_max` lần — DLQ).

### pf/waterway

Mạng đường thủy có phiên bản (mục 16; GIS FN-09, US-WATER-01/02/03). Vẽ/sửa, dựng, phát hành ở Admin API (MFA); tra lớp và định tuyến ở Application API.

| HTTP | code | Ý nghĩa |
|---|---|---|
| 422 | `validation_failed` | pf/waterway: thiếu tên tuyến hoặc phân loại → "Vui lòng nhập đầy đủ Tên tuyến và Phân loại."; chiều rộng, độ sâu, tải trọng tối đa (hoặc tĩnh không công trình) ≤ 0 hay sai định dạng số → "Chiều rộng, độ sâu và tải trọng tối đa phải là số lớn hơn 0." (US-WATER-02/03 AC-2); hình học không phải LineString ≥ 2 đỉnh WGS84; bản sửa thiếu `reason` (5–500 ký tự) hoặc `expected_revision`. `length_m` do hệ thống tính, giá trị client gửi bị bỏ qua |
| 404 | `waterway.segment_not_found` | pf/waterway: không có đoạn với `segment_ref` trong tenant |
| 404 | `waterway.structure_not_found` | pf/waterway: không có công trình với `structure_ref` trong tenant |
| 409 | `waterway.revision_conflict` | pf/waterway: `expected_revision` không phải bản hiện hành (đã có người sửa) — tải lại rồi sửa |
| 422 | `waterway.segment_retired` | pf/waterway: gắn công trình đang dùng vào đoạn đã ngừng dùng |
| 422 | `waterway.structure_off_segment` | pf/waterway: công trình cách tuyến quá `waterway.structure_max_offset_m` (mặc định 500 m) |
| 404 | `waterway.build_not_found` | pf/waterway: không có job dựng với id này trong tenant |
| 404 | `waterway.network_version_not_found` | pf/waterway: không có phiên bản với số này; định tuyến/lớp ghim `version` chưa từng phát hành; `GET /v1/waterway/networks/current` khi chưa phát hành phiên bản nào |
| 409 | `waterway.version_not_publishable` | pf/waterway: phát hành phiên bản không ở trạng thái `built` (đã phát hành hoặc đã bị thay) |
| 403 | `self_approval_forbidden` | pf/waterway: người phát hành là người đã yêu cầu dựng phiên bản (R-56) |
| 422 | `waterway.params_invalid` | pf/waterway: tham số dựng từ pf/masterdata không nhất quán (cần snap ≤ nối tự động ≤ báo cáo; lớp phương tiện thiếu kích thước). Job dựng gặp lỗi này chuyển `failed` với `error_code` tương ứng |
| 503 | `waterway.dependency_unavailable` | pf/waterway: chưa nối CSDL hoặc không đọc được tham số/danh mục pf/masterdata |

Định tuyến không tìm được đường thủy (chưa phát hành mạng, điểm ngoài bán kính tiếp cận, không liên thông hoặc không đủ tải trọng) **không** là lỗi: trả `200` với `found = false`, `source = haversine` (Haversine × `waterway.haversine_factor`) và `reason`.

### pf/metrics

Chỉ số có lịch sử và nhật ký lớp GIS (G3-A5; `GET /v1/metrics/*`, `GET /v1/gis/*`).

| HTTP | Mã | Khi nào |
|---|---|---|
| 404 | `metrics.unknown_metric` | pf/metrics: không có định nghĩa chỉ số với `key` (hoặc chưa có phiên bản hiệu lực vào ngày D) |
| 422 | `metrics.not_closed` | pf/metrics: ngày nghiệp vụ chưa kết thúc (trước `Cutoff(D)` = 00:00 giờ VN ngày D+1) — job/backfill không ghi, không chụp |
| 403 | `metrics.out_of_scope` | pf/metrics: `unit` ngoài phạm vi người gọi, hoặc xin phạm vi toàn tenant (`unit` rỗng) khi không có phạm vi TW; tài khoản chưa gắn đơn vị (nhật ký lớp) |
| 422 | `metrics.range_too_large` | pf/metrics: khoảng `from`..`to` quá 400 ngày hoặc `from` > `to` |
| 404 | `metrics.unknown_layer` | pf/metrics: lớp GIS không có (`plot`, `coop_boundary`, `facility`, `season_stage`, `cgh_balance`, `waterway`) |
| 422 | `metrics.future_date` | pf/metrics: phát lại một ngày ở tương lai |
| 422 | `metrics.invalid_layer_change` | pf/metrics: dòng nhật ký lớp thiếu `feature_ref`/`source_event_id`/`source_type`/`event_time`, `op` lạ, hoặc `create` có `before` (chỉ `LayerLog.Append`) |
| 409 | `metrics.definition_edited` | pf/metrics (job/backfill): tệp `defs/<key>.v<n>.yaml` của phiên bản đã dùng bị sửa tại chỗ (băm khác `definition_pin`) — thêm phiên bản mới thay vì sửa |
| 503 | `metrics.dependency_unavailable` | pf/metrics: chưa nối CSDL, nguồn chỉ số của module chủ dữ liệu, pf/party (phạm vi) hoặc pf/geo (hình học) |

Job tổng hợp `r_agg` (W6.4, ADR-0031; chưa có route — mã đi ra qua bộ chạy/gốc lắp ráp, ghi ở `pf_metrics.agg_run.error_code`):

| HTTP | Mã | Khi nào |
|---|---|---|
| 422 | `metrics.agg_job_invalid` | Định nghĩa job sai: id/phiên bản/view không dạng `pf_<module>_pub.v<N>_<tên>`, SQL tham chiếu đối tượng ngoài view đã khai hoặc tự đặt tenant, thiếu chiều/số đo, mục đích ngoài 10–500 ký tự |
| 422 | `metrics.agg_k_below_floor` | k của job hoặc k xin khi chạy nhỏ hơn k sàn (`publicdata.k_min`, tạm 10) |
| 409 | `metrics.agg_version_not_newer` | Đề xuất phiên bản không lớn hơn mọi phiên bản đã đề xuất của job |
| 404 | `metrics.agg_proposal_not_found` | Quyết định cho đề xuất không có trong tenant quản trị |
| 409 | `metrics.agg_already_decided` | Đề xuất đã có quyết định khác (khác người hoặc khác kết quả) |
| 403 | `metrics.agg_job_not_approved` | Chạy job chưa khai, chưa duyệt, bị từ chối, không phải phiên bản duyệt mới nhất, hoặc định nghĩa trong mã khác băm đã duyệt — không đổi sang `r_agg` |
| 403 | `self_approval_forbidden` | Người quyết định trùng người đề xuất job (CHECK `agg_job_four_eyes`, `decision_four_eyes`) |

Nguồn không có dữ liệu cho một phạm vi/ngày (vd vụ chưa có lần cân đối trước cutoff) **không** là lỗi API: job không ghi dòng (`port.ErrNoData`), API trả danh sách rỗng.

### pf/extdata

Proxy khử định danh cho nguồn dữ liệu ngoài — thời tiết, độ mặn, tile (ADR-0007, RB-7; `GET /v1/extdata/*`).

| HTTP | Mã | Khi nào |
|---|---|---|
| 404 | `extdata.unknown_source` | pf/extdata: nguồn chưa bật trong `AG_EXTDATA_SOURCES` (mặc định chặn), hoặc gọi sai loại (nguồn tile gọi `/point`, nguồn điểm gọi `/tiles`) |
| 422 | `extdata.outside_territory` | pf/extdata: điểm hoặc tile ngoài vùng phục vụ (lãnh thổ Việt Nam, khung vĩ độ 6–24, kinh độ 102–118) — proxy không phải proxy mở |
| 422 | `extdata.zoom_too_high` | pf/extdata: zoom tile vượt `max_zoom` của nguồn (problem có thêm `max_zoom`) |
| 502 | `extdata.provider_unavailable` | pf/extdata: nhà cung cấp không phản hồi, trả mã khác 200, thân không phải JSON, quá lớn hoặc loại tile không cho phép. Lỗi không nêu URL (có thể chứa khóa API) |

Tọa độ sai dạng, thiếu `lat`/`lon`, `z/x/y` không phải số trả `validation_failed`.

### pf/apiclient (Public API — `cmd/api-public`, `contracts/openapi/public.yaml`; G5-0 đóng băng, ADR-0022)

| HTTP | Mã | Khi nào |
|---|---|---|
| 401 | `apiclient.unauthenticated` | Khóa API thiếu, sai dạng, sai, đã thu hồi, hết hạn, hoặc khách hàng không `active` — không nói lý do; không ghi sổ sử dụng (chỉ log `key_prefix` + metric) |
| 403 | `apiclient.forbidden` | Thiếu scope, thiếu cấp quyền `dp_<sản phẩm>` đang hiệu lực của bên cấp, hoặc sản phẩm không phục vụ ở môi trường này (dự thảo ở production) — không nói thiếu điều kiện nào |
| 404 | `apiclient.unknown_product` | Không có sản phẩm dữ liệu với tên này |
| 429 | `apiclient.rate_limited` | Vượt giới hạn tần suất mỗi phút của gói (`Retry-After`) |
| 500 | `apiclient.contract_violation` | Phần tử sắp trả có trường ngoài hợp đồng `contracts/dataproduct` — không trả gì, cảnh báo vận hành |
| 403 | `apiclient.self_approval` | Admin API: người duyệt khách hàng / đăng ký sản phẩm / gói hạn mức là người đề xuất (R-56) |
| 409 | `apiclient.too_many_keys` | Admin API: khách hàng đã có tối đa 2 khóa hiệu lực |
| 422 | `apiclient.export_too_large` | Yêu cầu xuất vượt `max_export_rows` của gói. Phát hiện ở worker (số ô chỉ biết khi dựng tệp) → job `failed` với `error_code = apiclient.export_too_large` ở `GET /v1/jobs/{id}` |
| 404 | `apiclient.client_not_found` | Admin API: không có khách hàng API (hoặc thuộc đơn vị vận hành khác — RLS) |
| 404 | `apiclient.key_not_found` | Admin API: không có khóa API của khách hàng này |
| 404 | `apiclient.subscription_not_found` | Admin API: không có đăng ký sản phẩm của khách hàng này |
| 404 | `apiclient.plan_not_found` | Admin API: không có phiên bản gói hạn mức |
| 409 | `apiclient.state` | Admin API: bản ghi không ở trạng thái cho phép (duyệt bản không phải `proposed`, phát hành khóa cho khách hàng chưa `active`, xoay khóa không `active`, đăng ký trùng sản phẩm chưa thu hồi, thao tác trên khách hàng đã thu hồi) |
| 403 | `apiclient.not_operator_tenant` | Admin API: người gọi không thuộc tenant đơn vị vận hành `AG_PUBLIC_OPERATOR_TENANT` (khi biến được đặt) |
| 503 | `apiclient.dependency_unavailable` | Phụ thuộc chưa sẵn sàng: pepper khóa (`AG_APIKEY_PEPPER_V<n>`) khi phát hành/xoay/xác thực, nguồn sản phẩm của module chủ dữ liệu, kho đối tượng của tệp xuất (tích hợp G5: `api-public` cần `AG_S3_*` + khóa chỉ đọc `pf-public-s3` / luồng F29 để phát luồng `GET /v1/jobs/{id}/file`) — không trả dữ liệu |
| 404 | `apiclient.job_not_found` | Public API: không có việc xuất, hoặc việc xuất của khách hàng khác |
| 409 | `apiclient.job_not_ready` | Public API: `GET /v1/jobs/{id}/file` khi job chưa `completed` (hoặc `failed`) |

Mã `error_code` của job `failed` (không phải phản hồi HTTP): `apiclient.export_too_large`, `apiclient.contract_violation` (một ô sai hợp đồng — không dựng tệp), `apiclient.export_not_supported` (sản phẩm không có xuất), `apiclient.unknown_product` (hợp đồng đổi phiên bản sau khi yêu cầu), `apiclient.export_conflict` (đã có tệp khác nội dung dưới cùng khóa đối tượng).

#### Feed và tập dữ liệu dựng sẵn của cổng tích hợp (W5.3 — `GET /v1/feeds/{feed}`, `GET /v1/snapshots/{dataset}/{version}`; ADR-0033 §2, ADR-0035)

| HTTP | Mã | Khi nào |
|---|---|---|
| 404 | `integration.unknown_feed` | Không có hợp đồng feed hợp lệ (`contracts/integration/feeds/`) với tên/`contract_version` này — mặc định từ chối |
| 403 | `integration.contract_not_servable` | Hợp đồng feed chưa `approved` (`proposed`/`draft`/`retired`): production không bao giờ phục vụ; ngoài production cần `AG_GATEWAY_FEED_ALLOW_PROPOSED=1`. Feed lớp `partner` (W5.5) và feed cặp song phương (W5.6) áp cùng quy tắc; mã riêng của chúng ở `party.share_grant_missing` (bảng pf/party) và mục luồng song phương dưới |
| 403 | `integration.contract_not_servable` | **Mục duy nhất của mã này** (một định nghĩa `apiclient/port.ErrContractNotServable`, dùng lại ở `ingest` và App HTX song phương). Hợp đồng tích hợp không phục vụ ở môi trường này. **Feed:** hợp đồng chưa `approved` (`proposed`/`draft`/`retired`) — production không bao giờ phục vụ; ngoài production cần `AG_GATEWAY_FEED_ALLOW_PROPOSED=1`. **Nạp theo lô / kênh tệp:** hợp đồng `retired`, `approved` còn `pending`, hoặc `proposed`/`draft` mà cổng không bật `AG_GATEWAY_INGEST_ALLOW_PROPOSED=1` (cổng không khởi động nếu đặt cờ ở production); trong kết quả từng bản ghi (`results[].problem_code`): hợp đồng bị thu hồi giữa lúc nhận và lúc xử lý — mọi bản ghi của lô bị từ chối. **Song phương:** feed cặp khi không hợp đồng song phương nào phục vụ được; App HTX khi `htx_roll_confirmation` chưa phục vụ |
| 400 | `integration.invalid_cursor` | `cursor` sai dạng hoặc vượt đầu feed |
| 410 | `integration.cursor_expired` | `cursor` trỏ vào phần đã quá hạn giữ 30 ngày — thân có `snapshot` (`href` của phiên bản mới nhất): đồng bộ lại từ ảnh chụp rồi đọc từ đầu phần còn giữ |
| 404 | `integration.snapshot_not_found` | Phiên bản không có hoặc không có ảnh chụp (kho đối tượng chưa cấu hình lúc dựng) |
| 500 | `apiclient.contract_violation` | (feed) Một bản ghi trong trang không khớp hợp đồng tích hợp hoặc trang không khớp phong bì `feed_page.v1` — không trả byte dữ liệu, log `integration.record_rejected` / `integration.envelope_violation` |

Lỗi của job dựng (`cmd/worker -jobs apiclient_feed_build`, log `integration.dataset_build_failed`, không phải phản hồi HTTP): `integration.k_below_floor` (tham số `publicdata.k_min` của đơn vị vận hành nhỏ hơn `k_default` của hợp đồng — không dựng, ADR-0035 §3), `integration.record_rejected` (một bản ghi dựng ra lệch hợp đồng — cả phiên bản không ghi), `apiclient.dependency_unavailable` (chưa nối nguồn ô thô / danh sách đóng góp / tenant đơn vị vận hành).

Public API dùng thêm mã dùng chung: `idempotency_key_required` (400, POST thiếu `Idempotency-Key`), `idempotency_key_reused` (422, cùng khóa khác thân hoặc khác bên cấp), `validation_failed` (422, tham số lọc / `grantor` sai dạng). Mọi lời gọi đã xác thực — kể cả 4xx/5xx sau xác thực — có đúng một dòng sổ `pf_metering.usage_event`; ghi sổ lỗi → `503 metering.unavailable` và không có byte dữ liệu.

Khóa API **không bao giờ** xuất hiện trong lỗi, log, URL, sự kiện (R-14, R-92); chỉ `key_prefix`.

### Cổng tích hợp — nạp theo lô (W5.4, `POST /v1/batches/{contract}`, `GET /v1/batches/{id}`; ADR-0033 §3)

Cổng `cmd/integration-gateway`, module `pf/apiclient` (gói `ingest`), hợp đồng `contracts/integration/ingest/`. Thiếu scope `ingest:<hợp đồng>:write` → `403 apiclient.forbidden` (không nói thiếu điều kiện nào); thiếu `Idempotency-Key` → `400 idempotency_key_required`; cùng khóa khác thân → `422 idempotency_key_reused`; hợp đồng không phục vụ ở môi trường này → `403 integration.contract_not_servable` (mục duy nhất ở bảng Feed phía trên).

| HTTP | Mã | Khi nào |
|---|---|---|
| 404 | `integration.contract_unknown` | Không có hợp đồng nạp hợp lệ với tên của path, hoặc `contract_version` của thân không có (kể cả tên là hợp đồng feed) — mặc định từ chối |
| 403 | `integration.no_owner_port` | Hợp đồng chưa nối port của module chủ ở gốc lắp ráp của cổng — mặc định từ chối |
| 400 | `integration.batch_invalid` | Thân không đúng phong bì `ingest_batch.v1` (khóa lạ, thiếu trường, sai kiểu), `contract` khác path, `batch_ref` ≠ `Idempotency-Key`, `items` rỗng, `contract_version` không phải số nguyên ≥ 1 |
| 413 | `integration.batch_too_large` | Số phần tử vượt `ingest.max_batch` của hợp đồng |
| 429 | `integration.queue_saturated` | Hàng đợi của CHÍNH đối tác đã có `AG_GATEWAY_INGEST_MAX_QUEUED` lô chờ (mặc định 50; RabbitMQ `x-max-length` + `reject-publish`) — kèm `Retry-After` (`AG_GATEWAY_INGEST_RETRY_AFTER`, mặc định 30 giây). Lô không được ghi; đối tác khác không bị ảnh hưởng (R-INT-04) |
| 503 | `integration.queue_unavailable` | Không đọc/phát được hàng đợi (broker đứt). Nếu lô đã ghi sổ, gọi lặp cùng `Idempotency-Key` + cùng thân sẽ phát lại |
| 503 | `apiclient.dependency_unavailable` | Cổng không bật nạp theo lô (production thiếu `AG_AMQP_URL`) |
| 404 | `integration.batch_not_found` | `GET /v1/batches/{id}`: không có lô, hoặc lô của khách hàng/đối tác khác (RLS theo tenant đối tác + `client_id`) |

Mã `problem_code` trong kết quả từng bản ghi (`results[].problem_code`, không phải phản hồi HTTP — lô vẫn `completed`):

| Mã | Khi nào |
|---|---|
| `integration.record_invalid` | Bản ghi không đúng lược đồ hợp đồng (trường ngoài hợp đồng, thiếu bắt buộc, sai kiểu/định dạng) hoặc thiếu trường khóa nghiệp vụ; `detail` chỉ có đường dẫn trường, không có giá trị |
| `integration.entity_key_mismatch` | `items[].entity_key` khác giá trị các trường `entity_key` của bản ghi |
| `integration.business_key_conflict` | Khóa nghiệp vụ (`ingest.business_key`, vd `statement_ref:revision`) đã nhận với nội dung khác — bản bù phải tăng `revision` |
| `integration.no_owner_port` | Mất port chủ giữa lúc nhận và lúc xử lý — mọi bản ghi của lô bị từ chối (hợp đồng bị thu hồi: `integration.contract_not_servable`, mục Feed ở trên) |

Kết cục lô `dead_lettered` (`problem_code` của lô): `integration.owner_unavailable` — port của module chủ lỗi tạm quá `inbox.DeliveryLimit` lần giao; thông điệp ở DLQ riêng của đối tác `pf.apiclient.ingest.<client_id>.dlq` ([runbook](runbooks/integration-batches.md)). Đối tác gửi lại bằng `batch_ref` mới.

### Cổng tích hợp — kênh tệp và môi trường thử (W5.8, `POST /v1/files/{contract}`, `GET /v1/files/{id}[/results]`; R-INT-11, R-INT-08)

Tệp được tách thành lô `ingest_batch.v1` và đi qua CHÍNH đường ống nạp theo lô ở trên: mọi mã của mục "nạp theo lô" (`integration.contract_unknown`, `integration.contract_not_servable`, `integration.no_owner_port`, `integration.queue_saturated`, `integration.queue_unavailable`, kết quả từng bản ghi) áp nguyên cho tệp. Mã riêng của kênh tệp:

| HTTP | Mã | Khi nào |
|---|---|---|
| 403 | `integration.file_channel_not_allowed` | Hợp đồng nạp không có `file` trong `ingest.channels` — mặc định từ chối |
| 415 | `integration.file_format_unsupported` | `Content-Type` không phải `application/x-ndjson` (hoặc `application/ndjson`, `application/jsonl`) / `text/csv`, hoặc `charset` khác UTF-8 |
| 400 | `integration.file_invalid` | Tệp không tách được thành bản ghi (cả tệp bị từ chối, không ghi sổ): không UTF-8, dòng NDJSON trống giữa tệp hoặc không phải JSON object, CSV thiếu/trùng tiêu đề, lệch số cột, ngoặc kép không đóng, tệp không có bản ghi. `detail` có số dòng, không có giá trị |
| 413 | `integration.file_too_large` | Tệp vượt `AG_GATEWAY_INGEST_MAX_FILE_BYTES` (mặc định 8 MiB) hoặc `AG_GATEWAY_INGEST_MAX_FILE_RECORDS` bản ghi (mặc định 10 000) |
| 422 | `validation_failed` | Thiếu/sai `contract_version` (query) hoặc `format` của tệp kết quả không phải `csv`/`ndjson` |
| 404 | `integration.file_not_found` | Không có tệp, hoặc tệp của khách hàng/đối tác khác |
| 409 | `integration.file_results_pending` | `GET /v1/files/{id}/results` khi còn lô `queued` hoặc chưa gửi (`incomplete` — tải lại cùng tệp) — kèm `Retry-After` |

Môi trường thử của đối tác (`AG_PARTNER_SANDBOX=1`): khóa thử `agks_…` trình cho cổng thật, hoặc khóa thật `agk_…` trình cho cổng thử → `401 apiclient.unauthenticated` (log `apiclient.sandbox_key_refused`). Đặt cờ ở production → `api-platform` / `integration-gateway` không khởi động.

### Cổng tích hợp — webhook mỏng, ngắt mạch, đối soát (W5.7; ADR-0033 §4)

Đăng ký ở Admin API (`/v1/api-clients/{id}/webhooks…`, MFA, `api_client_admin`); trạng thái ở `GET /v1/webhooks` (cổng); đối soát `GET /v1/feeds/{feed}/checksums` (cổng). Bí mật webhook **không bao giờ** xuất hiện trong lỗi, log, danh sách — chỉ trong phản hồi đăng ký/xoay, một lần. [Runbook](runbooks/integration-webhooks.md).

| HTTP | Mã | Khi nào |
|---|---|---|
| 422 | `apiclient.webhook_url_rejected` | URL không phải `https`, có userinfo/fragment, cổng khác 443/8443, tên máy nội bộ (`localhost`, `.local`, `.internal`, `.svc`, …) hoặc không phải tên miền đầy đủ, IP literal hoặc **bất kỳ** địa chỉ phân giải nào thuộc dải cấm (loopback, RFC 1918, link-local/metadata `169.254.0.0/16`, CGNAT, ULA, NAT64/6to4, multicast, …), không phân giải được, ngoài `AG_WEBHOOK_ALLOW_HOSTS` — `detail` nêu lý do, không lặp URL |
| 422 | `apiclient.webhook_feed_not_subscribed` | Feed không có hợp đồng tích hợp, hoặc khách hàng chưa có scope `feed:<tên>:read` đã duyệt (bốn mắt) |
| 409 | `apiclient.too_many_webhooks` | Khách hàng đã có 5 webhook `active` (đăng ký mới hoặc bật lại) |
| 404 | `apiclient.webhook_not_found` | Không có webhook này của khách hàng (hoặc của đơn vị vận hành khác — RLS) |
| 409 | `apiclient.state` | Xoay bí mật / tắt webhook không `active`; bật webhook không `disabled`; đăng ký cho khách hàng chưa `active` |
| 503 | `apiclient.dependency_unavailable` | Đăng ký / xoay bí mật khi api-platform chưa có khóa chủ `AG_WEBHOOK_KEY_V<n>` |
| 422 | `validation_failed` | `feeds` rỗng/quá 20/sai tên, `failure_threshold` ngoài 1–100, `reason` (tắt, đóng mạch) thiếu hoặc ngoài 10–500 ký tự; `GET …/checksums`: `from_version`, `limit` (1–100), `from`/`to` sai dạng, `from` > `to` hoặc quá 31 ngày |
| 403 | `apiclient.forbidden` | `GET /v1/feeds/{hợp đồng song phương}/checksums` thiếu scope `ingest:<hợp đồng>:write` và `feed:<hợp đồng>:read`; feed tập dữ liệu: như `GET /v1/feeds/{feed}` |

Lớp lỗi của một lần giao (`error_class` ở sổ `webhook_delivery`, `breaker.last_error`, metric — không phải phản hồi HTTP): `http_status` (đầu nhận trả 4xx/5xx), `redirect` (3xx — không theo chuyển hướng), `timeout`, `dns`, `tls`, `connect`, `blocked_address` (địa chỉ THẬT lúc kết nối thuộc dải cấm — DNS rebinding), `url_rejected` (URL đã lưu không còn qua chính sách). Mọi lớp tính vào N lỗi liên tiếp của ngắt mạch.

### Cổng tích hợp và pf/cooperative — luồng song phương MKG ↔ HTX (W5.6; ADR-0034, Đề xuất — bật production chờ C-12)

Sổ song phương `pf_coop.bilateral_record` / `bilateral_pair_event` (`pf/cooperative`, pf 000135). Cổng: nạp theo lô `collection_schedule`, `roll_count_statement` (bên a), feed của cặp `GET /v1/feeds/bilateral?pair=<htx_ref>`, tổng kiểm `GET /v1/feeds/{hợp đồng}/checksums?pair=`. App HTX: `/v1/bilateral/*` (Application API, chỉ bật với `AG_BILATERAL_ALLOW_PROPOSED=1` ngoài production). Hợp đồng song phương không phục vụ → `403 integration.contract_not_servable` (mục duy nhất ở bảng Feed phía trên). [Runbook](runbooks/integration-batches.md#8-luồng-song-phương-w56-adr-0034).

| HTTP | Mã | Khi nào |
|---|---|---|
| 403 | `integration.pair_missing` | Không có cặp song phương ĐANG HIỆU LỰC giữa tenant bên gọi và HTX (`pair`): chưa lập / đã chấm dứt / HTX của tenant khác. Feed cặp, tổng kiểm với `pair` lạ, App HTX đọc cặp không phải của mình, HTX xác nhận khi cặp đã chấm dứt. Trong kết quả lô (`results[].problem_code`): bản ghi bên a gửi tới HTX chưa có cặp với tenant gửi |
| 403 | `apiclient.forbidden` | Feed cặp: khách hàng không có scope `ingest:<tên>:write` hoặc `feed:<tên>:read` của hợp đồng song phương nào |
| 403 | `integration.no_owner_port` | `POST /v1/batches/htx_roll_confirmation` — bên b không ghi qua cổng (chờ gắn khách hàng API ↔ Nút HTX, W7.2) |
| 503 | `integration.bilateral_unavailable` | Cổng / worker chưa nối sổ song phương (`Ports.Bilateral`) |
| 403 | `integration.bilateral_wrong_side` | (port) ghi hợp đồng của bên kia của cặp |
| 422 | `integration.record_invalid` | App HTX: bản ghi xác nhận không đúng `htx_roll_confirmation.v1`, `htx_ref` không phải HTX của người gọi |
| 409 | `integration.business_key_conflict` | Cùng khóa nghiệp vụ trong cặp đã ghi với nội dung khác (lô: `results[].problem_code`; App HTX: `confirmation_ref` trùng khác nội dung) |
| 403 | `cooperative.bilateral_not_htx` | App HTX: người gọi thiếu vai `coop_manager` hoặc đơn vị công tác (`org_ref`) không phải Nút HTX có hồ sơ ở `pf_coop.cooperative` |
| 409 | `cooperative.bilateral_pair_state` | Lập cặp đang hiệu lực, hoặc hai thao tác cặp đồng thời |
| 422 | `cooperative.bilateral_statement_unknown` | Xác nhận trỏ bảng kê (`statement_ref`, `statement_revision`) không có trong cặp của HTX |
| 422 | `cooperative.bilateral_rolls_mismatch` | `mkg_rolls` khác số cuộn của revision bảng kê được phản hồi |
| 422 | `validation_failed` | `pair` thiếu/không phải UUID; lý do chấm dứt ngoài 10–500 ký tự; phản đối thiếu `htx_rolls`/`reason`; `counterparty_tenant_id` trùng tenant HTX |

Phía MKG (`mkg/fieldops`, job `fieldops_bilateral`, cột `mkg_fieldops.bilateral_send.problem_code` — không phải phản hồi HTTP): mã của cổng ở trên, cộng `fieldops.bilateral_unmappable` (bản ghi van không chiếu được sang hợp đồng song phương — bỏ qua), `fieldops.bilateral_duplicate` (khóa nghiệp vụ đã có trong hàng gửi), `fieldops.bilateral_batch_refused` (cổng từ chối cả lô 4xx — đưa về pending), `integration.dead_lettered` (lô vào DLQ — gửi lại lô mới). Log `fieldops.bilateral_checksum_mismatch` khi tổng kiểm ngày lệch.

### pf/metering (sổ đo lường sử dụng, điểm kiểm soát xuất dữ liệu, bảng kê — G5-0 đóng băng, ADR-0023, ADR-0024)

| HTTP | Mã | Khi nào |
|---|---|---|
| 503 | `metering.unavailable` | Public API: không ghi được sổ sử dụng — **không trả dữ liệu** (đóng khi lỗi) |
| 429 | `metering.quota_exceeded` | Vượt hạn mức đơn vị ngày/tháng của gói (`Retry-After` tới đầu cửa sổ kế tiếp); dòng sổ vẫn ghi với `units = 0` |
| 429 | `metering.egress_quota_exceeded` | Điểm kiểm soát xuất (`AG_EGRESS_MODE=enforce`) từ chối: vượt hạn mức kênh `metering.egress.<kênh>.daily_records_quota`. Trả ở: `POST /v1/reports/exports`, `GET /v1/reports/exports/{id}/download` (kênh `report_export`, SAU hạn mức người/ngày `reports.export_quota_exceeded`; lối lịch bỏ mốc, không lỗi job); `POST /v1/mrv/exports`, `GET /v1/mrv/exports/{id}/package` (kênh `mrv_package`, không tạo job / không cấp URL); `/v1/partner/*` (kênh `partner_share`, không ghi sổ đọc, không trả dữ liệu). Kênh `valve` (consumer `pf.geo.hub_valve`, `pf.cropcycle.htx_collection_valve`, `pf.mrv.collection_evidence`): lỗi consumer, không ghi, giao lại → DLQ |
| 503 | `metering.egress_unavailable` | Điểm kiểm soát xuất lỗi ở chế độ `enforce` — không xuất (ở `observe` chỉ log `event=egress outcome=checkpoint_error` + metric, thao tác tiếp tục). Cùng các lối như `metering.egress_quota_exceeded` |
| 403 | `metering.self_approval` | Người duyệt bảng kê là người yêu cầu lập (R-56) |
| 409 | `metering.statement_frozen` | Bảng kê đã duyệt — lập bảng kê bù (`supersedes_id`) |
| 409 | `metering.period_not_ended` | Yêu cầu lập bảng kê cho kỳ chưa kết thúc (giờ Việt Nam) |
| 429 | `metering.egress_quota_exceeded` (Public API) | Ở `Ledger.Record` checkpoint kênh `public_api` luôn `enforce`: vượt hạn mức kênh của **chủ dữ liệu** → dòng sổ sử dụng `status = 429`, `units = 0`, không phục vụ dữ liệu |
| 409 | `metering.statement_frozen` (bảng kê bù) | Bảng kê cần thay đã bị thay bởi bảng kê khác (`superseded_by`) — bù cho bảng kê hiện hành; duyệt bảng kê đã bị thay cũng trả mã này |
| 404 | `metering.not_found` | Admin API: không có bảng kê / yêu cầu lập bảng kê (hoặc thuộc tenant khác — RLS); bảng kê bù trỏ tới bảng kê không cùng khách hàng/kỳ |
| 503 | `metering.dependency_unavailable` | Module chưa nối pool `metering_app` |

### pf/workflow (`cap/workflow` — duyệt bốn mắt dùng chung, W6.1)

Chưa có route HTTP riêng: mã dưới đây đi ra qua route của module gọi port (`pf/masterdata` duyệt tham số, `pf/party` cấp quyền chia sẻ). Hai module đó kiểm trạng thái và bốn mắt TRƯỚC khi gọi workflow, nên luồng hiện có vẫn trả mã cũ (`masterdata.param_invalid_transition`, `party.share_grant_state`, `self_approval_forbidden`); mã của workflow chỉ lộ ra khi dữ liệu hai sổ lệch nhau.

| HTTP | Mã | Khi nào |
|---|---|---|
| 403 | `self_approval_forbidden` | Người quyết định trùng người lập hoặc người được hưởng của yêu cầu (R-56) — kiểm ở app/ và bằng CHECK `decision_four_eyes` (pf 000118) |
| 404 | `workflow.request_not_found` | Port `Requests.Status`: đối tượng chưa có yêu cầu duyệt trong tenant |
| 409 | `workflow.already_decided` | Yêu cầu đã có quyết định khác (khác người quyết định hoặc khác kết quả); hai quyết định song song cùng yêu cầu |
| 409 | `workflow.request_mismatch` | Đối tượng đã có yêu cầu duyệt với người lập hoặc người được hưởng khác dữ liệu bên gọi khai |

### pf/forms (`cap/forms` — biểu theo kỳ, chốt kỳ kèm ảnh chụp đóng băng, W6.2)

Route `/v1/forms/*` (Application API). Route v1 cũ của KN (`/v1/extension/report-*`) giữ mã `extension.*`; phần ghi song song sang `pf_forms` chỉ lộ mã dưới đây khi lỗi lắp ráp/dữ liệu (thao tác cũ hỏng theo, R-21).

| HTTP | Mã | Khi nào |
|---|---|---|
| 403 | `forbidden` | Vai không thuộc cấu hình bên dùng; sai cấp (phát hành/rà soát/chốt/nộp); đơn vị ngoài phạm vi; chốt/mở lại không phải Nút phát hành; định nghĩa biểu không có vai `define_by` |
| 403 | `self_approval_forbidden` | Người rà soát trùng người nộp — kiểm ở app/, ở `cap/workflow` (CHECK `decision_four_eyes`) và CHECK `review_four_eyes` (pf 000121) |
| 404 | `forms.profile_not_found` | Tham số `profile` không có trong cấu hình của gốc lắp ráp |
| 404 | `forms.template_not_found` | Phiên bản biểu không có, hoặc thuộc bên dùng khác |
| 404 | `forms.period_not_found` | Kỳ không có trong tenant hoặc người gọi không thấy (ngoài phạm vi) |
| 404 | `forms.submission_not_found` | Phiên bản bài nộp không có hoặc ngoài phạm vi |
| 404 | `forms.snapshot_not_found` | Ảnh chụp không có hoặc người gọi không thấy kỳ |
| 409 | `forms.fixture_template` | Phát hành kỳ trên biểu mẫu thử cho bên dùng không cho phép (KN — chờ 14 biểu thật, Q-01) |
| 409 | `forms.period_closed` | Nộp/rà soát khi kỳ đã chốt; chốt kỳ đã chốt; DB từ chối bài nộp vào kỳ không mở (SQLSTATE AGF02) |
| 409 | `forms.period_not_closed` | Mở lại kỳ đang mở |
| 409 | `forms.submission_accepted` | Nộp lại khi bản cuối đã được chấp nhận và kỳ chưa mở lại sau đó |
| 409 | `forms.submission_superseded` | Rà soát phiên bản không còn là bản cuối |
| 409 | `forms.already_reviewed` | Phiên bản đã được rà soát |
| 409 | `forms.pending_review` | Chốt khi còn bài chờ rà soát và bên dùng bật `require_reviewed_before_close` |
| 409 | `forms.period_cancelled` | W11.05: nộp, rà soát, chốt, mở lại hoặc hủy lại kỳ đã hủy (`POST /v1/forms/periods/{id}/cancel`); kỳ đã hủy là trạng thái cuối |
| 409 | `forms.submission_limit` | W11.05: đơn vị đã gửi đủ `max_submissions` lần của kỳ (KHTC: 3, Q-081) — nộp thêm, hoặc trả lại phiên bản cuối cho phép; DB từ chối phiên bản vượt giới hạn (SQLSTATE AGF03, `trg_submission_limit`, pf 000140) |
| 409 | `forms.submission_conflict` | W11.42 khóa lạc quan (CNTS III.3.0 "Hai người cùng sửa"): `base_version` gửi kèm khác phiên bản bài nộp hiện tại của đơn vị — "Đã có người cập nhật lúc …", tải bản mới rồi sửa lại, không ghi đè; DB kiểm lại `base_version = seq − 1` (SQLSTATE AGF04, `trg_bind_meta`, pf 000149). Đồng bộ ngoại tuyến trả `rejected` với mã này |
| 422 | `forms.late_reason_required` | W11.42: profile `require_late_reason` (kn_cnts) — gửi sau hạn nộp của kỳ phải có `explanation` (H09 lý do trễ). D8: "sau hạn" = giờ máy chủ nhận bài, kể cả bản offline có `captured_at` trước hạn |
| 422 | `forms.facility_invalid` | W11.42: đơn vị lá cơ sở giết mổ (BM-01) không phải `facility_ref` đang dùng của danh mục CNTS tại ngày đầu kỳ, hoặc `unit_parents` khác xã của cơ sở |
| 409 | `conflict` | Trạng thái kỳ đổi giữa chừng (máy trạng thái ở DB, SQLSTATE AGF01); ghi song song vào mã kỳ native |
| 422 | `forms.template_invalid` | Định nghĩa biểu sai (mã, tiêu đề, trường: khóa, kiểu `text`/`integer`/`decimal`/`date`/`choice`, lựa chọn) — `field` chỉ chỗ sai |
| 422 | `forms.values_invalid` | Số liệu không khớp biểu: khóa lạ, thiếu trường bắt buộc, sai kiểu (thập phân là chuỗi, tối đa 6 chữ số lẻ) |
| 422 | `forms.unit_not_in_period` | Đơn vị không thuộc kỳ, hoặc ngoài phạm vi mở lại của kỳ mở lại một phần |
| 422 | `validation_failed` | Thiếu nhãn/hạn nộp/đơn vị khi phát hành; trả lại không ghi chú; lý do mở lại/hủy ngoài 10–500 ký tự; W11.05: `unit_kind` ngoài cấu hình bên dùng, `unit_parents` thiếu/thừa (bắt buộc với `facility`/`household`), mã phòng ban sai dạng, `max_submissions` ngoài 0–20, khóa kỳ (`period.*`) sai; `captured_at` không phải RFC 3339 |

Bản offline (`captured_at`) nộp vào kỳ đã chốt với đơn vị KHÔNG lỗi: trả `202` với `status = awaiting_reopen` (Chờ mở kỳ, sổ `pf_forms.held_submission`). Phiên chọn phòng ban không thuộc `departments` của bên dùng (vd `kn_cnts` chỉ Phòng CNTS) → `forbidden`.

### pf/evidence (`cap/evidence` — tệp minh chứng, R-DB-07, W6.5)

Đi ra qua route `/v1/files` của `pf/sync`. Mã tệp chuyển từ `pf/sync` giữ tiền tố `sync.*` (bảng pf/sync ở trên); mã dưới đây là mới.

| HTTP | Mã | Khi nào |
|---|---|---|
| 422 | `evidence.subject_unresolved` | `POST /v1/files` có bộ ba `subject_module`/`subject_type`/`subject_id` mà module chủ không phân giải được: module chưa nối `Resolver`, thực thể không có (hoặc ngoài tenant), loại không cho tham chiếu |
| 403 | `evidence.subject_forbidden` | `GET /v1/files/{ref}[/content]`: tệp có chủ thể mà người gọi không thấy (mã xã của chủ thể ngoài phạm vi, không qua cấp phép chia sẻ) hoặc chủ thể không còn phân giải được. Quyết định vẫn ghi sổ `pf_files.access_log` |

### pf/hrm (`dom/hrm` — danh mục nhân sự Phòng HCTH, W11.21, ADR-0050)

Route `/v1/hrm/*` (Application API). Lỗi chung: `unauthenticated` (401), `forbidden` (403 — không phải Admin hoặc Cấp Tỉnh của Phòng Hành chính – Tổng hợp; ghi mà không phải Admin; ngữ cảnh chỉ xem), `validation_failed` (422 — mã sai dạng, tên rỗng, thuộc tính không thuộc loại, hệ số không tăng dần hoặc quá 2 chữ số thập phân, tham số sai, `at`/`valid_from` không phải ngày), `conflict` (409 — ghi đồng thời trùng khóa), `module_not_enabled` (403 — module tắt cho tenant).

| HTTP | Mã | Khi nào |
|---|---|---|
| 404 | `hrm.kind_unknown` | Loại danh mục ở đường dẫn không thuộc danh sách FN-19 |
| 404 | `hrm.item_not_found` | Sửa/xem lịch sử mục (hoặc bảng hệ số của ngạch) chưa có |
| 409 | `hrm.item_exists` | Thêm mục có mã (đã chuẩn hóa) đã có trong danh mục, kể cả mục đã ngừng sử dụng (FN-19: trùng mã → chặn) |
| 422 | `hrm.item_reference` | Tham chiếu tới mục không có hoặc đã ngừng: nhóm chuyên ngành → trình độ, chuyên ngành → nhóm của đúng trình độ, bảng hệ số → ngạch, tham số → mã kỷ luật/khen thưởng |
| 404 | `hrm.rule_unknown` | Khóa tham số không phải `promotion` hoặc `achievement_conversion` |
| 403 | `hrm.records_disabled` | W11.22: hồ sơ nhân sự chưa bật cho dữ liệu thật — cờ `AG_HRM_RECORDS` vắng ở production (Q-005) hoặc `"0"`; danh mục không bị ảnh hưởng. `GET /v1/hrm/access` không lỗi mà trả `enabled=false` |
| 404 | `hrm.staff_not_found` | W11.22: không có hồ sơ, hoặc hồ sơ ngoài phạm vi xem của người gọi (không lộ sự tồn tại) |
| 404 | `hrm.event_not_found` | W11.22: sửa/hủy một dòng quá trình không có, đã bị thay/hủy, hoặc thuộc hồ sơ khác |
| 409 | `hrm.duplicate_person` | W11.22: SĐT đã thuộc một chủ thể khác ở kho định danh (quy tắc V.2.0 mục 4: trùng SĐT → chặn) |
| 422 | `hrm.step_out_of_range` | W11.22: bậc vượt số bậc của ngạch tại ngày hiệu lực, ngạch chưa có bảng hệ số, hoặc nâng bậc khi chưa có ngạch hiệu lực |
| 422 | `hrm.not_applicable` | W11.22: thẻ Thống kê BC Sở (TK-01..06) với cán bộ khuyến nông cấp xã |
| 422 | `hrm.permission_locked` | W11.22: sửa dòng ma trận của nhóm Admin (FN-20: chặn gỡ quyền Admin) |

W11.22 lỗi chung thêm: `forbidden` (403 — ma trận FN-20 không cho nhóm quyền cần, ngoài phạm vi sửa, ngữ cảnh chỉ xem ghi, thẻ TK cấp cho nhóm khác HCTH), `validation_failed` (422 — họ tên chứa ghi chú/số, ngày sinh sau hôm nay, thiếu đơn vị/chức vụ khi tạo, chức vụ lãnh đạo thiếu ngày bổ nhiệm, cán bộ xã thiếu xã/đơn vị quản lý, đơn vị nội bộ không có/đã ngừng, ngày nghỉ việc trước ngày vào làm hoặc thiếu lý do, sửa/hủy dòng quá trình thiếu lý do 10–500 ký tự, xuất quá 5.000 hồ sơ). Lỗi của kho định danh đi thẳng qua: `mfa_required` (đọc thẻ TK hoặc định danh đầy đủ khi kho bật MFA), `vault.quota_exceeded`, `vault.unavailable`, `vault.profiles_unsupported`.

### pf/price (`cap/price` — khung giá, W11.71, ADR-0049)

Route `/v1/price/*` (Application API). Lỗi chung: `unauthenticated` (401), `forbidden` (403 — vai không thuộc cấu hình giá, ghi danh mục/xã báo giá/phân công mà không có vai quản trị, hoặc cấu hình lịch/ngưỡng/mặt hàng mà không là Quản trị nghiệp vụ báo giá — W11.72), `node_scope_required` (403 — Cấp Xã không có Nút), `validation_failed` (422 — `at` không phải ngày), `conflict` (409 — ghi danh mục đồng thời trùng khóa), `module_not_enabled` (403 — module tắt cho tenant).

| HTTP | Mã | Khi nào |
|---|---|---|
| 404 | `price.profile_not_found` | Tham số `profile` không có trong cấu hình của gốc lắp ráp (KN = `kn`) |
| 422 | `price.respond_before_lock` | W11.74 `POST /v1/price/calendar/schedule`: hạn phản hồi xác minh không sau giờ khóa (FN-AD-04.04 AC-05) |
| 422 | `price.remind_order` | W11.74: giờ nhắc lần 1 không trước lần 2, hoặc lần 2 không trước giờ khóa (FN-AD-04.05 AC-01) |
| 422 | `price.template_var` | W11.74: nội dung mẫu nhắc có biến ngoài `{ngày}`, `{xã}`, `{giờ khóa}` — chi tiết nêu biến lỗi |
| 422 | `price.valid_from` | W11.74: ngày áp dụng lịch trong quá khứ, hoặc hôm nay là ngày báo giá (chỉ áp dụng từ ngày mai); thêm/xóa ngoại lệ cho hôm nay hoặc ngày đã qua. W11.72: ngày hiệu lực của thay đổi xã báo giá/phân công đã qua |
| 422 | `price.exception_mismatch` | W11.74: ngày nghỉ rơi vào ngày vốn không báo giá, hoặc ngày bổ sung rơi vào ngày vốn đã báo giá |
| 409 | `price.exception_exists` | W11.74: ngày đã có ngoại lệ đang hiệu lực — xóa ngoại lệ cũ trước |
| 404 | `price.exception_not_found` | W11.74: xóa ngoại lệ của ngày không có ngoại lệ |
| 422 | `price.default_threshold` | W11.74: xóa ngưỡng mặc định (FN-AD-04.06 AC-04) |
| 404 | `price.threshold_not_found` | W11.74: xóa ngưỡng nhóm/mặt hàng chưa có hoặc đã xóa |
| 404 | `price.item_not_found` | W11.73: mã mặt hàng không có (sửa, ngưng, đổi thứ tự, gán xã, "thay thế cho", bộ theo vụ, ngưỡng theo mặt hàng `POST /v1/price/thresholds` scope `item`) |
| 409 | `price.item_duplicate` | W11.73: trùng tên + giống/phẩm cấp + quy cách trong cùng nhóm hàng (không phân biệt hoa thường, khoảng trắng thừa) với mặt hàng đang hoặc sắp hiệu lực |
| 409 | `price.item_locked` | W11.73: mặt hàng đã có giá — không sửa giống/phẩm cấp, đơn vị tính, quy cách, nhóm hàng, loại (BR-04); dùng "thay thế cho" |
| 409 | `price.item_retired` | W11.73: mặt hàng đã ngưng tại ngày hiệu lực của thao tác (sửa, ngưng lại, đổi thứ tự, gán xã) |
| 422 | `price.item_date_invalid` | W11.73: ngày hiệu lực trong quá khứ, là hôm nay khi đã có phiếu gửi, trước ngày hiệu lực của mặt hàng, hoặc hiệu lực đến trước hiệu lực từ |
| 422 | `price.item_basic_not_assignable` | W11.73: gán/bỏ gán riêng từng xã cho mặt hàng Cơ bản (BR-03 — Cơ bản áp dụng mọi xã) |
| 404 | `price.group_not_found` | W11.73: sửa/xóa nhóm hàng không có hoặc đã xóa |
| 409 | `price.group_not_empty` | W11.73: xóa nhóm hàng còn mặt hàng đang hoặc sắp hiệu lực |
| 404 | `price.proposal_not_found` | W11.73: đề xuất mặt hàng không có |
| 409 | `price.proposal_decided` | W11.73: duyệt/từ chối đề xuất đã xử lý |
| 404 | `price.item_set_not_found` | W11.73: sửa bộ mặt hàng theo vụ không có |
| 409 | `price.item_set_exists` | W11.73: tạo bộ mặt hàng trùng mã đã có |
| 404 | `price.point_not_found` | W11.72: mã xã báo giá không có — sửa/ngưng/phân công xã; W11.73 gán mặt hàng, "Thêm mặt hàng" có xã áp dụng, đề xuất (Cấp Tỉnh), danh sách mặt hàng của xã (`point_code` nay phải là xã báo giá có thật) |
| 422 | `price.point_inactive` | W11.72: xã báo giá chưa hoạt động hoặc đã ngưng tại ngày hiệu lực của thao tác (gán mặt hàng, phân công, sửa xã) |
| 422 | `price.admin_unit_invalid` | W11.72: mã ĐVHC không phải xã hoặc không có hiệu lực tại ngày hiệu lực (ADR-0032 — "ĐVHC hết hiệu lực không chọn được") |
| 409 | `price.admin_unit_taken` | W11.72: mã ĐVHC đã gắn với xã báo giá khác đang hoặc sắp hoạt động (FN-AD-04.02 AC-02) |
| 422 | `price.region_not_found` | W11.72: nhóm vùng không có hiệu lực tại ngày hiệu lực (thêm/sửa xã, sửa/ngưng nhóm vùng) |
| 409 | `price.region_in_use` | W11.72: ngưng nhóm vùng còn xã báo giá đang hoặc sắp hoạt động |
| 422 | `price.officer_invalid` | W11.72: người được phân công không phải cán bộ đúng cấp (Cấp Xã cho vai `xa`, Cấp Tỉnh cho vai `tinh`) của phòng ban báo giá (danh bạ pf/accounts) |
| 403 | `price.point_not_assigned` | W11.72: Cấp Xã đề xuất mặt hàng cho xã báo giá mình không phụ trách chính hôm nay; W11.75: Cấp Xã xem / nhập phiếu, phản hồi xác minh của xã mình không phụ trách chính tại ngày báo giá |
| 404 | `price.ticket_not_found` | W11.75: mã phiếu báo giá không có (chi tiết, nhật ký, hiệu chỉnh, sửa ngày, xóa, in) |
| 409 | `price.ticket_stale` | W11.75: phiếu đã được người khác cập nhật sau khi đọc (`version` khác phiên bản hiện hành — một phiếu một người sửa, BR-06 FN-TI-02.04) |
| 409 | `price.ticket_locked` | W11.75: Cấp Xã lưu / gửi phiếu khi đã qua giờ khóa của ngày báo giá (kiểm theo đồng hồ máy chủ, đúng giờ khóa — AC-04 FN-XA-03.01) |
| 422 | `price.not_quote_day` | W11.75: ngày không phải ngày báo giá theo lịch, hoặc Cấp Xã nhập cho ngày khác hôm nay; sửa ngày / nhập thay sang ngày không phải ngày báo giá |
| 422 | `price.ticket_incomplete` | W11.75: gửi phiếu còn mặt hàng chưa có giá / "Không có hàng", hoặc dòng bất thường chưa có ghi chú biến động (BR-03, BR-04 FN-XA-03.01); lưu nháp được |
| 422 | `price.price_invalid` | W11.75: giá không phải số dương, thấp nhất > cao nhất, quá 2 số lẻ, thiếu một trong hai giá, "Không có hàng" kèm giá, mặt hàng không thuộc danh sách của xã (nhập, hiệu chỉnh, giá đề xuất của Xã) |
| 409 | `price.ticket_not_locked` | W11.75: Cấp Tỉnh nhập thay / hiệu chỉnh / sửa ngày / xóa / chốt cảnh báo khi chưa qua giờ khóa của ngày |
| 409 | `price.ticket_exists` | W11.75: nhập thay đè phiếu đã gửi (BR-01 FN-TI-02.09), sửa ngày sang ngày xã đã có phiếu (AC-04 FN-TI-02.04), Xã ghi đè phiếu nhập thay |
| 409 | `price.board_approved` | W11.75: bảng giá của ngày đã duyệt / đang duyệt (W11.76) — mở duyệt trước khi sửa, nhập thay, xác minh |
| 403 | `price.board_steward_required` | W11.76 (D11 — CEO quyết): cán bộ Cấp Tỉnh không có cờ Quản trị nghiệp vụ báo giá (`qtnv_bao_gia`, `Profile.StewardDuty`) khóa / hủy khóa / duyệt / mở duyệt / hủy mở duyệt bảng giá |
| 409 | `price.board_busy` | W11.76: bảng giá của ngày đang được cán bộ khác duyệt (khóa "Đang duyệt" còn hạn) — chi tiết "Đang duyệt bởi …" (FN-TI-02.05 AC-03, FN-TI-02.06) |
| 409 | `price.board_state` | W11.76: trạng thái bảng giá không cho phép thao tác (vd duyệt bảng giá đã duyệt, mở duyệt bảng giá chưa duyệt, hủy khóa không phải Đang duyệt) |
| 409 | `price.board_stale` | W11.76: `seq` gửi lên khác phiên bản sổ bảng giá hiện hành — tải lại rồi thao tác |
| 409 | `price.board_not_locked` | W11.76: chưa qua giờ khóa nhập của ngày báo giá — chưa duyệt được |
| 409 | `price.board_open_alerts` | W11.76: còn cảnh báo biến động chưa xử lý (BR-03 FN-TI-02.03, AC-01 FN-TI-02.05) — chi tiết số cảnh báo |
| 422 | `price.board_empty` | W11.76: ngày không có dòng giá nào để công bố — không duyệt được |
| 422 | `price.reopen_expired` | W11.76: ngày báo giá quá giới hạn mở duyệt (mặc định 30 ngày — BR-06 FN-TI-02.06, Q-086 tạm) |
| 409 | `price.board_changed` | W11.76: "Hủy mở duyệt" khi số liệu ngày đã sửa sau lúc mở duyệt — duyệt lại thay vì hủy |
| 404 | `price.alert_not_found` | W11.75: không có cảnh báo cho phiếu + mặt hàng |
| 409 | `price.alert_state` | W11.75: trạng thái cảnh báo không cho phép thao tác (yêu cầu xác minh khi quá hạn / đã xử lý; phản hồi khi không ở "Đã yêu cầu xác minh"; giữ nguyên / loại khi chưa khóa hoặc đã xử lý; mở lại khi bảng giá không đang mở duyệt) |
| 409 | `price.respond_overdue` | W11.75: Xã phản hồi sau hạn phản hồi (AC-02 FN-XA-03.05) |
| 422 | `price.reason_required` | W11.75: thiếu lý do nộp muộn / hiệu chỉnh / sửa ngày / xóa phiếu, nội dung yêu cầu xác minh, giải trình của Xã, ghi chú giữ nguyên / lý do loại |
| 403 | `price.point_not_handled` | W11.75: cán bộ Cấp Tỉnh thao tác trên xã không được phân công cho mình (xã đã phân công cho cán bộ khác) |
| 503 | `price.pdf_unavailable` | W11.75: "Tải PDF" phiếu khi gốc lắp ráp chưa nối bộ dựng PDF (pf/reports) — dùng Excel hoặc in từ trình duyệt |
