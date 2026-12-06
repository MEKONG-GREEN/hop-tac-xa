#!/bin/sh
# shellcheck disable=SC2086 # mã container/volume/mạng cố ý tách theo khoảng trắng
# Gỡ máy demo App HTX (deploy/demo, docs/runbooks/trien-khai-demo-htx.md mục 10) khỏi VPS: container, volume
# (CSDL, tệp, chứng thư), mạng và image tự build của project compose. Tìm theo nhãn của Docker Compose nên vẫn
# chạy được khi đã mất .env hoặc thư mục mã.
#
#   sh deploy/demo/teardown.sh                  # chạy thử: chỉ liệt kê, không đổi gì
#   sh deploy/demo/teardown.sh --yes            # sao lưu rồi xóa (hỏi gõ lại tên project)
#
# Tùy chọn:
#   --yes               xóa thật (mặc định chỉ liệt kê)
#   --project TÊN       project compose (mặc định htx-demo)
#   --backup-dir THƯ_MỤC  nơi để bản sao lưu (mặc định $HOME/htx-demo-teardown-<thời điểm>)
#   --no-backup         không sao lưu — mất hẳn CSDL, tài khoản Keycloak, tệp, bí mật
#   --base-images       xóa thêm image nền đã kéo (keycloak, caddy, rabbitmq…) nếu không container nào còn dùng,
#                       và bộ đệm build của Docker
#   --purge-secrets     xóa deploy/compose/.env, deploy/demo/.env, deploy/demo/.generated/ của thư mục mã này
#
# Không đụng tới: Docker Engine, tường lửa (ufw), bản ghi DNS, cron sao lưu, thư mục mã — làm tay theo runbook.
set -eu

project=htx-demo
apply=0
backup=1
backup_dir=
base_images=0
purge_secrets=0

die() { echo "Lỗi: $*" >&2; exit 1; }

while [ $# -gt 0 ]; do
  case "$1" in
    --yes) apply=1 ;;
    --project) [ $# -ge 2 ] || die "--project cần tên"; project=$2; shift ;;
    --backup-dir) [ $# -ge 2 ] || die "--backup-dir cần thư mục"; backup_dir=$2; shift ;;
    --no-backup) backup=0 ;;
    --base-images) base_images=1 ;;
    --purge-secrets) purge_secrets=1 ;;
    -h|--help) sed -n '3,19p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) die "tùy chọn lạ: $1 (xem --help)" ;;
  esac
  shift
done

case "$project" in ''|*[!a-z0-9_-]*) die "tên project không hợp lệ: '$project'" ;; esac
command -v docker >/dev/null || die "không thấy lệnh docker"
docker info >/dev/null 2>&1 || die "không gọi được Docker daemon (chạy bằng sudo hoặc user thuộc nhóm docker)"

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
label="label=com.docker.compose.project=$project"
stamp=$(date +%Y%m%d-%H%M%S)
[ -n "$backup_dir" ] || backup_dir="${HOME:-/root}/$project-teardown-$stamp"

containers=$(docker ps -a -q --filter "$label")
volumes=$(docker volume ls -q --filter "$label")
networks=$(docker network ls -q --filter "$label")
# Image tự build của repo (agrigreen/*:dev, agrigreen/*:demo) — compose không gắn nhãn project cho image.
own_images=$(docker image ls --format '{{.Repository}}:{{.Tag}}' | grep '^agrigreen/' || true)
base_list="quay.io/keycloak/keycloak caddy rabbitmq valkey/valkey chrislusf/seaweedfs edoburu/pgbouncer
otel/opentelemetry-collector-contrib curlimages/curl amazon/aws-cli"
base_found=
if [ "$base_images" = 1 ]; then
  for repo in $base_list; do
    base_found="$base_found $(docker image ls --format '{{.Repository}}:{{.Tag}}' "$repo")"
  done
fi
secret_paths=
for p in "$root/deploy/compose/.env" "$root/deploy/demo/.env" "$root/deploy/demo/.generated"; do
  [ -e "$p" ] && secret_paths="$secret_paths $p"
done

# ------------------------------------------------------------------ liệt kê
echo "== Project compose: $project"
if [ -z "$containers$volumes$networks" ]; then
  echo "Không tìm thấy container, volume hay mạng nào của project '$project'."
  others=$(docker ps -a --format '{{.Label "com.docker.compose.project"}}' | sort -u | grep -v '^$' || true)
  [ -z "$others" ] || { echo "Các project compose đang có trên máy:"; echo "$others" | sed 's/^/  /'; echo "Chọn bằng --project TÊN."; }
fi
if [ -n "$containers" ]; then
  echo "-- Container:"
  docker ps -a --filter "$label" --format '  {{.Names}}  ({{.Image}}, {{.Status}})'
fi
if [ -n "$volumes" ]; then
  echo "-- Volume (dữ liệu sẽ mất):"
  for v in $volumes; do echo "  $v"; done
fi
if [ -n "$networks" ]; then
  echo "-- Mạng:"
  docker network ls --filter "$label" --format '  {{.Name}}'
fi
if [ -n "$own_images" ]; then
  echo "-- Image tự build:"
  echo "$own_images" | sed 's/^/  /'
fi
if [ -n "$(echo "$base_found" | tr -d ' ')" ]; then
  echo "-- Image nền (--base-images):"
  for i in $base_found; do echo "  $i"; done
fi
if [ "$purge_secrets" = 1 ] && [ -n "$secret_paths" ]; then
  echo "-- Bí mật và cấu hình sinh (--purge-secrets):"
  for p in $secret_paths; do echo "  $p"; done
