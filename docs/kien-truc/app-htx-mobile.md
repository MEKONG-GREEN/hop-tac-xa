# Kiến trúc App HTX mobile-first (bản đề xuất)

**Ngày:** 04/12/2026 · **Trạng thái:** đề xuất, chờ chủ sản phẩm chốt các câu ở mục 9.
**Phạm vi:** dựng lại app Flutter cho Đại diện HTX và Thành viên HTX theo hướng mobile-first. Không đổi kiến trúc backend (modular monolith Go, Application API); chỉ nêu các khoảng trống API mà app cần.

Đọc cùng: [vai-tro-app-htx.md](../conventions/vai-tro-app-htx.md), [sync-contract.md](../dev/sync-contract.md), [ADR-0006](../adr/0006-engine-dong-bo-ngoai-tuyen.md), [ADR-0060](../adr/0060-man-dang-nhap-rieng-app-htx.md), [ADR-0062](../adr/0062-realm-htx-fn07.md).

---

## 1. Rà soát app hiện tại

Mã: `apps/htx-app` khoảng 17,6k dòng Dart (39 màn), `packages/agrigreen_mobile` khoảng 10k dòng, 71 tệp test.

### 1.1 Nên giữ

| Phần | Vì sao |
|---|---|
| Ma trận quyền sinh từ `contracts/htxroles/htx-roles.v1.json` (`lib/domain/generated/htx_roles.dart`) | Một nguồn cho máy chủ, web, app; có test chống lỗi thời |
| Hàng đợi chiều lên (outbox), `idem_key` theo thiết bị, kết quả `accepted/duplicate/conflict/rejected` | Đúng quy ước idempotency và append-only; AH-99, AH-190 đã chạy trên đó |
| SQLCipher, khóa trong secure storage, PIN 6 số, đăng nhập ngoại tuyến 72 giờ, xóa dữ liệu khi thiết bị bị thu hồi | Yêu cầu bảo mật đã chốt (mục 15 kiến trúc) |
| Đăng ký thiết bị, `X-Device-Id`, FCM chỉ dữ liệu + `sync_now` | Hợp đồng máy chủ đã có |
| Đăng nhập bằng màn riêng của app (realm `agrigreen-htx`), quên mật khẩu qua OTP, chọn vai làm việc khi kiêm hai vai | FN-01, FN-10, ADR-0060/0062 |
| Cổng đồng ý thu thập ảnh/GPS, ảnh có dấu thời gian + GPS, mã hóa khi lưu | ND13, BRD KHMV |
| Bộ giả lập máy chủ `agrigreen_mobile/testing` | Cho test tích hợp không cần backend |

### 1.2 Vấn đề cần xử lý khi dựng lại

| # | Vấn đề | Hệ quả |
|---|---|---|
| R1 | **Hai mô hình vụ song song.** Vụ theo thửa (`season`, `farm_log`, `sop_version` qua `/v1/sync/pull`) và vụ theo hộ của BRD KHMV v3.9 (REST `/v1/cooperatives/{coop}/households/{hh}/seasons/...`, AH-312). Thành viên HTX dùng nhánh REST vì pull chưa mở cho vai này (AH-310) | Mỗi màn tự chọn nguồn; ngoại tuyến chỉ có những gì đã từng mở (bộ đệm GET); logic trùng lặp |
| R2 | **Mang theo phần của app hiện trường KN** đã bỏ: MRV, `field_report`, `task`/`directive`, gói bản đồ ngoại tuyến, trình sửa ranh thửa, hộp thư KN, chế độ nông dân (AH-309 sẽ gỡ), yêu cầu hỗ trợ, danh bạ cán bộ, tin tức | Khoảng một nửa lõi không phục vụ ba vai HTX; tăng kích thước APK và bề mặt kiểm thử |
| R3 | **Điều hướng mệnh lệnh** (`Navigator.push` rải trong màn), trang chủ dạng lưới ô lớn, kiểm quyền bằng `switch` trên `HtxScreen` | Khó deep link, khó thêm thanh điều hướng dưới, quyền màn và quyền thao tác tách rời |
| R4 | **Trạng thái tập trung** trong một `AppController` (~300 dòng) và một `HtxServices` chứa mọi dịch vụ | Màn phải `invalidate` thủ công sau mỗi thao tác; dữ liệu không tự cập nhật sau đồng bộ |
| R5 | **Mô hình dữ liệu dạng `Map<String, Object?>`** (`HouseholdJson`), không sinh từ OpenAPI | Lỗi hợp đồng chỉ lộ lúc chạy; web có `gen:api` còn app thì không |
| R6 | Cùng chức năng có màn theo thửa và màn theo hộ (khai sản lượng, ghi nhật ký, mở vụ hàng loạt) | Người dùng thấy hai lối vào cho một việc |

