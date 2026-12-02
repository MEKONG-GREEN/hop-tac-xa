# Vai trò và ma trận quyền App HTX (FN-05)

Nguồn: BRD Quản trị phân quyền App HTX v3.0 (FN-05, ADM-01, TECH-01, Mục V), quyết định của nhóm dự án ngày 16/11/2026 và 17/11/2026 (AH-272). App HTX có **03 vai cố định**. Quyền theo ma trận dưới đây, không chỉnh trên giao diện, không có quyền riêng cho từng tài khoản (FN-05/BR-02). Không có màn hình xem hay chỉnh vai.

## Vai trong BRD và vai trong mã

| Vai BRD | Vai realm trong mã | Ghi chú |
|---|---|---|
| Admin | `platform_admin` | Vai quản trị toàn hệ thống, đã có; bắt buộc yếu tố thứ hai là mã OTP gửi qua email ([ADR-0061](../adr/0061-admin-dang-nhap-otp-email.md)). Không kiêm vai khác. |
| Đại diện HTX | `coop_manager` | Đã có. Phạm vi là HTX gắn với tài khoản (`org_ref`). |
| Thành viên HTX | `htx_member` | Vai mới (AH-272). Người của HTX được cấp tài khoản để thao tác (KH-01); phạm vi là HTX của `org_ref`. Không dùng lại `farmer`: `farmer` là nông dân xem ruộng của hộ mình, mà theo KH-01 nông dân không có tài khoản. |

Lý do dùng lại hai vai đang có: không phải sửa phần kiểm quyền ở mọi API và mọi test đang dùng chúng. Đổi lại, tên vai trong mã không trùng tên vai trong BRD; bảng trên là nơi đối chiếu.

`htx_member` có ở realm Keycloak (`deploy/compose/keycloak/agrigreen-realm.json`), máy chủ (`cooperative/port`, `party/port`, `db.NodeBoundRoles`, danh mục vai của `pf/accounts`), `app/HTX/app.yaml`, web (`src/auth/principal.ts`) và app di động (`apps/htx-app/lib/domain/roles.dart`, AH-303 — mục "App di động" dưới).

## Ma trận Mục V (bản v3.0)

Ký hiệu: C = tạo, R = xem, U = sửa, D = xóa, L = khóa hoặc mở khóa, P = đặt lại mật khẩu, X = xuất file, - = không có quyền.

| Mã | Chức năng | Admin | Đại diện HTX | Thành viên HTX |
|---|---|---|---|---|
| FN-01 | Đăng nhập, đăng xuất | Có | Có | Có |
| FN-02 | Danh mục đơn vị hành chính | CRU (ngừng sử dụng thay cho xóa) | - | - |
| FN-03 | Quản lý HTX | CRUD (mọi HTX) | RU (xem HTX của mình và HTX được chia sẻ; sửa HTX của mình) | R (HTX của mình) |
| FN-04 | Quản lý hộ xã viên | CRUD (toàn hệ thống) | CRUD (HTX của mình); R (hộ của HTX được chia sẻ) | R (HTX của mình) |
| FN-07 | Quản lý tài khoản của Admin | CRUL (mọi tài khoản; tạo cả 03 vai trò) | - | - |
| FN-08 | Quản lý tài khoản của Đại diện HTX | - | CRUL (Thành viên HTX của HTX mình) | - |
| FN-09 | Liên kết và chia sẻ dữ liệu giữa HTX | - | CRUD (gửi, duyệt, từ chối, thu hồi yêu cầu của HTX mình) | - |
| FN-10 | Gửi mã OTP đặt lại mật khẩu cho người khác | P | P (Thành viên HTX của HTX mình) | - |
| FN-10 | Quên mật khẩu, tự đổi mật khẩu | U | U | U |
| FN-11 | Cấu hình hệ số rơm | CRU | - | - |
| FN-12 | Thống kê vụ của Thành viên HTX | R (mọi HTX) | R (HTX của mình và HTX được chia sẻ) | R (HTX của mình) |
| FN-13 | Thống kê vụ của Đại diện HTX | R (mọi HTX) | R (HTX của mình và HTX được chia sẻ) | - |
| FN-14 | Thống kê vụ của Admin | R | - | - |
| FN-15 | Bộ lọc và xuất báo cáo | RX | RX | R (chỉ chọn vụ, không xuất) |