fi
if [ "$backup" = 1 ]; then
  echo "-- Sao lưu trước khi xóa vào: $backup_dir"
else
  echo "-- KHÔNG sao lưu (--no-backup)"
fi

if [ "$apply" = 0 ]; then
  echo
  echo "Chạy thử: chưa xóa gì. Thêm --yes để thực hiện."
  exit 0
fi
[ -n "$containers$volumes$networks$own_images$(echo "$base_found" | tr -d ' ')" ] \
  || { [ "$purge_secrets" = 1 ] && [ -n "$secret_paths" ]; } \
  || { echo "Không có gì để xóa."; exit 0; }

# ------------------------------------------------------------------ xác nhận
echo
echo "Thao tác này XÓA VĨNH VIỄN dữ liệu của máy demo (CSDL, tài khoản Keycloak, tệp, chứng thư)."
[ -r /dev/tty ] || die "cần terminal để xác nhận"
printf 'Gõ lại tên project (%s) để xác nhận: ' "$project" > /dev/tty
read -r answer < /dev/tty
[ "$answer" = "$project" ] || die "không khớp — đã hủy, chưa xóa gì"

# ------------------------------------------------------------------ sao lưu
if [ "$backup" = 1 ]; then
  umask 077
  mkdir -p "$backup_dir"
  echo "== Sao lưu vào $backup_dir"

  pg=$(docker ps -a -q --filter "$label" --filter "label=com.docker.compose.service=postgres" | head -n1)
  if [ -n "$pg" ]; then
    [ "$(docker inspect -f '{{.State.Running}}' "$pg")" = true ] || { echo "Khởi động postgres để dump…"; docker start "$pg" >/dev/null; sleep 5; }
    tries=0
    until docker exec "$pg" pg_isready -U postgres >/dev/null 2>&1; do
      tries=$((tries + 1)); [ "$tries" -lt 30 ] || die "postgres không sẵn sàng — đã dừng, chưa xóa gì"; sleep 2
    done
    echo "pg_dumpall…"
    docker exec "$pg" pg_dumpall -U postgres > "$backup_dir/pg_dumpall.sql" \
      || die "pg_dumpall lỗi — đã dừng, chưa xóa gì"
    [ -s "$backup_dir/pg_dumpall.sql" ] || die "bản dump rỗng — đã dừng, chưa xóa gì"
    gzip "$backup_dir/pg_dumpall.sql"
    gzip -t "$backup_dir/pg_dumpall.sql.gz" || die "bản dump hỏng — đã dừng, chưa xóa gì"
    tar_image=$(docker inspect -f '{{.Config.Image}}' "$pg")
  else
    echo "Không có container postgres — bỏ qua pg_dumpall."
    tar_image=
  fi

  # Dừng hết rồi mới chép volume, để bản chép nhất quán.
  [ -z "$containers" ] || { echo "Dừng container…"; docker stop $containers >/dev/null; }
  [ -n "$tar_image" ] || tar_image=$(docker ps -a --filter "$label" --format '{{.Image}}' | head -n1)
  if [ -n "$volumes" ]; then
    [ -n "$tar_image" ] || tar_image=alpine:3
    for v in $volumes; do
      echo "Chép volume $v…"
      docker run --rm --network none --entrypoint tar -v "$v:/v:ro" -v "$backup_dir:/b" "$tar_image" \
        czf "/b/volume-$v.tar.gz" -C /v . || die "chép volume $v lỗi — đã dừng, chưa xóa gì"
    done
  fi

  for p in $secret_paths; do
    cp -R "$p" "$backup_dir/$(echo "${p#"$root"/}" | tr '/' '_')"
  done

  docker ps -a --filter "$label" --format '{{.Names}} {{.Image}}' > "$backup_dir/containers.txt"
  (cd "$backup_dir" && find . -type f -exec sha256sum {} + > "../.$(basename "$backup_dir").sums" && mv "../.$(basename "$backup_dir").sums" SHA256SUMS)
  echo "Đã sao lưu ($(du -sh "$backup_dir" | cut -f1)). Thư mục có BÍ MẬT (khóa kho định danh AG_VAULT_KEK…):"
  echo "chép ra ngoài máy, cất vào két, rồi xóa khỏi VPS."
fi

# ------------------------------------------------------------------ xóa
echo "== Xóa"
[ -z "$containers" ] || { echo "Container…"; docker rm -f $containers >/dev/null; }
[ -z "$volumes" ] || { echo "Volume…"; docker volume rm $volumes >/dev/null; }
[ -z "$networks" ] || { echo "Mạng…"; docker network rm $networks >/dev/null; }

remove_images() {
  for i in "$@"; do
    if docker image rm "$i" >/dev/null 2>&1; then
      echo "  đã xóa $i"
    else
      echo "  giữ $i (còn container khác dùng)"
    fi
  done
}
if [ -n "$own_images" ]; then
  echo "Image tự build…"
  # shellcheck disable=SC2086
  remove_images $own_images
fi
if [ -n "$(echo "$base_found" | tr -d ' ')" ]; then
  echo "Image nền…"
  # shellcheck disable=SC2086
  remove_images $base_found
fi
[ "$base_images" = 0 ] || docker builder prune -f >/dev/null 2>&1 || true

if [ "$purge_secrets" = 1 ]; then
  for p in $secret_paths; do echo "Xóa $p"; rm -rf "$p"; done
fi

echo
echo "Xong. Việc còn lại làm tay (runbook mục 10): tường lửa, DNS, cron sao lưu, thư mục mã, chép bản sao lưu ra ngoài máy."