Kết luận: **dựng lại phần giao diện và tầng ứng dụng; tách lõi nhỏ lại** từ `agrigreen_mobile` (giữ auth, CSDL, outbox, đồng bộ, ảnh, đẩy), không viết lại các phần đã đúng hợp đồng máy chủ.

---

## 2. Nguyên tắc mobile-first

1. **Mobile là kênh chính của Đại diện HTX và Thành viên HTX.** Web dành cho Admin và các việc cần màn lớn: nhập Excel, cấu hình, xuất báo cáo, quản trị hàng loạt, chia sẻ dữ liệu giữa HTX.
2. **Một việc, một lối vào.** Chỉ dùng mô hình vụ theo hộ (BRD KHMV v3.9). Không có màn theo thửa.
3. **Việc ngoài ruộng chạy ngoại tuyến**: xem hộ/vụ/kế hoạch, tích việc, ghi việc, khai sản lượng. **Việc quản trị cần mạng**: sửa/hủy có lý do, đóng vụ, tài khoản, thống kê.
4. **Ba chạm cho việc thường ngày**: mở app → "Hôm nay" → tích việc.
5. **Máy Android giá rẻ là chuẩn**: Android 8+, RAM 2 GB, 3G chập chờn, dùng một tay ngoài trời.
6. **Máy chủ là nguồn đúng.** App chỉ ẩn/hiện theo ma trận; mọi kiểm số, kiểm quyền, kiểm phạm vi HTX ở máy chủ (TECH-01, lỗi bắt buộc tránh số 6).

---

## 3. Phạm vi chức năng rút gọn cho app

Đề xuất; cột "Kênh" là chỗ chủ sản phẩm cần chốt (mục 9). TV = Thành viên HTX, ĐD = Đại diện HTX.

