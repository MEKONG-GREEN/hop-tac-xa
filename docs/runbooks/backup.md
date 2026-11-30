# Sao lưu PostgreSQL và kho đối tượng

AH-40 AC1 (NFR-03, NFR-04): **sao lưu hằng ngày lúc 01:00 giờ VN, giữ 30 ngày**; WAL lưu trữ liên tục để RPO < 1 giờ (Q-34). Kho đối tượng được kiểm kê và sao chép gia tăng theo checksum sang vùng thứ hai trong lãnh thổ. **Credential ghi sao lưu tách khỏi credential phục hồi.** Diễn tập phục hồi: [restore-drill.md](restore-drill.md). Giám sát và cảnh báo: [monitoring.md](monitoring.md).

## Thành phần

| Thành phần | Ở đâu | Ghi chú |
|---|---|---|
| pgBackRest trong container `postgres` | [deploy/compose/backup/](../../deploy/compose/backup) (image `agrigreen/postgres-pgbackrest`), [docker-compose.backup.yml](../../deploy/compose/docker-compose.backup.yml) | `archive_mode=on`, `archive_command=pgbackrest --stanza=agrigreen archive-push %p`, `archive_timeout=60`. Kho `repo1` trên volume **external** `agrigreen-backup-pgbackrest`, mã hóa AES-256-CBC (`PGBACKREST_CIPHER_PASS`) |
| Bộ lập lịch sao lưu | [agrigreen-backup-scheduler.sh](../../deploy/compose/backup/agrigreen-backup-scheduler.sh), chạy nền trong container `postgres` khi có `AG_BACKUP_SCHEDULE_AT` | Hằng ngày tới giờ: `stanza-create` (idempotent) → `--type=full backup` → `check`. Ghi chỉ số vào volume `backup-metrics` |
| Kho S3 thứ hai `backup-s3` | cùng tệp, profile `backup` | Bucket `agrigreen-backup`, volume external `agrigreen-backup-objects`, cổng `127.0.0.1:9100` |
| `cmd/objsync` | [cmd/objsync](../../cmd/objsync), [internal/shared/objsync](../../internal/shared/objsync) | `backup`, `restore`, `verify`. SHA-256 tính lại từ nội dung; manifest `manifests/objects/<UTC>.json` |
| `migrate anchor` | [cmd/migrate/anchor.go](../../cmd/migrate/anchor.go) | Neo một lần ngoài lịch (neo bù, hoặc ngay trước sao lưu khi diễn tập) |

**Mã hóa tầng lưu trữ (ADR-0066, AH-9):** ở môi trường thật, ổ dữ liệu PostgreSQL (kể cả Keycloak) phải bật mã hóa ở tầng đĩa/volume; kho sao lưu và WAL lưu trữ đã mã hóa như bảng trên. Đây là biện pháp bảo vệ khi lưu cho tọa độ GPS ghi nhận (không mã hóa từng trường).

## Lịch và thời gian giữ

| Việc | Lịch (giờ VN) | Chạy bằng |
|---|---|---|
| WAL | liên tục (`archive_command`, `archive_timeout=60`: đoạn WAL đóng chậm nhất sau 60 giây khi có ghi) | PostgreSQL |
| `pgbackrest --type=full backup` + `check` | **hằng ngày 01:00** (`AG_BACKUP_SCHEDULE_AT=01:00`, mặc định trong compose); lỗi thì thử lại sau 30 phút | bộ lập lịch |
| `objsync backup` | hằng ngày 01:30 (sau neo 00:30, để manifest neo có trong bản sao) | cron/scheduler của máy chủ — xem mục Kho đối tượng |
| `pgbackrest info` | hằng tháng và sau mỗi sự cố | người vận hành |