Trong tệp dữ liệu, FN-01 ghi `R` (nghĩa là "được dùng"); hai dòng FN-10 có khóa `FN-10-OTP` và `FN-10-SELF`. Phạm vi dữ liệu trong ngoặc ("HTX của mình", "HTX được chia sẻ") chỉ ghi ở đây, không mã hoá vào tệp: phạm vi do từng API kiểm (AH-273, FN-09).

## Nguồn duy nhất và lệnh sinh lại

- Dữ liệu: [`contracts/htxroles/htx-roles.v1.json`](../../contracts/htxroles/htx-roles.v1.json). Máy chủ đọc qua gói Go `contracts/htxroles` (`go:embed`).
- Web: `apps/web-htx/src/api/generated/htx-roles.ts` sinh từ tệp trên bằng `scripts/gen-role-matrix.mjs`; chạy `npm run gen:api` (hoặc `npm run gen:modules`) trong `apps/web-htx`, kiểm bằng `npm run check:api`. Không sửa tay tệp sinh.
- App di động: `apps/htx-app/lib/domain/generated/htx_roles.dart` (hằng chuỗi JSON, app đọc lúc chạy) sinh cùng script và cùng lệnh (`npm run gen:modules` trong `apps/web-htx`, hoặc `node scripts/gen-role-matrix.mjs` ở gốc repo), kiểm bằng `npm run check:api`. Test `apps/htx-app/test/role_matrix_test.dart` so bản sinh với tệp JSON gốc, nên job Flutter cũng bắt được bản lỗi thời.
- Web dựng menu và nút từ ma trận qua `src/auth/permissions.ts`: mục menu gắn mã chức năng (`fn`) được cộng các vai ma trận cho xem (R); nút thao tác ẩn khi `matrixAllows` trả false. Không rải điều kiện theo ba vai trong từng màn.
- Ẩn menu, ẩn nút chỉ là giao diện. Máy chủ kiểm quyền ở mọi yêu cầu (FN-05/BR-03, TECH-01).

## Máy chủ kiểm quyền của Thành viên HTX

- **Lớp dịch vụ:** `htx_member` chỉ có trong danh sách vai của API mà ma trận cho phép và đã giới hạn được theo HTX (FN-06, mục dưới): danh sách HTX (`GET /v1/cooperatives`), danh sách tổ chức (`GET /v1/orgs`), xem một HTX (`GET /v1/cooperatives/{ref}`), danh sách nông hộ của một HTX (`GET /v1/cooperatives/{ref}/households`), thửa của một HTX (`GET /v1/cooperatives/{ref}/plots`, AH-39), tất cả chỉ HTX của `org_ref`; cùng các API vụ mùa theo ma trận KHMV (mục "Ma trận BRD Kế hoạch mùa vụ" dưới). Test đối chiếu (`roles_matrix_test.go` của `cooperative/member/app`, `party/app` và `cooperative/season/app`) khẳng định phần quyền này khớp ma trận.
- **Lớp lắp ráp:** `cmd/api-platform/assembly/memberguard.go` chặn mọi request ghi (POST/PUT/PATCH/DELETE) của tài khoản chỉ là Thành viên HTX trên Application API và Admin API (403 `forbidden`), trừ route trong `member_write_routes` của ma trận. Test dạng bảng `cmd/api-platform/htx_member_routes_test.go` duyệt mọi route ghi.
- **Thao tác cá nhân không phải ghi dữ liệu nghiệp vụ** (không thuộc chức năng nào của Mục V, nên BR-03 không cấm): Thành viên HTX được đánh dấu đã đọc thông báo của mình và đăng ký push token cho thiết bị của mình (pf/notify). Ba route sau có trong `member_write_routes`: `POST /v1/notifications/read-all`, `POST /v1/notifications/:id/read`, `POST /v1/devices/:id/push-token`. Từ AH-310 có thêm ba route của đồng bộ từ app (mục "Đồng bộ từ app" bên dưới). Dịch vụ vẫn tự giới hạn: chỉ thông báo người gọi thấy được (`viewer`), chỉ thiết bị đã đăng ký cho chính tài khoản. Test `htx_member_routes_test.go` khẳng định route có trên router thật và Thành viên HTX gọi tới được dịch vụ.
- **Mở quyền ghi cho Thành viên HTX:** thêm vai (hoặc dòng ma trận) vào dịch vụ **và** thêm route dạng `"POST /v1/…"` (mẫu đường dẫn của gin) vào `member_write_routes`, cập nhật ma trận nếu BRD đổi. Thiếu một trong hai thì request vẫn bị chặn. AH-39 đã mở theo cách này các route ghi vụ, nhật ký, sản lượng (mục dưới) và `POST /v1/me/data-consent` (thao tác cá nhân: đồng ý thu thập dữ liệu ảnh/GPS — Thành viên HTX cũng phải đồng ý trước khi gửi ảnh, GPS).
- API thống kê vụ (FN-12, FN-13) chưa có trên App HTX; khi làm, mở cho Thành viên HTX sau khi đã giới hạn theo HTX.