| Mã | Chức năng | TV | ĐD | Kênh app | Ngoại tuyến | Đợt |
|---|---|---|---|---|---|---|
| FN-01, FN-10 | Đăng nhập, PIN, quên/đổi mật khẩu | ✓ | ✓ | App | Mở khóa PIN ≤ 72 h | 1 |
| FN-03 | Thông tin HTX của mình | R | R | App (chỉ xem); sửa ở web | Xem | 1 |
| FN-04, KHMV-FN-02 | Danh sách hộ, diện tích; gọi hộ (ĐD) | R | R | App | Xem (không SĐT) | 1 |
| KHMV-FN-03 | Mở vụ cho hộ, dừng vụ | CRUD | R | App | Mở vụ: cần mạng ở đợt 1 (Q-03) | 1 |
| KHMV-FN-03-XEM, FN-04 | Chi tiết vụ, kế hoạch (danh sách việc theo SOP), tiến độ | R | R | App | Xem | 1 |
| KHMV-FN-05 | Tích việc, ghi việc (ảnh, GPS), việc phát sinh, ghi một việc cho nhiều vụ | CRUD | R | App | **Có** | 1 |
| KHMV-FN-06 | Khai sản lượng vụ | CRUD | R | App | **Có** (AH-190) | 1 |
| KHMV-FN-06 | Sửa/hủy khai báo, đóng vụ kèm tổng kết | U/D | R | App | Cần mạng | 1 |
| KHMV-FN-04 | Sản lượng dự kiến, tùy chỉnh kế hoạch vụ | U | R | App | Cần mạng | 2 |
| KHMV-FN-03-LICH | Lịch thời vụ | R | CRUD | App: xem, phát; lập/sửa ở web | Xem | 2 |
| TTPP-FN-TT-01/02 | Thời tiết hôm nay, lịch thời tiết âm/dương | R | R | App | Bản đệm gần nhất | 1 |
| KHMV-NTF | Thông báo, mở đúng màn qua liên kết | R | R | App | Xem hộp thư đã về | 1 |
| FN-12, FN-13 | Thống kê vụ | R | R | App (thẻ tóm tắt) | Bản đệm | 2 (chờ API) |
| FN-08, FN-10-OTP | ĐD quản lý tài khoản TV: danh sách, khóa/mở, gửi OTP | - | CRUL | App: khóa/mở, OTP; tạo mới ở web (Q-05) | Cần mạng | 2 |
| FN-09 | Duyệt/từ chối yêu cầu chia sẻ dữ liệu | - | CRUD | Web; app chỉ báo có yêu cầu | - | 2 |
| FN-15 | Bộ lọc, xuất báo cáo | R | RX | Web | - | - |
| KHMV-FN-06 | Nhập sản lượng hàng loạt bằng bảng/Excel (AH-177) | C | - | Web | - | - |
| Ngoài ma trận | Duyệt nhật ký, thu gom rơm MKG, sửa ranh thửa | - | ✓ | Chờ chốt (Q-04) | - | ? |

**Bỏ khỏi app:** chế độ nông dân, yêu cầu hỗ trợ, danh bạ cán bộ, tin tức/thư viện, MRV, gói bản đồ ngoại tuyến, trình sửa ranh thửa, mở vụ hàng loạt theo thửa. Admin mở app → màn chặn "Admin dùng web" như hiện nay.

---

## 4. Kiến trúc tổng thể

```mermaid
flowchart TB
  subgraph App["apps/htx-mobile (Flutter)"]
    UI["Giao diện<br/>go_router · NavigationBar theo vai · design system"]
    APP["Tầng ứng dụng<br/>Riverpod (AsyncNotifier, use case theo tính năng)"]
    DOM["Miền<br/>thực thể, quy tắc, ma trận quyền sinh"]
    REPO["Kho dữ liệu theo tính năng<br/>đọc: CSDL cục bộ (stream) · ghi: online hoặc outbox"]
  end
  subgraph Core["packages/htx_mobile_core"]
    AUTH["Auth: mật khẩu/OIDC, PIN, phiên 72 h, vai làm việc"]
    DB["CSDL SQLCipher + migration"]
    SYNC["Đồng bộ: pull theo cursor · push outbox · nudge"]
    API["API client sinh từ OpenAPI · Problem → lỗi miền"]
    MEDIA["Ảnh: chụp, nén, dấu GPS/giờ, mã hóa, tải lên"]
    PUSH["FCM chỉ dữ liệu · thông báo cục bộ · deep link"]
  end
  subgraph Server["Backend Go (Application API)"]
    SYNCAPI["/v1/sync/pull · /v1/sync/push · /v1/devices · /v1/files"]
    REST["REST: cooperative, cropcycle, weather, notify, accounts"]
  end
  UI --> APP --> DOM
  APP --> REPO --> DB
  REPO --> API
  SYNC --> DB
  SYNC --> SYNCAPI
  API --> REST
  AUTH --> API
  PUSH --> SYNC
```

### 4.1 Tầng và trách nhiệm