- **Giữ 30 ngày theo thời gian** ([pgbackrest.conf](../../deploy/compose/backup/pgbackrest.conf)): `repo1-retention-full-type=time`, `repo1-retention-full=30`. pgBackRest chỉ cho một full hết hạn khi đã có full khác cũ hơn 30 ngày, nên luôn phục hồi (PITR) được về bất kỳ thời điểm nào trong 30 ngày gần nhất; thực tế giữ 31 full. WAL hết hạn theo full (`repo1-retention-archive-type=full`, mặc định). Không còn bản diff (AH-40 đổi từ full tuần + diff ngày sang full ngày).
- **Bộ lập lịch** dùng múi giờ POSIX `ICT-7` (không cần tzdata; Việt Nam không có giờ mùa hè). Container khởi động sau 01:00 mà hôm nay chưa có bản thành công thì chạy bù ngay. Mốc thành công cuối giữ trong volume `backup-metrics` (`.backup-state`), qua được khởi động lại. `AG_BACKUP_SCHEDULE_AT` rỗng thì tắt lịch (diễn tập tự chạy). Giá trị sai dạng `HH:MM` thì bộ lập lịch dừng và ghi `agrigreen_backup_scheduler_config_valid 0` → cảnh báo.
- **Chỉ số** (textfile, đọc qua node-exporter của [docker-compose.monitoring.yml](../../deploy/compose/docker-compose.monitoring.yml)): `agrigreen_backup_last_run_success`, `agrigreen_backup_last_success_timestamp_seconds`, `agrigreen_backup_last_duration_seconds`, `agrigreen_backup_scheduler_heartbeat_timestamp_seconds`, `agrigreen_wal_last_archived_timestamp_seconds`, `agrigreen_wal_last_failed_timestamp_seconds`, `agrigreen_wal_failed_count`. Không chứa bí mật hay dữ liệu cá nhân.
- **Production:** repo là S3 trong lãnh thổ (TLS) có object lock COMPLIANCE **≥ 31 ngày** (30 ngày + một ngày biên) để `expire` không vướng khóa với bản còn trong cửa sổ, và không cho xóa sớm hơn cửa sổ phục hồi. Dung lượng kho cần ~31 full + WAL của 31 ngày — kiểm `pgbackrest info` hằng tháng: full cũ nhất phải ≥ 30 ngày (sau 31 ngày vận hành).

## Danh tính và quyền (tách ghi/đọc)

| Danh tính | Dùng bởi | Quyền |
|---|---|---|
| tiến trình `postgres` (archive-push, backup) | pgBackRest trong container DB | ghi volume kho pgBackRest |
| `pgbackrest-restore` | chỉ khi phục hồi | volume kho gắn **`:ro`** + mật khẩu mã hóa — không ghi được bản sao lưu |
| `backup-writer` (S3 thứ hai) | `objsync backup` | Read/Write/List bucket `agrigreen-backup` |
| `restore-reader` (S3 thứ hai) | `objsync restore`, `objsync verify` | Read/List — **không ghi** |
| `backup-admin` (S3 thứ hai) | chỉ `backup-s3-init` tạo bucket | quản trị |
| `agrigreen-app` (kho chính) | `objsync` đọc nguồn / ghi khi phục hồi | như ứng dụng |

Giới hạn Local/Dev: hành động `Write` của SeaweedFS gồm cả xóa, nên "backup-writer không xóa được" chỉ kiểm chứng được trên kho thật (production: không cấp `s3:DeleteObject`, bật object lock COMPLIANCE). Nguồn của `objsync backup` đang dùng danh tính ứng dụng `agrigreen-app`; production dùng một danh tính **chỉ đọc** riêng trên kho chính.

## Chạy ở Local/Dev (Docker)

```bash
sh scripts/gen-dev-secrets.sh          # .env cũ thiếu biến sao lưu → --force rồi down -v
```

```bash
docker volume create agrigreen-backup-pgbackrest
docker volume create agrigreen-backup-objects
```

```bash
docker compose -f deploy/compose/docker-compose.yml -f deploy/compose/docker-compose.backup.yml --profile backup up -d --build --wait
```

