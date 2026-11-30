#!/bin/sh
# Lịch sao lưu pgBackRest (AH-40 AC1) chạy nền trong container postgres khi có AG_BACKUP_SCHEDULE_AT.
#
#   AG_BACKUP_SCHEDULE_AT   giờ chạy full hằng ngày, HH:MM theo AG_BACKUP_TZ (vd 01:00)
#   AG_BACKUP_TZ            múi giờ POSIX, mặc định ICT-7 (giờ Việt Nam, không cần tzdata, không có giờ mùa hè)
#   AG_BACKUP_METRICS_DIR   thư mục tệp chỉ số Prometheus (textfile node-exporter), mặc định /var/lib/agrigreen-metrics
#   AG_BACKUP_RETRY_SECONDS chờ trước khi thử lại sau lần lỗi, mặc định 1800
#
# Mỗi phút: ghi chỉ số lưu trữ WAL (pg_stat_archiver) và nhịp sống của bộ lập lịch. Tới giờ (hoặc bù khi container
# khởi động sau giờ mà hôm nay chưa có bản thành công): stanza-create (idempotent) → full backup → check. Kết quả ghi
# vào backup.prom; mốc thành công cuối giữ qua khởi động lại. Không in bí mật (mật khẩu kho chỉ ở biến môi trường).
set -u
umask 022

tz=${AG_BACKUP_TZ:-ICT-7}
at=${AG_BACKUP_SCHEDULE_AT:-}
dir=${AG_BACKUP_METRICS_DIR:-/var/lib/agrigreen-metrics}
retry=${AG_BACKUP_RETRY_SECONDS:-1800}
stanza=agrigreen
state="$dir/.backup-state"

log() { echo "agrigreen-backup-scheduler: $*" >&2; }

# write <tệp> <nội dung>: ghi tệp tạm rồi đổi tên — exporter không đọc tệp dở.
write() {
    tmp="$dir/.$1.$$"
    printf '%s' "$2" >"$tmp" && chmod 0644 "$tmp" && mv -f "$tmp" "$dir/$1"
}

gauge() { printf '# HELP %s %s\n# TYPE %s gauge\n%s %s\n' "$1" "$2" "$1" "$1" "$3"; }

case "$at" in
    [0-1][0-9]:[0-5][0-9] | 2[0-3]:[0-5][0-9]) ;;
    *)
        log "AG_BACKUP_SCHEDULE_AT không hợp lệ ('$at', cần HH:MM) — KHÔNG sao lưu theo lịch"
        mkdir -p "$dir" 2>/dev/null && write scheduler.prom "$(gauge agrigreen_backup_scheduler_config_valid 'Cấu hình lịch hợp lệ.' 0)"
        exit 78
        ;;
esac
mkdir -p "$dir" || { log "không tạo được $dir"; exit 73; }
at_num=$(echo "$at" | tr -d :)

# Trạng thái chỉ đọc như dữ liệu (không source): số giây và ngày YYYY-MM-DD.
last_success=$(sed -n 's/^last_success=\([0-9][0-9]*\)$/\1/p' "$state" 2>/dev/null)
last_day=$(sed -n 's/^last_day=\([0-9-]*\)$/\1/p' "$state" 2>/dev/null)
: "${last_success:=0}"
next_try=0

wal_metrics() {
    row=$(psql -XAtq -h /var/run/postgresql -U "${POSTGRES_USER:-postgres}" -d postgres -F ' ' -c \
        "select archived_count, failed_count, coalesce(extract(epoch from last_archived_time)::bigint, 0),
                coalesce(extract(epoch from last_failed_time)::bigint, 0) from pg_stat_archiver" 2>/dev/null)
    if [ -z "$row" ]; then
        write wal.prom "$(gauge agrigreen_wal_stats_up 'Đọc được pg_stat_archiver.' 0)"
        return
    fi
    set -- $row
    write wal.prom "$(gauge agrigreen_wal_stats_up 'Đọc được pg_stat_archiver.' 1)
$(gauge agrigreen_wal_archived_count 'Số tệp WAL đã lưu trữ (từ lần đặt lại thống kê).' "$1")
$(gauge agrigreen_wal_failed_count 'Số lần lưu trữ WAL thất bại.' "$2")
$(gauge agrigreen_wal_last_archived_timestamp_seconds 'Mốc lưu trữ WAL thành công gần nhất.' "$3")
$(gauge agrigreen_wal_last_failed_timestamp_seconds 'Mốc lưu trữ WAL thất bại gần nhất.' "$4")
"
}

backup_metrics() { # <kết quả 0|1> <mốc chạy> <thời lượng>
    write backup.prom "$(gauge agrigreen_backup_last_run_success 'Lần sao lưu full gần nhất thành công (1) hay lỗi (0).' "$1")
$(gauge agrigreen_backup_last_run_timestamp_seconds 'Mốc lần sao lưu gần nhất.' "$2")
$(gauge agrigreen_backup_last_duration_seconds 'Thời lượng lần sao lưu gần nhất.' "$3")
$(gauge agrigreen_backup_last_success_timestamp_seconds 'Mốc sao lưu full thành công gần nhất (0 = chưa có).' "$last_success")
"
}

run_backup() {
    start=$(date +%s)
    log "bắt đầu sao lưu full ($(TZ=$tz date '+%F %H:%M') giờ VN)"
    if pgbackrest --stanza=$stanza stanza-create && pgbackrest --stanza=$stanza --type=full backup && pgbackrest --stanza=$stanza check; then
        end=$(date +%s)
        last_success=$end
        last_day=$(TZ=$tz date +%F)
        printf 'last_success=%s\nlast_day=%s\n' "$last_success" "$last_day" >"$state.tmp" && mv -f "$state.tmp" "$state"
        backup_metrics 1 "$start" $((end - start))
        log "sao lưu full xong sau $((end - start)) giây"
    else
        end=$(date +%s)
        next_try=$((end + retry))
        backup_metrics 0 "$start" $((end - start))
        log "sao lưu LỖI — thử lại sau $retry giây"
    fi
}

# Chờ máy chủ thật (TCP): máy chủ tạm của docker-entrypoint khi khởi tạo chỉ nghe socket.
until pg_isready -q -h 127.0.0.1 -U "${POSTGRES_USER:-postgres}"; do sleep 5; done
log "lịch sao lưu full hằng ngày $at ($tz); chỉ số ở $dir"
# Khởi động lại: dựng lại tệp chỉ số chỉ khi chưa có (giữ kết quả lỗi của lần chạy trước nếu có).
[ "$last_success" -gt 0 ] && [ ! -e "$dir/backup.prom" ] && backup_metrics 1 "$last_success" 0

while :; do
    now=$(date +%s)
    write scheduler.prom "$(gauge agrigreen_backup_scheduler_config_valid 'Cấu hình lịch hợp lệ.' 1)
$(gauge agrigreen_backup_scheduler_heartbeat_timestamp_seconds 'Nhịp sống của bộ lập lịch sao lưu.' "$now")
"
    wal_metrics
    today=$(TZ=$tz date +%F)
    hm=$(TZ=$tz date +%H%M)
    if [ "$last_day" != "$today" ] && [ "$hm" -ge "$at_num" ] && [ "$now" -ge "$next_try" ]; then
        run_backup
    fi
    sleep 60
done