| Tầng | Chứa | Không chứa |
|---|---|---|
| Giao diện (`features/*/ui`) | Màn, widget, route, chuỗi hiển thị | Gọi HTTP, truy vấn SQL, kiểm quyền rải rác |
| Ứng dụng (`features/*/application`) | Controller Riverpod, use case ("tích việc", "khai sản lượng"), sinh `Idempotency-Key` cho mỗi thao tác | Widget |
| Miền (`features/*/domain`, `core/domain`) | Thực thể bất biến, quy tắc kiểm cục bộ (định dạng số, ngày ≤ hôm nay), ma trận quyền | Flutter, I/O |
| Dữ liệu (`features/*/data`) | Repository: đọc từ CSDL cục bộ dạng `Stream`; ghi qua API khi online hoặc xếp outbox khi được phép ngoại tuyến | Logic hiển thị |
| Lõi (`packages/htx_mobile_core`) | Auth, CSDL, đồng bộ, API client, ảnh, đẩy, nhật ký lỗi | Biết về hộ, vụ |

Quy tắc phụ thuộc: `ui → application → domain ← data`; tính năng không import nội bộ của tính năng khác, chỉ qua `domain` công khai hoặc provider đã khai. Kiểm bằng `import_lint`/test cấu trúc như `archlint` của Go.

### 4.2 Dữ liệu và đồng bộ — **một đường đọc**

Quyết định đề xuất (giải R1): **mọi dữ liệu xem ngoại tuyến đi qua `/v1/sync/pull`**, màn chỉ đọc CSDL cục bộ. REST chỉ dùng cho (a) thao tác cần mạng, (b) dữ liệu ít dùng, nặng hoặc chứa PII (lịch sử sửa, SĐT hộ, thống kê).

Tập làm việc của một HTX nhỏ (vài trăm hộ, vài trăm vụ đang mở), nên pull toàn bộ phạm vi HTX là khả thi và cho ngoại tuyến xác định — khác bộ đệm GET hiện tại chỉ có những gì đã mở.

| Entity pull (chiều xuống) | Nguồn | Có chưa |
|---|---|---|
| `cooperative`, `catalog_item`, `admin_unit`, `notification` | pf/party, pf/masterdata, pf/notify | Có |
| `coop_household` (nhãn hộ, diện tích, không PII) | pf/cooperative | **Cần thêm** (AH-310) |
| `household_season` (vụ theo hộ, trạng thái, mốc gốc, SOP) | pf/cooperative | **Cần thêm** |
| `season_task` (việc theo kế hoạch + trạng thái tích, hạn) | pf/cooperative | **Cần thêm** |
| `sop_version`, `season_calendar` | pf/cooperative | `sop_version` có (theo thửa); lịch **cần thêm** |
| `household_harvest` (bản khai hiện hành) | pf/cooperative | **Cần thêm** |

| Entity push (chiều lên) | Có chưa |
|---|---|
| `household_task_record` (tích/ghi việc, AH-99) | Có |
| `household_harvest` (khai sản lượng, AH-190) | Có |
| `household_season_open` (mở vụ ngoại tuyến) | Chưa — chỉ làm nếu chốt Q-03 |

Cơ chế giữ nguyên hợp đồng: cursor HMAC, `reset`, tombstone, `entities=` khi có `sync_now`. Bản ghi outbox chưa gửi được **phủ lên** dữ liệu pull khi hiển thị (nhãn "Chờ đồng bộ"); bị `rejected` thì giữ kèm lý do, cho xóa hoặc làm lại với khóa mới (như AH-190).

Thời điểm đồng bộ: mở app, có mạng trở lại, sau mỗi thao tác ghi, `sync_now` từ FCM, chu kỳ 15 phút khi app ở tiền cảnh. Không đồng bộ nền khi app đóng ở đợt 1.

### 4.3 CSDL cục bộ