Bộ lập lịch tự `stanza-create` và chạy full lúc 01:00 (hoặc chạy bù ngay khi khởi động sau giờ đó). Xem kết quả và chạy tay ngoài lịch:

```bash
docker compose -f deploy/compose/docker-compose.yml -f deploy/compose/docker-compose.backup.yml exec -T postgres cat /var/lib/agrigreen-metrics/backup.prom
```

```bash
docker compose -f deploy/compose/docker-compose.yml -f deploy/compose/docker-compose.backup.yml exec -T postgres pgbackrest --stanza=agrigreen --type=full backup
```

```bash
docker compose -f deploy/compose/docker-compose.yml -f deploy/compose/docker-compose.backup.yml exec -T postgres pgbackrest --stanza=agrigreen info
```

### Kho đối tượng

Từ máy có Go, biến lấy từ `deploy/compose/.env` (không in ra màn hình, không dán vào ticket):

```bash
AG_S3_ENDPOINT=127.0.0.1:9000 AG_S3_BUCKET=agrigreen AG_S3_ACCESS_KEY=agrigreen-app AG_S3_SECRET_KEY="$S3_APP_SECRET_KEY" AG_S3_USE_TLS=false \
AG_BACKUP_S3_ENDPOINT=127.0.0.1:9100 AG_BACKUP_S3_BUCKET=agrigreen-backup AG_BACKUP_S3_ACCESS_KEY=backup-writer AG_BACKUP_S3_SECRET_KEY="$S3_BACKUP_WRITER_SECRET" AG_BACKUP_S3_USE_TLS=false \
  go run ./cmd/objsync backup -label pf -metrics-file /đường/dẫn/textfile/objsync.prom
```

Kết quả là JSON: `copied`, `skipped` (đã có cùng băm — gia tăng), `count`, `manifest_key`. Chạy lại an toàn. `-dst-prefix backups/` khi buộc phải dùng chung bucket. `-metrics-file` ghi `agrigreen_objsync_last_run_success` cho cảnh báo. Phục hồi dùng `restore-reader`: `objsync restore -manifest latest` (chép về kho chính rồi kiểm SHA-256 từng đối tượng), `objsync verify` chỉ kiểm. Mã thoát 2 khi kiểm phát hiện thiếu/hỏng.

Compose chưa lập lịch `objsync` (cần credential kho chính và kho sao lưu ngoài container DB). Ở máy chủ thật, đặt một cron/systemd timer 01:30 chạy lệnh trên với biến từ kho bí mật của máy chủ.

## Khi lỗi

- **`SaoLuuThatBai` / `SaoLuuQuaHan`:** xem log `docker compose … logs postgres | grep agrigreen-backup-scheduler` và `pgbackrest --stanza=agrigreen info`. Thường do sai `PGBACKREST_CIPHER_PASS`, đầy đĩa kho, hoặc `check` không thấy WAL lưu trữ. Sửa nguyên nhân rồi chạy tay một bản full (lệnh trên); bộ lập lịch cũng tự thử lại sau 30 phút.
- **`BoLapLichSaoLuuNgung`:** container `postgres` không chạy bộ lập lịch (thiếu/sai `AG_BACKUP_SCHEDULE_AT`, image cũ). Tạo lại container với image mới; trong lúc chờ, chạy tay một bản full.
- **`LuuTruWALLoi`** (`archive-push` lỗi, `pg_stat_archiver.failed_count` tăng): WAL tích tụ trong `pg_wal` và điểm phục hồi không tiến — xử lý trước khi đầy đĩa. Thường do chưa `stanza-create` hoặc sai `PGBACKREST_CIPHER_PASS`.
- `objsync` báo `nội dung nguồn không khớp băm khai báo`: đối tượng ở kho chính hỏng. **Không** chép đè. Xử lý như sự cố P1, đối chiếu bản sao lưu cũ.
- `objsync` báo `ErrExists`: kho sao lưu đã có cùng khóa khác nội dung — dấu hiệu bị sửa. Không xóa; báo an ninh.