## Phạm vi dữ liệu theo HTX (FN-06)

Nguồn: FN-06, ADM-02, TECH-01; quyết định của nhóm dự án 17/11/2026 (AH-273).

- **Quy tắc dùng chung:** `htxroles.OwnCoopOnly(has, wider...)` trả true khi tài khoản chỉ được thấy HTX gắn với tài khoản (`org_ref`): có Đại diện HTX hoặc Thành viên HTX mà không có Admin và không có vai nào trong `wider` — các vai có phạm vi rộng hơn mà API đó nhận (vd `registry_admin`, `kn_officer`, `kn_province_admin`, `kn_national_admin`, `cgh_viewer`). Tài khoản kèm một vai rộng hơn (kể cả Thành viên HTX + khuyến nông) theo phạm vi của vai đó, khớp `lacksCoop` của web. Đang dùng ở `party/app.ownCoopOnly` (danh sách HTX, danh sách tổ chức, chi tiết HTX) và `cooperative/member/app.isOwnCoopOnly` (nông hộ).
- **Admin** (`platform_admin`) thấy mọi HTX. Các vai khuyến nông giữ phạm vi theo xã/tỉnh (`scopeFor`, không đổi).
- **API mới của App HTX** phải gọi quy tắc này (hoặc lọc theo `org_ref`): phạm vi theo xã (`scopeFor`, `authz.Scope`) không tự thu hẹp về một HTX.
- **Bản ghi ngoài phạm vi** trả 404 (`party.org_not_found`), không lộ việc bản ghi tồn tại (FN-06/EX-01). Danh sách chỉ có HTX của mình.
- **Tài khoản chưa gắn HTX** (FN-06/EX-02): máy chủ giữ nguyên — danh sách rỗng, API cần Nút trả 403 `node_scope_required` ("tài khoản chưa gắn đơn vị"). Web nhận ra từ thông tin đăng nhập (`lacksCoop` ở `src/auth/permissions.ts`) và ở khung chung (`AppShell`) hiện "Tài khoản chưa được gắn HTX. Liên hệ người cấp tài khoản." thay cho mọi màn `/htx/*`, không gọi API; màn khác nhận `node_scope_required` thì `ProblemAlert` hiện cùng câu.
- **Rời trang ngoài phạm vi** (web, `src/shell/notice.tsx`): người dùng App HTX mở đường dẫn chi tiết không được xem, hoặc màn chi tiết nhận 404 (`useExitOnNotFound`), được chuyển về trang đầu tiên được xem kèm câu "Không tìm thấy dữ liệu, hoặc bạn không có quyền xem dữ liệu này." — một câu cho cả hai trường hợp. Trang danh sách không thuộc quyền vẫn theo FN-05/EX-01 (chuyển, không kèm câu).
- **Chỉ số có lịch sử (`pf/metrics`)** tính theo xã/tỉnh/tenant, gộp nhiều HTX, nên `viewer_roles` không có Đại diện HTX hay Thành viên HTX (AH-306; `cc.*` v2 bỏ `coop_manager`). Muốn mở thì phải có chỉ số tách theo HTX và áp `htxroles.OwnCoopOnly`. Kiểm thử `TestFN06_NoCoopRoleViewsAggregatedMetrics` chặn mọi định nghĩa.
- **Ngoài phạm vi quy tắc này:** xem dữ liệu HTX khác khi được chia sẻ (FN-09). BRD Kế hoạch mùa vụ cũng tính phạm vi theo HTX gắn với tài khoản (KH-02): không có "danh sách nông hộ của riêng mình", không có quan hệ Đại diện – Thành viên – nông hộ.

