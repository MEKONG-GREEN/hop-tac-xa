# Thông báo bảo trì

AH-40 AC4 (NFR-11): **có quy trình thông báo bảo trì trước 24 giờ.** Áp cho mọi lần dừng hoặc giảm dịch vụ có kế hoạch (nâng cấp phiên bản, migration cần dừng ghi, bảo trì máy chủ, chuyển kho sao lưu). Thông báo gửi qua kênh ngoài hệ thống (email, Zalo nhóm HTX, SMS) vì lúc bảo trì chính hệ thống không dùng được; hệ thống chưa có màn hình đăng thông báo.

## Quy trình

| Khi | Việc | Người |
|---|---|---|
| ≥ 3 ngày trước | Chốt khung giờ, ưu tiên **ngoài giờ hành chính** (sau 18:00 hoặc Chủ nhật — không trừ uptime, [monitoring.md](monitoring.md)). Ước lượng thời gian dừng, kế hoạch lùi bản, xác nhận bản sao lưu full gần nhất thành công ([backup.md](backup.md)). | Admin vận hành |
| ≥ 24 giờ trước | Gửi thông báo theo mẫu dưới tới: Admin/Đại diện mọi HTX đang dùng, đầu mối chủ đầu tư, nhóm hỗ trợ. Lưu bằng chứng đã gửi (ảnh chụp, email) vào nhật ký vận hành. Chưa gửi đủ 24 giờ → **dời lịch**, trừ sự cố khẩn cấp. | Admin vận hành |
| 1 giờ trước | Nhắc lại trên cùng kênh. Tạo silence trên Alertmanager cho đúng khung giờ để không báo động giả (bên dưới). | Admin vận hành |
| Bắt đầu | Chạy sao lưu full tay ngay trước khi thay đổi; ghi nhãn bản sao lưu vào nhật ký. | Admin vận hành |
| Kết thúc | Kiểm `/readyz`, đăng nhập thử, mở một vụ; xóa silence; gửi thông báo hoàn tất (kèm thay đổi người dùng cần biết). Quá giờ dự kiến → báo ngay giờ dự kiến mới. | Admin vận hành |

Silence cảnh báo trong khung bảo trì (chạy trong container alertmanager; thay giờ theo kế hoạch, giờ UTC):

```bash
docker compose -f deploy/compose/docker-compose.yml -f deploy/compose/docker-compose.monitoring.yml --profile monitoring exec alertmanager amtool silence add --alertmanager.url=http://127.0.0.1:9093 --author=van-hanh --comment="Bảo trì theo thông báo" --start=2026-12-06T13:00:00Z --end=2026-12-06T15:00:00Z alertname=DichVuNgung
```

Không silence cảnh báo sao lưu (`SaoLuu*`, `LuuTruWALLoi`) trừ khi việc bảo trì chính là hạ tầng sao lưu.

**Sự cố đột xuất** (không báo trước được): thông báo trong 30 phút kể từ khi xác nhận ngừng trong giờ hành chính, cập nhật mỗi giờ tới khi khôi phục, và gửi tóm tắt nguyên nhân trong 2 ngày làm việc.

## Mẫu thông báo

```text
[App HTX] Thông báo bảo trì hệ thống

Kính gửi Quý Hợp tác xã,

Hệ thống App HTX sẽ tạm ngừng để bảo trì:
- Thời gian: từ … giờ … đến … giờ …, ngày …/…/… (giờ Việt Nam)
- Ảnh hưởng: không đăng nhập và không ghi nhận được trên web và ứng dụng di động trong thời gian trên.
  Ứng dụng di động vẫn ghi nhật ký ngoại tuyến và tự đồng bộ khi hệ thống hoạt động lại.
- Nội dung: …

Dữ liệu đã ghi trước giờ bảo trì được sao lưu đầy đủ. Khi hoàn tất, chúng tôi sẽ thông báo lại.
Liên hệ hỗ trợ: … (số điện thoại / email hỗ trợ của đơn vị vận hành)

Trân trọng,
Bộ phận vận hành App HTX
```

Mẫu hoàn tất: "Hệ thống App HTX đã hoạt động trở lại lúc … giờ … ngày …. Thay đổi: …. Nếu gặp lỗi, vui lòng liên hệ …".

Không ghi mật khẩu, địa chỉ máy chủ nội bộ hay thông tin cá nhân của hộ/thành viên vào thông báo.
