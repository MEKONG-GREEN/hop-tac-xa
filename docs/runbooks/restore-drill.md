# Diễn tập phục hồi

AH-40 AC2 (NFR-10, NFR-11): **diễn tập phục hồi đạt RPO < 1 giờ, RTO < 2 giờ, có biên bản**. Hai lớp: diễn tập tự động trên CI mỗi tuần (dữ liệu mẫu) và diễn tập quý trên môi trường sạch cấu hình như production (dữ liệu thật, người vận hành ký biên bản). Sao lưu: [backup.md](backup.md).

## Tự động trên CI

Workflow [`.github/workflows/restore-drill.yml`](../../.github/workflows/restore-drill.yml) chạy [scripts/restore-drill.sh](../../scripts/restore-drill.sh): mỗi thứ Hai 03:17 giờ VN, chạy tay (`workflow_dispatch`), và trên PR chạm tới phần sao lưu (`deploy/compose/backup/**`, các tệp compose, kịch bản, `cmd/migrate/**`).

1. Sinh bí mật ngẫu nhiên trên runner (`scripts/gen-dev-secrets.sh`, không in ra), dựng `postgres` + pgBackRest từ [docker-compose.backup.yml](../../deploy/compose/docker-compose.backup.yml) dưới dự án compose riêng `agrigreen-drill`, `migrate bootstrap` + `up` + `maintain`.
2. Dữ liệu mẫu: `drill.sample` (mặc định 200 000 dòng, `AG_DRILL_ROWS`) và 200 dòng sổ chuỗi băm `pf_coop.location_access` (20 luồng).
3. **Sao lưu do bộ lập lịch chạy** — đặt `AG_BACKUP_SCHEDULE_AT` = giờ hiện tại để bộ lập lịch chạy bù ngay, đúng đường production (`stanza-create` → full → `check`), chờ chỉ số `agrigreen_backup_last_run_success 1`.
4. Ghi thêm SAU sao lưu (sổ + bảng mẫu), `pg_switch_wal()`, chờ WAL được lưu trữ — phần này phải phục hồi đủ. Chụp **dấu vân tay** mọi bảng thường của mọi database (số dòng + md5 nội dung từng dòng).
5. Ghi `drill.canary` mỗi 2 giây trong 150 giây (`AG_DRILL_CANARY_SECONDS`) rồi **sự cố**: `kill -9` postgres, xóa volume dữ liệu.
6. Phục hồi: `pgbackrest-restore` (kho gắn **chỉ đọc**) vào volume rỗng, `--type=default` (phát lại tới cuối WAL đã lưu trữ), khởi động, chờ DB thoát chế độ phục hồi và nhận ghi.
7. Kiểm: dấu vân tay trùng khớp, `migrate verify`, `migrate verify-chains` (chuỗi băm sổ liền qua mốc sao lưu), canary còn lại > 0.

**RPO** = thời điểm sự cố − `written_at` của canary cuối còn lại sau phục hồi (phần mất là WAL chưa kịp lưu trữ, tối đa ~`archive_timeout` = 60 giây). **RTO** = từ sự cố tới khi DB nhận ghi (gồm `pgbackrest restore`, phát lại WAL, khởi động). Ngưỡng 3600 / 7200 giây; sai một kiểm → workflow đỏ.

Biên bản: artifact `restore-drill-report` (`restore-drill.json`, `restore-drill.md`, giữ 90 ngày) và tóm tắt ở trang run. Không có dữ liệu cá nhân, không có bí mật.

Chạy trên máy khác ngoài CI (máy sạch, có Docker + Go + jq):

```bash
AG_DRILL_CONFIRM=xoa-moi-truong-dien-tap bash scripts/restore-drill.sh
```

Kịch bản từ chối chạy ngoài CI khi đã có volume `agrigreen-backup-pgbackrest` (không đè kho sao lưu của môi trường dev) và xóa mọi volume của dự án `agrigreen-drill` khi xong.

Giới hạn của lớp CI: dữ liệu mẫu nhỏ, kho pgBackRest là volume cục bộ (không phải S3 trong lãnh thổ), không phục hồi kho đối tượng (kiểm bằng kiểm thử Go của `cmd/objsync` và `internal/shared/objsync`). RTO thật phụ thuộc dung lượng DB và băng thông tới kho — chỉ diễn tập quý cho số dùng được để cam kết.

## Diễn tập quý (thủ công, môi trường sạch)

Mỗi quý, và sau mỗi thay đổi lớn về hạ tầng sao lưu. Người thực hiện: Admin vận hành; người chứng kiến: đại diện chủ đầu tư hoặc kỹ thuật bên thứ hai.

1. Cấp một môi trường **mới** (máy DB, volume trống) cùng cấu hình production; không dùng lại môi trường đang chạy. Ghi giờ bắt đầu (T0 — coi như lúc phát hiện sự cố).
2. Chọn điểm phục hồi: mới nhất (`--type=default`) hoặc một thời điểm trong 30 ngày (`--type=time --target="YYYY-MM-DD HH:MM:SS+07"`). Ít nhất mỗi năm một lần phục hồi về mốc ~29 ngày trước để chứng minh thời gian giữ.
3. Phục hồi PostgreSQL bằng danh tính phục hồi (repo chỉ đọc), khởi động, ghi giờ DB nhận ghi (T1). `objsync restore -manifest latest` với `restore-reader`; mã thoát phải 0.
4. Kiểm: `migrate verify`, `migrate verify-chains` (mọi chuỗi liền), đối chiếu số dòng các bảng chính với số liệu lúc chọn điểm phục hồi, dựng ứng dụng và đăng nhập thử một tài khoản HTX, mở một vụ, xem một báo cáo. Ghi giờ hệ thống dùng được (T2).
5. RPO = điểm phục hồi đạt được so với thời điểm mục tiêu (giao dịch cuối còn thấy); RTO = T2 − T0. Hủy môi trường diễn tập sau khi ký biên bản (dữ liệu thật — không giữ bản sao ngoài kiểm soát).

Kiểm hỏng → xử lý như sự cố P1 và diễn tập lại trong 2 tuần.

### Mẫu biên bản quý

```markdown
# Biên bản diễn tập phục hồi — Quý …/…

- Thời gian: … (giờ VN) · Môi trường: … · Người thực hiện: … · Người chứng kiến: …
- Bản sao lưu dùng: nhãn pgBackRest …, kho …; manifest objsync …
- Điểm phục hồi mục tiêu: … · đạt được (giao dịch cuối): …

| Chỉ số | Kết quả | Ngưỡng | Đạt |
|---|---|---|---|
| RPO | … phút | < 60 phút | |
| RTO (T2 − T0) | … phút | < 120 phút | |
| migrate verify / verify-chains | … | không lỗi | |
| objsync restore (đối tượng / lỗi) | … / … | 0 lỗi | |
| Kiểm nghiệp vụ (đăng nhập, mở vụ, báo cáo) | … | đạt | |

Sự cố gặp phải và xử lý: …
Việc cần làm sau diễn tập (người, hạn): …
Ký: người thực hiện …, người chứng kiến …
```

Lưu biên bản cùng `pgbackrest info` và đầu ra JSON của `objsync restore` vào hồ sơ vận hành (ngoài repo).
