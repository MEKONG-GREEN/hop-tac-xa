#!/usr/bin/env bash
# Diễn tập phục hồi PostgreSQL (AH-40 AC2): đo RPO/RTO thật và ghi biên bản. Runbook: docs/runbooks/restore-drill.md.
#
#   bash scripts/restore-drill.sh
#
# Chạy trên máy/runner SẠCH có Docker + Go (workflow .github/workflows/restore-drill.yml). Kịch bản XÓA volume dữ
# liệu của dự án compose "agrigreen-drill" và ghi vào kho pgBackRest external agrigreen-backup-pgbackrest; ngoài CI
# phải đặt AG_DRILL_CONFIRM=xoa-moi-truong-dien-tap và chưa có kho sao lưu đó (không đè kho của môi trường dev).
#
# Các bước:
#   1. Dựng postgres + pgBackRest (docker-compose.backup.yml), bootstrap + migration, dữ liệu mẫu (sổ chuỗi băm
#      pf_coop.location_access + bảng drill.sample).
#   2. Bộ lập lịch trong container chạy sao lưu full (đặt giờ lịch = bây giờ) — đúng đường chạy production.
#   3. Ghi thêm SAU sao lưu, ép lưu trữ WAL → phải phục hồi đủ. Chụp dấu vân tay mọi bảng (số dòng + băm nội dung).
#   4. Ghi "canary" mỗi 2 giây rồi SỰ CỐ: kill -9 postgres, xóa volume dữ liệu.
#   5. Phục hồi trên volume sạch (pgbackrest restore, kho gắn chỉ đọc) + phát lại WAL tới điểm cuối, khởi động.
#   6. Đối chiếu dấu vân tay, migrate verify + verify-chains; RPO = sự cố − canary cuối còn lại; RTO = sự cố → DB
#      nhận kết nối ghi. Biên bản JSON + Markdown ở AG_DRILL_OUT (mặc định drill-report/).
# Ngưỡng (AH-40): RPO < 3600 giây, RTO < 7200 giây. Sai một điều kiện → mã thoát 1.
set -euo pipefail