## Ma trận BRD Kế hoạch mùa vụ (Mục VI, v3.9)

Nguồn: BRD App HTX — Kế hoạch vụ mùa và Nhật ký sản xuất v3.9, Mục VI; quyết định KH-02, KH-28 và ghi chú giao việc 17/11/2026 (AH-39). Các dòng nằm cùng tệp `htx-roles.v1.json`, khóa có tiền tố `KHMV-` để không trùng mã FN-xx của BRD Quản trị phân quyền.

| Khóa | Chức năng | Admin | Đại diện HTX | Thành viên HTX |
|---|---|---|---|---|
| `KHMV-FN-01` | Danh mục cây trồng, giống và SOP | CRUD | R | R |
| `KHMV-FN-01-SOP` | Soạn, phát hành SOP (KH-04, AH-308) | CRUD | CRUD | R |
| `KHMV-FN-02` | Xem danh sách nông hộ và diện tích đất | R | R | R |
| `KHMV-FN-03` | Khai báo mở vụ mới (D = dừng/hủy vụ kèm lý do) | CRUD | R | CRUD |
| `KHMV-FN-03-LICH` | Lịch thời vụ (lập, sửa, hủy, phát) | CRUD | CRUD | R |
| `KHMV-FN-03-XEM` | Xem chi tiết vụ, tiến độ, kế hoạch mùa vụ | R | R | R |
| `KHMV-FN-04` | Kế hoạch mùa vụ | CRUD | R | CRUD |
| `KHMV-FN-05` | Ghi nhật ký canh tác | CRUD | R | CRUD |
| `KHMV-FN-06` | Khai báo sản lượng (D = hủy khai báo) | CRUD | R | CRUD |
| `KHMV-NTF` | Thông báo của BRD Kế hoạch mùa vụ | - | - | R |

- **Phạm vi:** theo HTX gắn với tài khoản (KH-02). Admin toàn hệ thống; Đại diện HTX và Thành viên HTX chỉ HTX của `org_ref` — lọc theo `org_ref` trong mã và RLS theo Nút (`app.node_id`) ở cơ sở dữ liệu. Tài khoản chưa gắn HTX không đọc, không ghi được gì (403 `node_scope_required`).
- **Máy chủ:** `cooperative/season/app.matrixAccess(fn, action, …)` kiểm mọi điểm vào của vụ, nhật ký, sản lượng, SOP (đọc) và bảng điều hành theo vai có hiệu lực (mục "Kiêm hai vai"). Vai không có quyền ghi nhưng có quyền xem nhận 403 `cropcycle.read_only`. Vai ngoài ma trận (nông dân, cán bộ khuyến nông) giữ quyền cũ; ngừng tài khoản nông dân thuộc AH-309.
- **API ↔ dòng ma trận:**

