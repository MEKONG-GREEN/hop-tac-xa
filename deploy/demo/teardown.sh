#!/usr/bin/env bash
# Gỡ máy demo App HTX (docker compose project "htx-demo" của deploy/demo) khỏi server để dựng lại từ đầu.
#
# MẶC ĐỊNH CHỈ LIỆT KÊ, không xoá gì. Thêm --yes để thực hiện; khi đó bắt buộc chọn --backup DIR hoặc --no-backup.
#
#   sudo bash deploy/demo/teardown.sh                                   # xem sẽ xoá gì
#   sudo bash deploy/demo/teardown.sh --dir ~/hop-tac-xa-demo \
#        --backup /root/htx-demo-backup --yes                           # sao lưu rồi xoá sạch
#
# Tìm tài nguyên theo nhãn com.docker.compose.project (và tiền tố tên "<project>_"), nên chạy được cả khi thư mục
# repo trên server đã mất. Không đụng tới: Docker Engine, image/volume/container của project khác, DNS, tường lửa.
#
# Tuỳ chọn:
#   --project NAME        tên compose project (mặc định htx-demo — khoá "name:" trong deploy/demo/docker-compose.demo.yml)
#   --dir PATH            thư mục clone repo trên server; được sao lưu (nếu có --backup) rồi XOÁ sau cùng
#   --backup DIR          trước khi xoá: pg_dumpall (gồm DB keycloak), tar volume objects; với --dir thêm tar cả
#                         thư mục deploy/ (.env, override riêng của máy như docker-compose.server.yml, realm sinh ra,
#                         .certs), tệp chưa track ngoài deploy/, git status/diff và bản chép .env
#   --no-backup           xác nhận xoá không sao lưu (mất toàn bộ dữ liệu demo, tài khoản Keycloak, khoá vault)
#   --keep-certs          giữ volume <project>_caddy_data (chứng thư Let's Encrypt) — tránh giới hạn cấp lại
#                         (5 chứng thư trùng tên miền mỗi tuần) khi dựng lại nhiều lần
#   --purge-images        xoá cả image của project (image tự build agrigreen/* và image kéo về đang dùng)
#   --prune-build-cache   docker builder prune -f (cache build của CẢ máy, không riêng project)
#   --yes                 thực hiện
set -euo pipefail

PROJECT=htx-demo
DIR=""
BACKUP=""
NO_BACKUP=0
KEEP_CERTS=0
PURGE_IMAGES=0
PRUNE_CACHE=0
YES=0

die() { echo "Lỗi: $*" >&2; exit 1; }
say() { printf '%s\n' "$*"; }

usage() { sed -n '2,/^set -euo/p' "$0" | sed '$d' | sed 's/^# \{0,1\}//'; exit "${1:-0}"; }

while [ $# -gt 0 ]; do
  case "$1" in
    --project) PROJECT=${2:?thiếu giá trị cho --project}; shift 2 ;;
    --dir) DIR=${2:?thiếu giá trị cho --dir}; shift 2 ;;
    --backup) BACKUP=${2:?thiếu giá trị cho --backup}; shift 2 ;;
    --no-backup) NO_BACKUP=1; shift ;;
    --keep-certs) KEEP_CERTS=1; shift ;;
    --purge-images) PURGE_IMAGES=1; shift ;;
    --prune-build-cache) PRUNE_CACHE=1; shift ;;
    --yes) YES=1; shift ;;
    -h|--help) usage 0 ;;
    *) echo "Tuỳ chọn không rõ: $1" >&2; usage 1 ;;
  esac
done

[[ "$PROJECT" =~ ^[a-z0-9][a-z0-9_-]*$ ]] || die "--project không hợp lệ: '$PROJECT'"
[ -n "$BACKUP" ] && [ "$NO_BACKUP" = 1 ] && die "chọn một: --backup DIR hoặc --no-backup"
if [ "$YES" = 1 ] && [ -z "$BACKUP" ] && [ "$NO_BACKUP" = 0 ]; then
  die "--yes cần kèm --backup DIR (khuyến nghị) hoặc --no-backup"
fi

command -v docker >/dev/null || die "không thấy lệnh docker"
docker info >/dev/null 2>&1 || die "không gọi được Docker daemon (chạy bằng sudo hoặc user thuộc nhóm docker)"

