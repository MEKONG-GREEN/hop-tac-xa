# Giám sát sẵn sàng và cảnh báo

AH-40 AC3 (NFR-10): **đo uptime ≥ 99,5% trong giờ hành chính; có cảnh báo khi dịch vụ ngừng.** Bộ giám sát: [docker-compose.monitoring.yml](../../deploy/compose/docker-compose.monitoring.yml), cấu hình ở [deploy/compose/monitoring/](../../deploy/compose/monitoring). Luật cảnh báo kiểm bằng `promtool test rules` trong CI (job Cổng tĩnh).

## Dựng

```bash
docker compose -f deploy/compose/docker-compose.yml -f deploy/compose/docker-compose.backup.yml -f deploy/compose/docker-compose.monitoring.yml --profile backup --profile monitoring up -d --build --wait
```

Prometheus `http://127.0.0.1:9090` (giữ 35 ngày), Alertmanager `http://127.0.0.1:9093`. Chỉ nghe trên 127.0.0.1; ra ngoài máy chủ qua đường hầm SSH hoặc reverse proxy có xác thực, không mở cổng trực tiếp.

## Đo sẵn sàng

- blackbox-exporter probe mỗi **30 giây**, 2xx trong 10 giây mới tính là sẵn sàng.
  - Phía người dùng (`slo="user"`, tính uptime): `api-platform /readyz` (gồm kiểm DB), trang web `web-htx`, Keycloak `/health/ready`.
  - Nội bộ (`slo="internal"`, chỉ cảnh báo): `identity-vault /readyz`, `worker /readyz`, `outbox-publisher /readyz`.
- **Giờ hành chính:** 07:00–18:00, thứ Hai–thứ Bảy, giờ Việt Nam (luật `agrigreen:business_hours`). Đổi khung giờ: sửa luật này và ca kiểm tương ứng trong `agrigreen_test.yml`.
- `agrigreen:uptime_business:ratio_30d` (và `_7d`) = tỉ lệ mẫu probe thành công **chỉ trong giờ hành chính**; ngừng ngoài giờ (bảo trì đêm) không trừ. Xem ở Prometheus:

```promql
agrigreen:uptime_business:ratio_30d
```

- Báo cáo tháng: lấy giá trị cuối tháng của truy vấn trên cho từng `instance`, ghi vào báo cáo vận hành. Dưới 0,995 → cảnh báo `UptimeGioHanhChinhDuoiMucTieu` và phân tích nguyên nhân.
- Production: đổi đích probe sang địa chỉ công khai qua HTTPS (AH-295) và đặt Prometheus ở máy/vùng khác máy ứng dụng để vẫn đo được khi máy ứng dụng ngừng hẳn.

## Cảnh báo

| Cảnh báo | Mức | Khi nào | Xử lý |
|---|---|---|---|
| `DichVuNgung` | P1 | một probe không 2xx trong 2 phút | mục dưới |
| `KhongThuThapDuocChiSo` | P2 | Prometheus không thu được một đích 5 phút | kiểm container exporter/mạng |
| `UptimeGioHanhChinhDuoiMucTieu` | P2 | uptime giờ hành chính 30 ngày < 99,5% | phân tích sự cố trong tháng, báo cáo chủ đầu tư |
| `SaoLuuThatBai`, `SaoLuuQuaHan` (> 26 giờ), `BoLapLichSaoLuuNgung`, `LuuTruWALLoi` | P1 | xem [backup.md](backup.md#khi-lỗi) | [backup.md](backup.md#khi-lỗi) |
| `SaoLuuKhoDoiTuongThatBai`, `SaoLuuKhoDoiTuongQuaHan` (> 26 giờ hoặc chưa từng có), `BoLapLichKhoDoiTuongNgung` | P2 | lần `objsync backup` gần nhất lỗi; không có lần thành công 26 giờ; bộ lập lịch `objsync-scheduler` ngừng hoặc cấu hình sai | [backup.md](backup.md#khi-lỗi) |
| `ThoiGianGiuSaoLuuThieu` | P1 | kho đã vận hành > 30 ngày mà full cũ nhất trẻ hơn 30 ngày | [backup.md](backup.md#thời-gian-giữ) |
| `KhoSaoLuuKhongDonBanCu`, `KiemThoiGianGiuSaoLuuLoi` | P2 | full cũ nhất > 33 ngày; `pgbackrest info` đọc lỗi > 1 giờ | [backup.md](backup.md#thời-gian-giữ) |

**Kênh gửi — fail-closed:** [alertmanager.yml](../../deploy/compose/monitoring/alertmanager.yml) mặc định có receiver `van-hanh` **không có kênh**: cảnh báo chỉ hiện ở giao diện Alertmanager, không có thông báo "đã gửi" nào. Ở môi trường thật, thêm `email_configs` (SMTP của đơn vị vận hành) hoặc `webhook_configs` vào receiver `van-hanh`; mật khẩu/URL bí mật đặt bằng `auth_password_file` / `url_file` trỏ tới tệp gắn từ kho bí mật của máy chủ, **không** ghi vào repo. Sau khi cấu hình, gửi thử một cảnh báo bằng `amtool alert add` và xác nhận người trực nhận được.

### Dịch vụ ngừng

1. Xem `instance` trong cảnh báo, `docker compose … ps` và `logs <dịch vụ> --tail 200`.
2. `/readyz` 503 kèm `<tên>_unavailable` → phụ thuộc đó (DB, RabbitMQ, Keycloak) hỏng; xử lý phụ thuộc trước.
3. Khởi động lại dịch vụ (`docker compose … up -d <dịch vụ>`); nếu do bản phát hành mới, lùi về image trước.
4. Ngừng trong giờ hành chính quá 30 phút → thông báo HTX theo [bao-tri.md](bao-tri.md) (mục sự cố đột xuất) và ghi nhật ký sự cố.

### Không thu thập được chỉ số

Đích `backup` (node-exporter) `up == 0` thường là volume `backup-metrics` chưa có (chưa chồng `docker-compose.backup.yml`). Đích blackbox `up == 0` là blackbox-exporter không chạy — khi đó cảnh báo dịch vụ ngừng cũng mất, xử lý ngay.

### Uptime dưới mục tiêu

Lọc `probe_success == 0` trong giờ hành chính 30 ngày qua ở Prometheus để thấy các khoảng ngừng; đối chiếu nhật ký sự cố và lịch bảo trì đã thông báo.