root=$(cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"
out=${AG_DRILL_OUT:-$root/drill-report}
rows=${AG_DRILL_ROWS:-200000}
canary_seconds=${AG_DRILL_CANARY_SECONDS:-150}
rpo_target=3600
rto_target=7200
project=agrigreen-drill
db=ag_pf
C=(docker compose -p "$project" -f deploy/compose/docker-compose.yml -f deploy/compose/docker-compose.backup.yml)

log() { printf '[diễn tập %s] %s\n' "$(date -u +%H:%M:%S)" "$*" >&2; }
die() { log "LỖI: $*"; exit 1; }

if [ "${CI:-}" != true ]; then
    [ "${AG_DRILL_CONFIRM:-}" = xoa-moi-truong-dien-tap ] || die "ngoài CI phải đặt AG_DRILL_CONFIRM=xoa-moi-truong-dien-tap (kịch bản xóa dữ liệu của dự án $project)"
    if docker volume inspect agrigreen-backup-pgbackrest >/dev/null 2>&1; then
        die "đã có volume agrigreen-backup-pgbackrest — không diễn tập đè kho sao lưu của môi trường dev; dùng máy sạch"
    fi
fi
command -v jq >/dev/null || die "cần jq"
mkdir -p "$out"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

[ -f deploy/compose/.env ] || sh scripts/gen-dev-secrets.sh >/dev/null
set -a
# shellcheck disable=SC1091
. deploy/compose/.env
set +a
docker volume create agrigreen-backup-pgbackrest >/dev/null
docker volume create agrigreen-backup-objects >/dev/null

psql_db() { "${C[@]}" exec -T postgres psql -XAtq -v ON_ERROR_STOP=1 -U postgres -d "$1" "${@:2}"; }
now() { date +%s.%N; }
secs() { awk -v a="$1" -v b="$2" 'BEGIN { printf "%.1f", b - a }'; }

wait_writable() { # chờ DB nhận kết nối ghi (đã thoát phục hồi)
    for _ in $(seq 1 600); do
        if [ "$(psql_db postgres -c 'select not pg_is_in_recovery()' 2>/dev/null)" = t ]; then return 0; fi
        sleep 1
    done
    die "postgres không sẵn sàng ghi sau 10 phút"
}

wait_archived() { # <tệp WAL>: chờ pg_stat_archiver lưu trữ tới tệp này
    for _ in $(seq 1 180); do
        if [ "$(psql_db postgres -c "select coalesce(last_archived_wal >= '$1', false) from pg_stat_archiver")" = t ]; then return 0; fi
        sleep 1
    done
    die "WAL $1 chưa được lưu trữ sau 3 phút (archive_command?)"
}

# Dấu vân tay mọi bảng thường của mọi database ứng dụng: số dòng + md5 nội dung (không gồm drill.canary).
fingerprint() {
    local dbs
    dbs=$(psql_db postgres -c "select datname from pg_database where not datistemplate and datname <> 'postgres' order by 1")
    for d in $dbs; do
        psql_db "$d" -F $'\t' -c "
select current_database() || '.' || n.nspname || '.' || c.relname,
       (xpath('/row/c/text()', x))[1]::text, (xpath('/row/h/text()', x))[1]::text
  from pg_class c join pg_namespace n on n.oid = c.relnamespace,
  lateral query_to_xml(format('select count(*) as c, coalesce(md5(string_agg(md5(t::text), '''' order by md5(t::text))), ''-'') as h from only %I.%I t',
                              n.nspname, c.relname), false, true, '') x
 where c.relkind = 'r' and n.nspname not in ('pg_catalog', 'information_schema') and n.nspname !~ '^pg_toast'
   and not (n.nspname = 'drill' and c.relname = 'canary')
 order by 1"
    done
}

migrate() {
    AG_PG_ADMIN_URL="postgres://postgres:${PG_SUPERUSER_PASSWORD}@127.0.0.1:5432/postgres?sslmode=disable" \
        AG_DB_URL="postgres://127.0.0.1:5432/?sslmode=disable" "$work/migrate" "$@"
}

# --- 1. Môi trường + dữ liệu mẫu -----------------------------------------------------------------------------------
log "dọn dự án $project cũ (nếu có)"
"${C[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
go build -o "$work/migrate" ./cmd/migrate
log "dựng postgres + pgBackRest (lịch tắt)"
AG_BACKUP_SCHEDULE_AT='' "${C[@]}" up -d --build --wait postgres
migrate bootstrap >/dev/null
migrate up >/dev/null
migrate maintain >/dev/null
log "dữ liệu mẫu: $rows dòng drill.sample + sổ location_access 20 luồng × 10 dòng"
psql_db "$db" <<SQL
create schema drill;
create table drill.sample (id bigint primary key, payload text not null, created_at timestamptz not null default now());
create table drill.canary (id bigserial primary key, written_at timestamptz not null);
insert into drill.sample (id, payload) select g, md5(g::text) from generate_series(1, $rows) g;
create function drill.ledger_rows(per_stream int, tag text) returns void language sql as \$\$
  insert into pf_coop.location_access (id, tenant_id, stream_key, seq, season_ref, cooperative_ref, household_ref, purpose,
    point_count, event_time, actor_ref, idem_key, rule_version, prev_hash, row_hash)
  select gen_random_uuid(), s.tenant, 'location_access:' || s.season, 0, s.season, s.coop, s.household, 'season_locations',
         i % 5, now(), s.actor, tag || '-' || s.n || '-' || i, 'drill', '\x', '\x'
    from (select n, md5('t')::uuid tenant, md5('s' || n)::uuid season, md5('c')::uuid coop, md5('h' || n)::uuid household,
                 md5('a')::uuid actor from generate_series(1, 20) n) s, generate_series(1, per_stream) i
   order by s.n, i
\$\$;
select drill.ledger_rows(10, 'seed');
SQL

# --- 2. Sao lưu full do bộ lập lịch chạy -----------------------------------------------------------------------------
at=$(TZ=ICT-7 date +%H:%M)
log "bật lịch sao lưu lúc $at (giờ VN) — bộ lập lịch chạy bù ngay"
AG_BACKUP_SCHEDULE_AT=$at "${C[@]}" up -d --wait postgres
backup_ok=""
for _ in $(seq 1 180); do
    m=$("${C[@]}" exec -T postgres cat /var/lib/agrigreen-metrics/backup.prom 2>/dev/null || true)
    case "$m" in
        *"agrigreen_backup_last_run_success 1"*) backup_ok=1; break ;;
        *"agrigreen_backup_last_run_success 0"*) "${C[@]}" logs postgres | tail -50 >&2; die "sao lưu theo lịch thất bại" ;;
    esac
    sleep 5
done
[ -n "$backup_ok" ] || { "${C[@]}" logs postgres | tail -50 >&2; die "sao lưu theo lịch chưa xong sau 15 phút"; }
backup_duration=$(sed -n 's/^agrigreen_backup_last_duration_seconds //p' <<<"$m")
"${C[@]}" exec -T postgres pgbackrest --stanza=agrigreen --output=json info >"$work/info.json"
backup_label=$(jq -r '.[0].backup[-1].label' "$work/info.json")
backup_type=$(jq -r '.[0].backup[-1].type' "$work/info.json")
backup_size=$(jq -r '.[0].backup[-1].info.size' "$work/info.json")
backup_repo_size=$(jq -r '.[0].backup[-1].info.repository.size' "$work/info.json")
[ "$backup_type" = full ] || die "bản sao lưu gần nhất không phải full: $backup_type"
log "sao lưu $backup_label ($backup_type) xong sau ${backup_duration}s"
# Chỉ số thời gian giữ (retention.prom) bộ lập lịch ghi ngay sau bản thành công phải khớp `pgbackrest info`.
retention=""
for _ in $(seq 1 24); do
    retention=$("${C[@]}" exec -T postgres cat /var/lib/agrigreen-metrics/retention.prom 2>/dev/null || true)
    case "$retention" in *"agrigreen_backup_info_up 1"*) break ;; esac
    sleep 5
done
retention_count=$(sed -n 's/^agrigreen_backup_full_count //p' <<<"$retention")
retention_oldest=$(sed -n 's/^agrigreen_backup_oldest_full_timestamp_seconds //p' <<<"$retention")
retention_since=$(sed -n 's/^agrigreen_backup_repo_since_timestamp_seconds //p' <<<"$retention")
info_count=$(jq '[.[0].backup[] | select(.type == "full")] | length' "$work/info.json")
info_oldest=$(jq '[.[0].backup[] | select(.type == "full") | .timestamp.stop] | min' "$work/info.json")
[ "$retention_count" = "$info_count" ] && [ "$retention_oldest" = "$info_oldest" ] && [ "$retention_since" = "$info_oldest" ] ||
    die "chỉ số thời gian giữ lệch pgbackrest info (full $retention_count/$info_count, cũ nhất $retention_oldest/$info_oldest, kho từ $retention_since): $retention"
log "chỉ số thời gian giữ khớp pgbackrest info: $info_count full, cũ nhất $info_oldest"

# --- 3. Ghi sau sao lưu + ép lưu trữ WAL ----------------------------------------------------------------------------
psql_db "$db" -c "select drill.ledger_rows(5, 'after'); insert into drill.sample (id, payload) select g, md5(g::text) from generate_series($rows + 1, $rows + 1000) g;" >/dev/null
wal=$(psql_db postgres -c "select pg_walfile_name(pg_switch_wal())")
wait_archived "$wal"
fingerprint >"$work/before.tsv"
log "đã chụp dấu vân tay $(wc -l <"$work/before.tsv") bảng; WAL $wal đã lưu trữ"

# --- 4. Canary rồi sự cố --------------------------------------------------------------------------------------------
log "ghi canary trong ${canary_seconds}s"
end=$(($(date +%s) + canary_seconds))
written=0
while [ "$(date +%s)" -lt "$end" ]; do
    psql_db "$db" -c "insert into drill.canary (written_at) values (clock_timestamp())" >/dev/null
    written=$((written + 1))
    sleep 2
done
last_written=$(psql_db "$db" -c "select extract(epoch from max(written_at)) from drill.canary")
t_incident=$(now)
log "SỰ CỐ: kill -9 postgres, xóa volume dữ liệu"
"${C[@]}" kill -s SIGKILL postgres >/dev/null
"${C[@]}" rm -f postgres >/dev/null
docker volume rm "${project}_pgdata" >/dev/null

# --- 5. Phục hồi --------------------------------------------------------------------------------------------------
t_restore=$(now)
"${C[@]}" --profile restore run --rm pgbackrest-restore
t_restored=$(now)
AG_BACKUP_SCHEDULE_AT='' "${C[@]}" up -d --wait postgres
wait_writable
t_up=$(now)
log "DB nhận ghi sau $(secs "$t_incident" "$t_up")s kể từ sự cố"

# --- 6. Kiểm ------------------------------------------------------------------------------------------------------
fingerprint >"$work/after.tsv"
mismatch=$(diff "$work/before.tsv" "$work/after.tsv" | grep -c '^[<>]' || true)
diff "$work/before.tsv" "$work/after.tsv" | head -20 >&2 || true
tables=$(wc -l <"$work/before.tsv")
total_rows=$(awk -F'\t' '{ s += $2 } END { print s + 0 }' "$work/before.tsv")
recovered=$(psql_db "$db" -c "select count(*) from drill.canary")
last_recovered=$(psql_db "$db" -c "select coalesce(extract(epoch from max(written_at)), 0) from drill.canary")
verify_ok=true
migrate verify >"$work/verify.log" 2>&1 || verify_ok=false
chains_ok=true
migrate verify-chains >"$work/chains.log" 2>&1 || chains_ok=false
rpo=$(secs "$last_recovered" "$t_incident")
rto=$(secs "$t_incident" "$t_up")
restore_seconds=$(secs "$t_restore" "$t_restored")
pass=true
reasons=()
[ "$mismatch" -eq 0 ] || { pass=false; reasons+=("dữ liệu đã lưu trữ lệch sau phục hồi ($mismatch dòng diff)"); }
[ "$recovered" -gt 0 ] || { pass=false; reasons+=("không phục hồi được canary nào"); }
[ "$verify_ok" = true ] || { pass=false; reasons+=("migrate verify thất bại"); }
[ "$chains_ok" = true ] || { pass=false; reasons+=("verify-chains phát hiện chuỗi đứt"); }
awk -v v="$rpo" -v t="$rpo_target" 'BEGIN { exit !(v < t) }' || { pass=false; reasons+=("RPO ${rpo}s ≥ ${rpo_target}s"); }
awk -v v="$rto" -v t="$rto_target" 'BEGIN { exit !(v < t) }' || { pass=false; reasons+=("RTO ${rto}s ≥ ${rto_target}s"); }

stamp=$(date -u +%Y-%m-%dT%H:%M:%SZ)
sha=$(git rev-parse --short HEAD 2>/dev/null || echo unknown)
jq -n --arg at "$stamp" --arg sha "$sha" --arg label "$backup_label" --argjson bdur "${backup_duration:-0}" \
    --argjson bsize "$backup_size" --argjson brepo "$backup_repo_size" --argjson fulls "$info_count" --argjson tables "$tables" --argjson rows "$total_rows" \
    --argjson mismatch "$mismatch" --argjson written "$written" --argjson recovered "$recovered" \
    --argjson rpo "$rpo" --argjson rto "$rto" --argjson restore "$restore_seconds" \
    --argjson verify "$verify_ok" --argjson chains "$chains_ok" --argjson pass "$pass" \
    --arg reasons "$(IFS='; '; echo "${reasons[*]:-}")" \
    '{drill_at: $at, git_sha: $sha, targets: {rpo_seconds: 3600, rto_seconds: 7200},
      backup: {label: $label, type: "full", scheduled: true, duration_seconds: $bdur, size_bytes: $bsize, repo_size_bytes: $brepo,
               retention_metrics: {full_count: $fulls, matches_info: true}},
      data: {tables: $tables, rows: $rows, fingerprint_mismatches: $mismatch, canary_written: $written, canary_recovered: $recovered},
      checks: {migrate_verify: $verify, verify_chains: $chains},
      rpo_seconds: $rpo, rto_seconds: $rto, restore_seconds: $restore, pass: $pass, failure: $reasons}' >"$out/restore-drill.json"
verdict=$([ "$pass" = true ] && echo "ĐẠT" || echo "KHÔNG ĐẠT")
cat >"$out/restore-drill.md" <<MD
# Biên bản diễn tập phục hồi — $stamp

Kết luận: **$verdict** (ngưỡng AH-40: RPO < 1 giờ, RTO < 2 giờ). Mã nguồn: \`$sha\`. Môi trường: runner CI, Docker Compose
(\`docker-compose.backup.yml\`), dữ liệu mẫu, không có dữ liệu thật.

| Chỉ số | Kết quả | Ngưỡng |
|---|---|---|
| RPO (sự cố → giao dịch cuối còn lại) | ${rpo} giây | < 3600 giây |
| RTO (sự cố → DB nhận ghi) | ${rto} giây | < 7200 giây |
| Thời gian \`pgbackrest restore\` | ${restore_seconds} giây | — |
| Sao lưu full theo lịch | \`$backup_label\`, ${backup_duration:-?} giây, $backup_size byte (kho $backup_repo_size byte) | hằng ngày 01:00 |
| Chỉ số thời gian giữ (\`retention.prom\`) | $info_count full, khớp \`pgbackrest info\` | khớp |
| Bảng / dòng đã đối chiếu | $tables / $total_rows | — |
| Lệch dấu vân tay sau phục hồi | $mismatch | 0 |
| Canary ghi / còn lại | $written / $recovered | > 0 |
| \`migrate verify\` | $verify_ok | true |
| \`migrate verify-chains\` | $chains_ok | true |

${reasons[*]:+Lý do không đạt: $(IFS='; '; echo "${reasons[*]}")}

Ghi chú: dữ liệu ghi trong khoảng \`archive_timeout\` (60 giây) trước sự cố có thể mất nếu đoạn WAL chưa được lưu trữ —
đó là phần RPO đo được. Biên bản quý ở môi trường thật lập theo docs/runbooks/restore-drill.md.
MD
cat "$out/restore-drill.md"
"${C[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
[ "$pass" = true ] || die "diễn tập KHÔNG ĐẠT: ${reasons[*]}"
log "diễn tập ĐẠT"