| API | Dòng / hành động |
|---|---|
| `POST /v1/cropcycle/seasons`, `POST /v1/cropcycle/seasons/bulk-open`, `GET /v1/cropcycle/plots/{ref}/previous-config` | `KHMV-FN-03` C |
| `POST /v1/cropcycle/seasons/{ref}/corrections` | `KHMV-FN-03` U |
| `POST /v1/cropcycle/seasons/{ref}/cancel` | `KHMV-FN-03` D |
| `GET /v1/cropcycle/seasons`, `GET /v1/cropcycle/seasons/{ref}`, `GET /v1/cropcycle/dashboard`, `GET /v1/cropcycle/stage-map` | `KHMV-FN-03-XEM` R |
| `POST /v1/cropcycle/farm-logs`, `POST /v1/cropcycle/farm-logs/batch` | `KHMV-FN-05` C |
| `POST /v1/cropcycle/farm-logs/{id}/corrections` | `KHMV-FN-05` U |
| `GET /v1/cropcycle/farm-logs`, `GET /v1/cropcycle/farm-logs/{id}` | `KHMV-FN-05` R |
| `POST /v1/cropcycle/seasons/{ref}/harvest`, `POST /v1/cropcycle/harvests/bulk`, `POST /v1/cropcycle/harvests/import` (FN-06.2 "Nhập hàng loạt") | `KHMV-FN-06` C |
| `POST /v1/cropcycle/harvests/{id}/corrections` | `KHMV-FN-06` U |
| `GET /v1/cropcycle/sops`, `GET /v1/cropcycle/sops/{ref}`, `GET /v1/cropcycle/sop-versions/{id}` (Application API) | `KHMV-FN-01` R |
| Cùng ba đường dẫn trên với `?view=authoring` (màn soạn SOP, AH-308) | `KHMV-FN-01-SOP` C |
| `POST /v1/cropcycle/sops`, `…/sops/{ref}/clone` (Application API và Admin API) | `KHMV-FN-01-SOP` C |
| `POST /v1/cropcycle/sops/{ref}/info`, `…/sops/{ref}/versions`, `…/sop-versions/{id}/steps`, `…/sop-versions/{id}/publish` | `KHMV-FN-01-SOP` U |
| `POST /v1/cropcycle/sops/{ref}/retire`, `…/sops/{ref}/delete` | `KHMV-FN-01-SOP` D |
| `GET /v1/cooperatives/{ref}/plots` | `KHMV-FN-02` R |
| `GET /v1/cooperatives/{ref}/season-plans` (Kế hoạch mùa vụ theo nông hộ, chỉ đọc — AH-125) | `KHMV-FN-04` R (và `KHMV-FN-03-XEM` R) |