- SQLCipher, khóa ngẫu nhiên 256 bit trong secure storage, gắn với tài khoản; đổi tài khoản → xóa sạch.
- Bảng theo entity pull (cột tra cứu + `data` JSON), bảng `outbox`, `sync_cursor`, `blob` (ảnh đã mã hóa).
- Truy vấn trả `Stream` để màn tự cập nhật sau đồng bộ (giải R4). Đề xuất `drift` + `sqlcipher_flutter_libs` (typed query, migration, stream); **kiểm giấy phép** theo `deploy/policies/allowed-licenses.txt` trước khi chọn, nếu không đạt thì giữ `sqflite_sqlcipher` và tự viết lớp stream mỏng.
- Không lưu SĐT, họ tên đầy đủ, CCCD (PII ở `vault/identity`); gọi hộ thì lấy số lúc bấm, không đệm.

### 4.4 API client

- Sinh model và client Dart từ `contracts/openapi/application.yaml`, **chỉ các path gắn tag mobile**, bằng script ở gốc repo cùng kiểu `gen-role-matrix.mjs`; thêm vào bảng "Tệp sinh" của AGENTS.md và kiểm trong CI (giải R5).
- Một interceptor: access token, làm mới token, `X-Device-Id`, `Idempotency-Key`, `Accept-Language: vi`.
- `application/problem+json` → `AppFailure` (mã lỗi máy chủ, thông điệp tiếng Việt theo [docs/errors.md](../errors.md)); `node_scope_required` → màn "Tài khoản chưa gắn HTX"; 404 ngoài phạm vi → câu chung FN-06/EX-01.

### 4.5 Điều hướng và vỏ app

- `go_router`, route có tên, deep link từ thông báo map thẳng vào route (thay `screenForDeepLink`).
- Vỏ: `NavigationBar` dưới, tab lọc theo ma trận — **không** `if (vai == …)` trong màn:

| Tab | Thành viên HTX | Đại diện HTX |
|---|---|---|
| Hôm nay | Việc đến hạn/quá hạn của các vụ, thời tiết, hàng chờ đồng bộ | Tiến độ HTX, vụ thiếu nhật ký, thời tiết |
| Nông hộ | Hộ → vụ → kế hoạch/việc/sản lượng | Như TV, chỉ xem; gọi hộ |
| Vụ mùa | Vụ đang canh tác, lọc theo trạng thái/giống; mở vụ | Như TV, chỉ xem; lịch thời vụ |
| Thông báo | Hộp thư | Hộp thư |
| Tôi | Hồ sơ, HTX, đổi mật khẩu, PIN, đồng bộ, đăng xuất | Thêm: tài khoản thành viên (đợt 2) |

- Bảo vệ route: `redirect` kiểm `matrix.can(fn, action)` theo route; thiếu quyền → về tab đầu kèm câu FN-05/EX-01.
- Nút thao tác dùng một widget `Guarded(fn, action)`; quyền màn và quyền nút đọc cùng ma trận (giải R3).

### 4.6 Trạng thái

- Riverpod 3 (đang dùng). Mỗi tính năng có provider riêng; `AsyncNotifier` cho form, `StreamProvider` cho dữ liệu đọc từ CSDL.
- Phiên (đã đăng nhập, đã mở khóa, vai làm việc, HTX) là một provider gốc; đổi phiên → huỷ toàn bộ cây provider của người dùng cũ.
- Không còn `HtxServices` chung: lõi cung cấp provider nhỏ (`dbProvider`, `apiProvider`, `outboxProvider`, …).

### 4.7 Bảo mật, quyền riêng tư

Giữ như hiện tại: SQLCipher, PIN, 72 giờ ngoại tuyến, thu hồi thiết bị → xóa dữ liệu; cổng đồng ý ảnh/GPS trước khi chụp; ảnh mã hóa khi lưu và tải qua `/v1/files` với bộ ba chủ thể; không ghi PII vào nhật ký lỗi; chặn chụp màn hình ở màn có PII (tùy chọn, Q-07). Admin không dùng app (MFA OTP email chỉ ở web).

