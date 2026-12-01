### pf/cooperative (neo HTX theo mã số thuế — D2, ADR-0052)

| HTTP | code | Khi nào |
|---|---|---|
| 404 | `cooperative.htx_anchor_not_found` | Không có neo HTX này (hoặc tenant khác) |
| 422 | `cooperative.htx_anchor_mst_malformed` | Mã số thuế sau chuẩn hóa (bỏ khoảng trắng, gạch) không là 10 chữ số hoặc 10 + 3 chữ số chi nhánh 001–999 |
| 409 | `cooperative.htx_anchor_mst_taken` | MST đã có neo (KN và MKG cùng lập) hoặc đã gắn hồ sơ HTX khác — `existing_anchor_id`, `existing_created_by` hoặc `existing_org_ref` chỉ bản đã có; không gộp ngầm |
| 422 | `cooperative.htx_anchor_org_not_cooperative` | Nút (org_ref / target_org_ref) không phải HTX có hồ sơ |
| 409 | `cooperative.htx_anchor_org_anchored` | Nút HTX đã thuộc một neo khác (`existing_anchor_id`) |
| 422 | `cooperative.htx_anchor_mst_profile_mismatch` | MST khác mã số thuế trong hồ sơ HTX của Nút (`profile_tax_code`) |
| 409 | `cooperative.htx_anchor_mst_present` | Gắn MST cho neo đã có MST khác |
| 422 | `cooperative.htx_anchor_mst_required` | Nhận quyền neo mã tạm — gắn MST trước |
| 422 | `cooperative.htx_anchor_mst_mismatch` | `verified_mst` khác MST của neo |
| 409 | `cooperative.htx_anchor_already_claimed` | Neo đã được nhận quyền bởi tài khoản / Nút khác (một lần nhận quyền mỗi neo) |
| 409 | `cooperative.htx_anchor_claim_conflict` | Nút HTX đích đã có dữ liệu / thuộc neo khác / MST hồ sơ khác — `conflict_report` (cùng dạng báo cáo chạy thử) |
| 422 | `cooperative.htx_anchor_created_by` | `created_by` không phải `kn` hoặc `mkg` |

| 503 | `cooperative.registrar_unavailable` | Tạo Neo với HTX mới nhưng assembly chưa nối CooperativeRegistrar |

### pf/cooperative season (nhập SOP từ Excel — AH-38)

| HTTP | code | Khi nào |
|---|---|---|
| 422 | `cropcycle.sop_import_invalid` | Tệp nhập SOP sai mẫu: không phải .xlsx (CSV, .xls cũ, byte rác), ô công thức, quá 2 MB, thiếu sheet hoặc cột bắt buộc, sheet "Thông tin chung" không đúng một dòng dữ liệu, sheet "Giai đoạn"/"Việc" không có dòng, quá 30 giai đoạn hoặc 100 việc. `detail` nêu lý do riêng; không có danh sách dòng |
| 422 | `cropcycle.sop_import_rows` | Tệp đúng mẫu nhưng có dòng lỗi — không tạo SOP. Trường mở rộng `rows` liệt kê đủ mọi lỗi: `{sheet, row, column, reason}` (`row` là số dòng trong tệp), sắp theo sheet → dòng → cột |

### pf/cooperative — quy trình SOP (AH-21)

| HTTP | code | Khi nào |
|---|---|---|
| 409 | `cropcycle.sop_not_deletable` | Xóa SOP đã phát hành (đang áp dụng hay đã ngừng), SOP Nháp đã ngừng, hoặc đã có vụ tham chiếu — chỉ ngừng áp dụng được |

### pf/cooperative — Đại diện HTX soạn SOP (AH-308)

| HTTP | code | Khi nào |
|---|---|---|
| 403 | `cropcycle.sop_not_owner` | "Chỉ người tạo SOP hoặc Admin được sửa, tạo phiên bản, ngừng áp dụng hay xóa SOP này." — Đại diện HTX (`KHMV-FN-01-SOP`) sửa thông tin, sửa nháp, phát hành, tạo phiên bản mới, ngừng áp dụng hoặc xóa SOP không do mình tạo (`created_by`); Admin và vai soạn SOP không bị chặn |