- **SOP (AH-308, KH-04):** dòng `KHMV-FN-01-SOP` tách khỏi `KHMV-FN-01` để Đại diện HTX soạn, phát hành SOP vào danh mục dùng chung mà vẫn chỉ xem loại cây, giống, mùa vụ. Máy chủ: `season/app.sopAuthorAccess` — vai soạn SOP của Admin API (`sop_admin`, `platform_admin`) toàn quyền như trước; Đại diện HTX tạo, nhân bản SOP (luôn phạm vi hệ thống, không gắn HTX) và chỉ sửa, tạo phiên bản, phát hành, ngừng áp dụng, xóa SOP do chính mình tạo (`created_by`), khác → 403 `cropcycle.sop_not_owner`; SOP của tài khoản đã khóa hoặc đã nghỉ do Admin sửa. Nhập SOP từ Excel và gắn giống ↔ SOP vẫn chỉ cho vai soạn SOP của Admin API. Chi tiết: [docs/dev/ah-308.md](../dev/ah-308.md).
- **Route ghi mở cho Thành viên HTX trong `member_write_routes`:** `POST /v1/cropcycle/seasons`, `…/seasons/bulk-open`, `…/seasons/:ref/corrections`, `…/seasons/:ref/cancel`, `…/seasons/:ref/harvest`, `…/harvests/bulk`, `…/harvests/import`, `…/harvests/:id/corrections`, `…/farm-logs`, `…/farm-logs/batch`, `…/farm-logs/:id/corrections`, `POST /v1/me/data-consent` và bốn route ghi của vụ theo hộ (AH-312): `POST /v1/cooperatives/:ref/households/:household_ref/seasons` (mở vụ, `KHMV-FN-03` C), `…/households/:household_ref/season-plan-preview` (xem trước lịch việc, `KHMV-FN-04` C), `…/seasons/:season_ref/task-completions` và `…/seasons/:season_ref/task-records` (tích việc, ghi việc, `KHMV-FN-05` C), `…/seasons/:season_ref/plan-changes` (tùy chỉnh quy trình của vụ, `KHMV-FN-04` U — AH-113), `…/task-records/:log_ref/corrections` và `…/task-records/:log_ref/void` (sửa, xóa mềm/bỏ tích nhật ký việc kèm lý do, `KHMV-FN-05` U/D — AH-126), `…/seasons/:season_ref/adhoc-records` (việc phát sinh ngoài quy trình, `KHMV-FN-05` C — AH-163), `…/seasons/:season_ref/task-batches` (ghi một việc cho nhiều vụ cùng SOP gốc, `KHMV-FN-05` C — AH-176), `…/seasons/:season_ref/stop` (dừng vụ kèm lý do, `KHMV-FN-03` D — AH-70), `…/seasons/:season_ref/yield-estimates` (nhập, sửa, xóa sản lượng lúa, rơm dự kiến, `KHMV-FN-04` U — AH-87), `…/seasons/:season_ref/harvest` (khai báo sản lượng của vụ theo hộ, `KHMV-FN-06` C — AH-100), `…/seasons/:season_ref/harvest/corrections` và `…/harvest/void` (sửa, hủy khai báo sản lượng kèm lịch sử, `KHMV-FN-06` U/D — AH-189), `…/seasons/:season_ref/close` (hoàn thành vụ kèm tổng kết, chi phí, ghi chú, `KHMV-FN-06` U — AH-152), `POST /v1/cooperatives/:ref/harvest-batches` và `…/harvest-imports` (khai báo sản lượng nhiều vụ bằng bảng nhập nhanh, tệp Excel, `KHMV-FN-06` C — AH-177), `…/seasons/:season_ref/corrections` (sửa mốc gốc, diện tích, giống/SOP kèm lý do, `KHMV-FN-03` U — AH-175). Dịch vụ vẫn giới hạn theo HTX của người gọi (HTX khác → 404 `cropcycle.household_not_found`). Phê duyệt nhật ký (`…/farm-logs/:id/reviews`) không có trong ma trận nên giữ quyền cũ (Đại diện HTX, Admin).
- **Chưa có API:** lịch thời vụ (AH-51) — chỉ có dòng `KHMV-FN-03-LICH`; kế hoạch mùa vụ (`KHMV-FN-04`) chỉ có API đọc theo nông hộ (AH-125) và các API ghi theo vụ ở trên; hủy khai báo sản lượng chưa có API.
- **Thông báo (`KHMV-NTF`):** dòng này chỉ áp cho thông báo của BRD Kế hoạch mùa vụ — bốn loại của AH-22 (lịch thời vụ được phát, việc đến hạn, vụ thiếu nhật ký, quy trình đổi do đổi giống), người nhận là tài khoản có vai `htx_member` của HTX liên quan. Đại diện HTX vẫn nhận bốn loại thông báo khác (nhật ký chờ duyệt, vụ đã được mở, lịch thu gom rơm, bảng kê thu gom) và vẫn thấy màn Thông báo.
- **Đồng bộ từ app (AH-310):** Thành viên HTX đồng bộ dữ liệu của HTX gắn với `org_ref` (KH-02), mọi bản ghi kiểm phạm vi trong mã, không chỉ dựa vào RLS.
  - **Route mở trong `member_write_routes`:** `POST /v1/devices` (đăng ký thiết bị), `POST /v1/sync/push`, `POST /v1/files`. Hai route sau vẫn qua cổng đồng ý thu thập dữ liệu (AH-23): chưa đồng ý thì cả lượt bị chặn.
  - **Chiều xuống:** vụ, nhật ký, SOP đã phát hành (hệ thống và SOP riêng của HTX mình) của HTX mình; thửa **đã gán HTX mình** (không gửi thửa nháp chưa gán — quyết định 17/11/2026; thửa của HTX mình chuyển sang nháp hoặc HTX khác → tombstone); khóa công khai của các nông hộ thuộc HTX (theo danh sách hộ của HTX, qua `HouseholdPubKeys`; kho định danh kiểm từng hộ thuộc HTX người gọi). Lượt khóa chỉ gọi lại kho khi danh sách hộ đổi.
  - **Chiều lên:** mở vụ, nhật ký, nhật ký hàng loạt, sản lượng (theo thửa) và nhật ký việc, khai báo sản lượng (vụ theo hộ, kể cả ảnh đính kèm) theo ma trận KHMV; bản ghi trỏ thửa/vụ HTX khác bị từ chối từng bản (`cropcycle.out_of_scope`, `cropcycle.season_not_found`); nhật ký hàng loạt lẫn thửa HTX khác: dòng ngoài phạm vi bị bỏ qua như API. Ranh thửa và minh chứng MRV vẫn bị từ chối (không có vai).
  - **Tài khoản chưa gắn HTX:** không đăng ký được thiết bị (`node_scope_required`), kéo xuống rỗng, đẩy lên bị từ chối. Đại diện HTX, tài khoản kiêm hai vai, nông dân giữ nguyên.