### 4.8 Giao diện

- Design system riêng của App HTX (chưa có bộ nhận diện — README): màu, chữ, khoảng cách, thành phần (thẻ vụ, dòng việc có ô tích lớn, thanh trạng thái đồng bộ, banner ngoại tuyến).
- Vùng chạm ≥ 48 dp, chữ cơ bản 16 sp, hỗ trợ phóng chữ hệ thống, tương phản cao ngoài nắng, nhãn theo [thuat-ngu-hien-thi.md](../conventions/thuat-ngu-hien-thi.md).
- Trạng thái mỗi bản ghi luôn hiện: Đã lưu trên máy · Chờ đồng bộ · Đã đồng bộ · Không đồng bộ được (lý do).

### 4.9 Chỉ tiêu phi chức năng

| Chỉ tiêu | Mục tiêu |
|---|---|
| Máy tối thiểu | Android 8, RAM 2 GB; iOS 15 nếu phát hành iOS (Q-06) |
| Kích thước APK (split theo ABI) | ≤ 25 MB |
| Khởi động lạnh tới màn PIN | ≤ 3 s trên máy chuẩn |
| Đồng bộ lần đầu một HTX 500 hộ | ≤ 60 s trên 3G |
| Danh sách 500 hộ | Cuộn 60 fps, tìm kiếm cục bộ < 100 ms |
| Ảnh nhật ký | ≤ 300 KB sau nén, cạnh dài 1600 px |

---

## 5. Cấu trúc thư mục

```
apps/htx-mobile/
  lib/
    main.dart, bootstrap.dart        # cấu hình môi trường, ProviderScope
    app/                             # router, vỏ NavigationBar, theme
    features/
      auth/        # đăng nhập, quên mật khẩu, PIN, chọn vai, màn chặn
      today/       # "Hôm nay"
      households/  # danh sách, hồ sơ hộ (xem)
      seasons/     # mở vụ, chi tiết vụ, kế hoạch, dừng, đóng vụ
      journal/     # tích việc, ghi việc, việc phát sinh, ghi nhiều vụ
      harvest/     # khai, sửa, hủy sản lượng; dự kiến
      weather/     # hôm nay, lịch âm/dương
      notifications/
      coop/        # thông tin HTX; tài khoản thành viên (ĐD, đợt 2)
      settings/    # hồ sơ, đổi mật khẩu, đồng bộ, hàng chờ
      (mỗi tính năng: ui/ application/ domain/ data/)
    shared/        # widget dùng chung, định dạng số/ngày/diện tích
    generated/     # htx_roles.dart, api/ — tệp sinh, không sửa tay
  test/  integration_test/
packages/htx_mobile_core/            # tách từ agrigreen_mobile, bỏ phần KN
```

Đặt `apps/htx-mobile` **cạnh** `apps/htx-app`: app cũ vẫn build và vẫn là bản phát hành cho tới khi app mới đủ chức năng đợt 1; sau đó xóa `apps/htx-app`, `packages/agrigreen_mobile` và job CI tương ứng trong một gói riêng. Cùng `applicationId` (`vn.agrigreen.htx`) để cập nhật đè, nên CSDL cục bộ cũ bị xóa và pull lại khi nâng cấp (outbox chưa gửi phải gửi hết trước: app cũ chặn nâng cấp khi còn bản chờ, hoặc app mới đọc outbox cũ — Q-08).

---

## 6. Thay đổi cần ở máy chủ