# Thư mục repo: chỉ chấp nhận đúng một clone hop-tac-xa có bộ tệp demo — tránh xoá nhầm.
if [ -n "$DIR" ]; then
  [ -d "$DIR" ] || die "--dir không tồn tại: $DIR"
  DIR=$(cd -- "$DIR" && pwd -P)
  case "$DIR" in /|/root|/home|/usr|/usr/*|/etc|/etc/*|/var|/opt|/srv) die "--dir quá rộng: $DIR" ;; esac
  [[ "$DIR" =~ ^/home/[^/]+$ ]] && die "--dir không được là thư mục home: $DIR"
  [ "$DIR" != "$(cd ~ && pwd -P)" ] || die "--dir không được là thư mục home"
  [ -f "$DIR/deploy/demo/docker-compose.demo.yml" ] && [ -f "$DIR/go.mod" ] \
    || die "$DIR không giống clone hop-tac-xa (thiếu deploy/demo/docker-compose.demo.yml hoặc go.mod)"
fi

LABEL="label=com.docker.compose.project=$PROJECT"
uniq_lines() { awk 'NF && !seen[$0]++'; }

mapfile -t CONTAINERS < <(docker ps -aq --filter "$LABEL" | uniq_lines)
mapfile -t VOLUMES < <({ docker volume ls -q --filter "$LABEL"; docker volume ls -q --filter "name=^${PROJECT}_"; } \
  | grep -E "^${PROJECT}_" | uniq_lines)
mapfile -t NETWORKS < <({ docker network ls --filter "$LABEL" --format '{{.Name}}'; \
  docker network ls --filter "name=^${PROJECT}_" --format '{{.Name}}'; } | grep -E "^${PROJECT}_" | uniq_lines)

KEPT_VOLUMES=()
if [ "$KEEP_CERTS" = 1 ]; then
  tmp=()
  for v in "${VOLUMES[@]}"; do
    if [ "$v" = "${PROJECT}_caddy_data" ]; then KEPT_VOLUMES+=("$v"); else tmp+=("$v"); fi
  done
  VOLUMES=("${tmp[@]}")
fi

# Cổng project đang mở ra máy (cả khi container đã dừng) — để kiểm lại sau khi xoá và tìm cấu hình proxy trỏ vào.
mapfile -t HOST_PORTS < <(for c in "${CONTAINERS[@]}"; do
  docker inspect --format '{{range $p, $b := .HostConfig.PortBindings}}{{range $b}}{{.HostIp}}:{{.HostPort}}{{"\n"}}{{end}}{{end}}' "$c"
done | sed 's/^:/0.0.0.0:/' | uniq_lines)
PROXY_REFS=()
for hp in "${HOST_PORTS[@]}"; do
  port=${hp##*:}
  for f in /etc/nginx/sites-enabled/* /etc/nginx/conf.d/*.conf /etc/caddy/Caddyfile; do
    [ -f "$f" ] && grep -qE "(127\.0\.0\.1|localhost|0\.0\.0\.0):${port}\b" "$f" 2>/dev/null && PROXY_REFS+=("$f → :$port")
  done
done

IMAGES=()
if [ "$PURGE_IMAGES" = 1 ]; then
  mapfile -t IMAGES < <({
    for c in "${CONTAINERS[@]}"; do docker inspect --format '{{.Config.Image}}' "$c"; done
    docker images --filter "$LABEL" --format '{{.Repository}}:{{.Tag}}'
    docker images --format '{{.Repository}}:{{.Tag}}' | grep -E '^agrigreen/[a-z0-9-]+:(dev|demo)$' || true
  } | grep -v '<none>' | uniq_lines)
fi

# ------------------------------------------------------------------ kế hoạch
say "== Gỡ máy demo: project '$PROJECT'"
if [ ${#CONTAINERS[@]} -eq 0 ] && [ ${#VOLUMES[@]} -eq 0 ] && [ ${#NETWORKS[@]} -eq 0 ]; then
  say "Không thấy container, volume hay network nào của project '$PROJECT'."
  others=$(docker ps -a --format '{{.Label "com.docker.compose.project"}}' | uniq_lines | tr '\n' ' ')
  [ -n "$others" ] && say "Các compose project đang có trên máy: $others(dùng --project <tên> nếu lần deploy trước đặt tên khác)."
fi
say "Container (${#CONTAINERS[@]}):"
for c in "${CONTAINERS[@]}"; do docker ps -a --filter "id=$c" --format '  {{.Names}}  [{{.Status}}]  {{.Image}}'; done
say "Volume (${#VOLUMES[@]}) — DỮ LIỆU MẤT VĨNH VIỄN nếu không sao lưu:"
for v in "${VOLUMES[@]}"; do say "  $v"; done
[ ${#KEPT_VOLUMES[@]} -gt 0 ] && say "Giữ lại (--keep-certs): ${KEPT_VOLUMES[*]}"
say "Network (${#NETWORKS[@]}):"
for n in "${NETWORKS[@]}"; do say "  $n"; done
if [ "$PURGE_IMAGES" = 1 ]; then
  say "Image (${#IMAGES[@]}) — image còn được container khác dùng sẽ được giữ:"
  for i in "${IMAGES[@]}"; do say "  $i"; done
fi
if [ ${#HOST_PORTS[@]} -gt 0 ]; then
  say "Cổng mở ra máy (sẽ trống sau khi xoá): ${HOST_PORTS[*]}"
fi
if [ ${#PROXY_REFS[@]} -gt 0 ]; then
  say "Cấu hình proxy ngoài Docker trỏ vào các cổng này — script KHÔNG đụng tới (giữ để dựng lại cùng cổng):"
  for r in "${PROXY_REFS[@]}"; do say "  $r"; done
fi
[ "$PRUNE_CACHE" = 1 ] && say "Cache build: docker builder prune -f (toàn máy)"
[ -n "$DIR" ] && say "Thư mục repo sẽ xoá: $DIR"
[ -n "$BACKUP" ] && say "Sao lưu trước vào: $BACKUP"

if [ "$YES" != 1 ]; then
  say ""
  say "Chưa xoá gì (chạy thử). Thêm --yes và --backup DIR (hoặc --no-backup) để thực hiện."
  exit 0
fi

# ------------------------------------------------------------------ sao lưu (lỗi → dừng trước khi xoá)
if [ -n "$BACKUP" ]; then
  umask 077
  stamp=$(date -u +%Y%m%dT%H%M%SZ)
  BK="$BACKUP/$PROJECT-$stamp"
  mkdir -p "$BK"
  say "== Sao lưu vào $BK"

  pg=$(docker ps -aq --filter "$LABEL" --filter "label=com.docker.compose.service=postgres" | head -n1)
  if [ -n "$pg" ]; then
    if [ "$(docker inspect --format '{{.State.Running}}' "$pg")" != true ]; then
      say "  khởi động tạm postgres để dump"; docker start "$pg" >/dev/null
    fi
    for _ in $(seq 1 60); do docker exec "$pg" pg_isready -h 127.0.0.1 -U postgres >/dev/null 2>&1 && break; sleep 2; done
    docker exec "$pg" pg_isready -h 127.0.0.1 -U postgres >/dev/null 2>&1 || die "postgres không sẵn sàng — chưa xoá gì"
    docker exec "$pg" pg_dumpall -U postgres | gzip > "$BK/postgres-all.sql.gz"
    gzip -t "$BK/postgres-all.sql.gz" && [ -s "$BK/postgres-all.sql.gz" ] || die "bản dump PostgreSQL hỏng — chưa xoá gì"
    say "  postgres-all.sql.gz ($(du -h "$BK/postgres-all.sql.gz" | cut -f1))"
    tar_image=$(docker inspect --format '{{.Config.Image}}' "$pg")
  else
    say "  không có container postgres — bỏ qua dump DB"
    tar_image=""
  fi

  if docker volume inspect "${PROJECT}_objects" >/dev/null 2>&1; then
    [ -n "$tar_image" ] || die "không có image để đóng gói volume objects — chưa xoá gì (dùng --no-backup nếu chấp nhận mất)"
    # Dừng seaweedfs trước (project sắp xoá): tệp đang ghi làm tar trả lỗi và bản sao không nhất quán.
    sw=$(docker ps -q --filter "$LABEL" --filter "label=com.docker.compose.service=seaweedfs")
    [ -n "$sw" ] && docker stop "$sw" >/dev/null && say "  đã dừng seaweedfs để đóng gói kho tệp"
    # --user 0: image postgres chạy bằng user postgres — không đọc được tệp của seaweedfs, không ghi được $BK (700).
    docker run --rm --user 0:0 --network none --entrypoint tar -v "${PROJECT}_objects:/data:ro" -v "$BK:/backup" "$tar_image" \
      czf /backup/objects.tgz -C /data .
    say "  objects.tgz ($(du -h "$BK/objects.tgz" | cut -f1))"
  fi

  if [ -n "$DIR" ]; then
    # Cả thư mục deploy/: giữ các tệp chỉ có trên máy (override cổng/proxy, realm sinh ra, chứng thư dev).
    tar czf "$BK/deploy-dir.tgz" -C "$DIR" deploy || die "không đóng gói được $DIR/deploy — chưa xoá gì"
    say "  deploy-dir.tgz ($(du -h "$BK/deploy-dir.tgz" | cut -f1)) — có bí mật, giữ kín"
    g() { git -c safe.directory="$DIR" -C "$DIR" "$@"; }
    if g rev-parse HEAD > "$BK/git-commit.txt" 2>/dev/null; then
      g describe --tags --always --dirty >> "$BK/git-commit.txt" 2>/dev/null || true
      g status --porcelain --ignored > "$BK/git-status.txt" 2>/dev/null || true
      g diff HEAD > "$BK/git-diff.patch" 2>/dev/null || true
      [ -s "$BK/git-diff.patch" ] && say "  git-diff.patch (repo trên máy có sửa tay so với commit)"
      mapfile -t untracked < <(g ls-files --others --exclude-standard | grep -v '^deploy/' || true)
      if [ ${#untracked[@]} -gt 0 ]; then
        printf '%s\n' "${untracked[@]}" | tar czf "$BK/untracked.tgz" -C "$DIR" -T - \
          || die "không đóng gói được tệp chưa track — chưa xoá gì"
        say "  untracked.tgz (${#untracked[@]} tệp chưa track ngoài deploy/)"
      fi
    else
      rm -f "$BK/git-commit.txt"
    fi
    for f in deploy/compose/.env deploy/demo/.env; do
      if [ -f "$DIR/$f" ]; then
        dest="$BK/$(echo "$f" | tr '/' '_')"
        cp -p "$DIR/$f" "$dest" && chmod 600 "$dest"
        say "  $(basename "$dest") (chứa bí mật — giữ kín)"
      fi
    done
  fi
  say "  Xong. Chép thư mục sao lưu ra ngoài server nếu cần giữ lâu."
fi

# ------------------------------------------------------------------ xoá
say "== Xoá"
if [ ${#CONTAINERS[@]} -gt 0 ]; then
  docker rm -f "${CONTAINERS[@]}" >/dev/null && say "  đã xoá ${#CONTAINERS[@]} container"
fi
for v in "${VOLUMES[@]}"; do
  docker volume rm "$v" >/dev/null && say "  đã xoá volume $v"
done
for n in "${NETWORKS[@]}"; do
  docker network rm "$n" >/dev/null 2>&1 && say "  đã xoá network $n" || say "  giữ network $n (còn container khác nối vào)"
done
for i in "${IMAGES[@]}"; do
  docker rmi "$i" >/dev/null 2>&1 && say "  đã xoá image $i" || say "  giữ image $i (đang được dùng hoặc đã xoá)"
done
if [ "$PRUNE_CACHE" = 1 ]; then
  docker builder prune -f >/dev/null && say "  đã dọn cache build"
fi
if [ -n "$DIR" ]; then
  rm -rf -- "$DIR" && say "  đã xoá thư mục $DIR"
fi

# ------------------------------------------------------------------ kiểm lại
say "== Kiểm lại"
left_c=$(docker ps -aq --filter "$LABEL" | wc -l)
left_v=$(docker volume ls -q --filter "name=^${PROJECT}_" | grep -cvxF "${PROJECT}_caddy_data" || true)
say "  container còn lại: $left_c; volume còn lại (trừ chứng thư giữ lại): $left_v"
if command -v ss >/dev/null; then
  for hp in "${HOST_PORTS[@]}"; do
    busy=$(ss -ltnH "( sport = :${hp##*:} )" 2>/dev/null || true)
    if [ -n "$busy" ]; then say "  cổng $hp vẫn có tiến trình nghe: $busy"; else say "  cổng $hp đã trống"; fi
  done
fi
say "Dựng lại bản mới: docs/runbooks/trien-khai-demo-htx.md mục 3 (clone tag mới → prepare.sh → compose.sh up)."