- **Web:** mục "Vụ canh tác", "Kế hoạch mùa vụ", "Nhật ký canh tác", "Sản lượng thu hoạch" gắn `KHMV-FN-03-XEM`, `KHMV-FN-04`, `KHMV-FN-05`, `KHMV-FN-06`; app có ô "Kế hoạch mùa vụ" chỉ cho Thành viên HTX (KH-07); nút thao tác ẩn/hiện theo `HtxScope.can(dòng, hành động)`.

## Ma trận BRD Thời tiết & Thu gom phụ phẩm (dòng `TTPP-FN-TT-*`)

| Khóa | Chức năng | Admin | Đại diện HTX | Thành viên HTX |
|---|---|---|---|---|
| `TTPP-FN-TT-01` | Thời tiết hôm nay trên Trang chủ | R (mọi HTX, chọn HTX ở bộ lọc) | R (HTX của mình) | R (HTX của mình) |
| `TTPP-FN-TT-02` | Lịch thời tiết (dương lịch và âm lịch) | R (mọi HTX) | R (HTX của mình) | R (HTX của mình) |
| `TTPP-FN-TT-03` | Kết nối API thời tiết | CRU | - | - |

- **Kênh:** Admin chỉ dùng web (thẻ thời tiết có bộ lọc HTX, màn "Kết nối thời tiết"); Đại diện HTX và Thành viên HTX dùng
  web và app (thẻ Thời tiết hôm nay, Lịch thời tiết). Nông dân ngoài BRD: máy chủ trả 403, app ẩn thẻ.
- **API:** `GET /v1/weather/today`, `GET /v1/weather/calendar` (`TTPP-FN-TT-01`, `-02` R; Application API);
  `GET /v1/weather/config`, `POST /v1/weather/config/revisions`, `POST /v1/weather/config/test` (`TTPP-FN-TT-03`; Admin API).
  Nguồn và cấu hình: [ADR-0065](../adr/0065-nguon-thoi-tiet-open-meteo.md).

## Kiêm hai vai

Một tài khoản có thể kiêm Đại diện HTX và Thành viên HTX (FN-05/BR-02); Admin không kiêm vai khác. Việc chọn vai làm việc khi đăng nhập thuộc AH-270. Tới khi có, quyền **không cộng gộp** (BRD mục V): tài khoản dùng quyền của vai đang có hiệu lực, theo thứ tự Admin, rồi Đại diện HTX, rồi Thành viên HTX.

- Máy chủ: `htxroles.Effective(has)` trả vai có hiệu lực, `htxroles.Allows(has, fn, action)` kiểm theo vai đó. Các dòng ma trận KHMV kiểm qua `matrixAccess`; lớp chặn ghi của Thành viên HTX dùng `htxroles.IsMemberOnly` (= vai có hiệu lực là Thành viên HTX).
- Web: `effectiveRole` và `matrixAllows` (`src/auth/permissions.ts`) theo cùng quy tắc.
- Hệ quả: tài khoản kiêm hai vai chỉ xem vụ, kế hoạch mùa vụ, nhật ký, sản lượng (không mở vụ, không ghi nhật ký, không khai sản lượng) cho tới AH-270, vì quyền của Thành viên HTX ở phân hệ này không nằm trọn trong quyền của Đại diện HTX.

### Vai bị ngừng trong lúc dùng (AH-222)

Vai làm việc đang chọn không còn trong token đã làm mới (vd Admin tắt "Kiêm Thành viên HTX") → máy chủ trả 409
`accounts.working_role_revoked` cho request còn gửi `X-HTX-Role` cũ. Web (`api/workingRoleRevoked.ts`) và app
(`WorkingRoleRevokedException`, `AppController._onWorkingRoleRevoked`) đọc lại vai từ token: còn một vai thì dùng luôn, còn
hai vai thì về màn Chọn vai trò, kèm câu báo. Tài khoản không còn vai nào → 403 `accounts.no_active_role`. Xem
[ADR-0064](../adr/0064-bu-fn-tk-tren-fn-07.md).