| # | Việc | Ticket liên quan |
|---|---|---|
| S1 | Mở pull cho `htx_member`, `coop_manager` với entity vụ theo hộ ở mục 4.2, lọc theo `org_ref` (`htxroles.OwnCoopOnly`) | AH-310 |
| S2 | API thống kê vụ FN-12/FN-13 giới hạn theo HTX | Chưa có |
| S3 | `GET /v1/app/config` (phiên bản tối thiểu, cờ tính năng) để buộc cập nhật | Mới |
| S4 | Gắn tag `mobile` cho các path app dùng trong OpenAPI | Mới |
| S5 | (Tùy Q-03) entity push `household_season_open` | Mới |
| S6 | Gỡ dần nguồn sync chỉ phục vụ app cũ (theo thửa, nông dân) sau khi app cũ ngừng | AH-309 |

---

## 7. Kiểm thử và CI

- Miền, use case: test thuần Dart.
- Repository, đồng bộ: `sqflite_common_ffi` + máy chủ giả (`htx_mobile_core/testing`), có kịch bản mất mạng, `rejected`, `reset`, thiết bị bị thu hồi.
- Widget: theo vai × trạng thái (online/offline/chờ đồng bộ); golden cho design system.
- Hợp đồng: test so model sinh với `contracts/openapi` (`check:api`), so ma trận sinh với JSON gốc.
- Tích hợp đầu–cuối: `integration_test` chạy với Compose HTX khi có (README: chưa chạy được Compose).
- CI: thêm job `htx-mobile` cùng các bước `dart format`, `flutter analyze --fatal-infos`, `flutter test`, `flutter build apk`.

---

## 8. Lộ trình

| Đợt | Nội dung | Điều kiện xong |
|---|---|---|
| 0 — Nền | `htx_mobile_core` (auth, CSDL, outbox, sync, API client sinh, ảnh, đẩy); vỏ app, router, design system, màn đăng nhập/PIN/chặn; CI | Đăng nhập, mở khóa, đồng bộ entity sẵn có, xem thông báo trên máy thật |
| 1 — Thành viên HTX ngoài ruộng | S1, S3, S4; Hôm nay, Nông hộ, Vụ mùa (mở vụ online), tích/ghi việc và khai sản lượng ngoại tuyến, sửa/hủy/đóng vụ online, thời tiết | Đủ chức năng đợt 1 ở mục 3; app cũ ngừng phát hành |
| 2 — Đại diện HTX | S2; thống kê, lịch thời vụ (xem, phát), tài khoản thành viên, sản lượng dự kiến, tùy chỉnh kế hoạch; mục ngoài ma trận theo Q-04 | Đủ chức năng đợt 2 |
| 3 — Dọn | Xóa `apps/htx-app`, `packages/agrigreen_mobile`, nguồn sync theo thửa/nông dân (S6) | CI xanh, không còn tham chiếu |

---

## 9. Câu hỏi cần chủ sản phẩm chốt

| # | Câu hỏi | Đề xuất |
|---|---|---|
| Q-01 | Bảng phạm vi mục 3 (chức năng nào lên app, đợt nào) | Như bảng |
| Q-02 | Bỏ hẳn mô hình vụ theo thửa trên app? | Bỏ; chỉ vụ theo hộ |
| Q-03 | Mở vụ có cần ngoại tuyến không? (cần dựng kế hoạch từ SOP trên máy hoặc chờ máy chủ) | Đợt 1 cần mạng; xem lại sau thí điểm |
| Q-04 | Duyệt nhật ký, thu gom rơm MKG, sửa ranh thửa có lên app không? | Duyệt nhật ký: đợt 2 nếu BRD giữ; thu gom, ranh thửa: web |
| Q-05 | Đại diện HTX tạo tài khoản Thành viên trên app hay chỉ web? | Web tạo; app khóa/mở, gửi OTP |
| Q-06 | Có phát hành iOS không? | Android trước; giữ mã không phụ thuộc nền tảng |
| Q-07 | Chặn chụp màn hình ở màn có PII? | Có, chỉ màn hồ sơ hộ |
| Q-08 | Chuyển từ app cũ: gửi hết hàng chờ trước khi nâng cấp hay app mới đọc outbox cũ? | App cũ bản cuối chặn nâng cấp khi còn bản chờ |