## App di động (AH-303)

- **Chế độ theo vai có hiệu lực** (`modeFor`, `apps/htx-app/lib/domain/roles.dart`; ma trận đọc qua `role_matrix.dart`): Admin → màn chặn "Tài khoản Admin chỉ dùng trên web…"; Đại diện HTX → chỉ xem vụ, nhật ký, sản lượng; Thành viên HTX → mở vụ, ghi nhật ký, khai sản lượng; tài khoản kiêm hai vai dùng quyền Đại diện HTX (tới AH-270). Không có vai ma trận: vai `farmer` giữ chế độ nông dân (AH-309 sẽ gỡ), còn lại → màn chặn "Tài khoản không dùng được App HTX…".
- **Màn chặn** (Admin, không có vai) chỉ có nút Đăng xuất; app không hỏi đồng ý dữ liệu, không đăng ký thiết bị, không đồng bộ. Bản đệm `/v1/me` chỉ cập nhật qua lượt đồng bộ và còn lại sau khi đăng xuất, nên lúc mở khóa app so nó với vai trong access token (`ProfileService.entryMode`): đọc được token mà token cho ra chế độ khác thì token thắng và bản đệm bị bỏ, ở cả hai chiều. Vai được cấp lại → vào app, lượt đồng bộ kế tiếp tải lại `/v1/me` và chặn lại nếu máy chủ vẫn không cấp vai. Tài khoản vừa thành Admin hoặc mất vai App HTX → màn chặn ngay, trước khi hỏi đồng ý và trước mọi lượt đồng bộ.
- **Ẩn/hiện:** màn và nút hỏi `HtxModeAccess.can(fn, action)` và `canView(màn)`, không rải điều kiện theo vai trong từng màn. Thành viên HTX có Nông hộ và Bản đồ lô ruộng ở chế độ chỉ xem (FN-04, `KHMV-FN-02` = R), Mở vụ hàng loạt, Ghi nhật ký hộ, Nhật ký hàng loạt, Khai sản lượng; Đại diện HTX có "Xem vụ và nhật ký hộ" (không có nút thêm, sửa, xóa).
- **Quy tắc ngoài ma trận** (giữ quyền đang có của Đại diện HTX, PO quyết định sau): Duyệt nhật ký, Thu gom rơm MKG, Tổng quan, sửa ranh thửa trên bản đồ, gọi nông hộ (máy chủ chỉ trả số điện thoại cho vai ghi nông hộ).
- **Đồng ý thu thập ảnh và GPS (AH-23)** theo trả lời của máy chủ, như mọi vai: Thành viên HTX được hỏi ngay sau khi mở khóa; không đồng ý thì đăng xuất.
- **Liên kết từ thông báo** tới màn vai không được xem (vd `/htx/thu-gom` với Thành viên HTX): về trang chủ theo vai kèm thanh thông báo "Không tìm thấy dữ liệu, hoặc bạn không có quyền xem dữ liệu này." (`openDeepLink`, `apps/htx-app/lib/ui/navigation.dart`).

## Mục thay thế tạm cho FN-02 và FN-07

Web chưa có màn "Tài khoản" (FN-07) và "Đơn vị hành chính" (FN-02) của App HTX. Theo quyết định 17/11/2026, quy tắc ẩn/hiện áp trên hai mục đang giữ vai trò tương ứng: "Tài khoản cán bộ" (`/quan-tri/tai-khoan`, gắn `FN-07`) và "Danh mục dùng chung" (`/quan-tri/danh-muc`, gắn `FN-02`). Khi làm FN-02 và FN-07, các ticket đó đăng ký mục menu của mình với mã chức năng tương ứng.

## Trang đầu tiên được xem

Là mục đầu tiên theo thứ tự menu mà vai đang đăng nhập được xem (`homeFor` của web). Thành viên HTX mở đường dẫn không thuộc quyền (FN-05/AC-03, EX-01) thì được chuyển về trang đó. Vai không xem được mục nào thì về `/khong-co-quyen` ("Tài khoản không có quyền dùng chức năng nào"), không lặp chuyển hướng. Trên app di động, trang đầu tiên được xem là trang chủ theo vai.
