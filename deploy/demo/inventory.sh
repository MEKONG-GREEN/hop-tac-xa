#!/usr/bin/env bash
# Kiểm kê những gì đang được deploy trên một server — CHỈ ĐỌC: không dừng, không sửa, không xoá gì.
#
#   sudo bash inventory.sh                 # in ra màn hình và lưu vào /tmp/server-inventory-<thời điểm>.txt
#   sudo bash inventory.sh --deep          # thêm dung lượng từng volume Docker (chậm hơn)
#
# Chạy bằng sudo để thấy tiến trình nghe cổng và cấu hình hệ thống. Không in biến môi trường của container, nội dung
# tệp .env hay khoá; URL git được che phần user:mật khẩu. Vẫn nên đọc lại tệp kết quả trước khi gửi cho người khác.
set -uo pipefail

DEEP=0
[ "${1:-}" = "--deep" ] && DEEP=1
OUT="/tmp/server-inventory-$(date -u +%Y%m%dT%H%M%SZ).txt"
umask 077
exec > >(tee "$OUT") 2>&1

have() { command -v "$1" >/dev/null 2>&1; }
section() { printf '\n==================== %s ====================\n' "$*"; }
tbl() { if have column; then column -t -s $'\t'; else cat; fi; }
mask() { sed -E 's#(https?://)[^/@ ]+@#\1***@#g'; }
SEARCH_DIRS=(/root /home /opt /srv /var/www /data /app)

section "Máy"
echo "Thời điểm (UTC): $(date -u '+%F %T')   Người chạy: $(id -un)$( [ "$(id -u)" = 0 ] || echo ' (không phải root — một số mục sẽ thiếu)')"
echo "Hostname: $(hostname -f 2>/dev/null || hostname)"
[ -r /etc/os-release ] && . /etc/os-release && echo "Hệ điều hành: ${PRETTY_NAME:-?}   Kernel: $(uname -r)"
echo "Uptime: $(uptime -p 2>/dev/null || uptime)"
echo "CPU: $(nproc 2>/dev/null) lõi"
have free && free -h | sed -n '1,2p'
echo "Đĩa:"; df -h -x tmpfs -x devtmpfs -x overlay -x squashfs 2>/dev/null
have curl && echo "IP công khai: $(curl -fsS -m 5 https://api.ipify.org 2>/dev/null || echo 'không lấy được')"

section "Docker"
if have docker && docker info >/dev/null 2>&1; then
  echo "Docker: $(docker version --format '{{.Server.Version}}' 2>/dev/null)   Compose: $(docker compose version --short 2>/dev/null || echo 'không có plugin')"
  echo "Thư mục dữ liệu: $(docker info --format '{{.DockerRootDir}}' 2>/dev/null)"
  echo; echo "--- Dung lượng"; docker system df 2>/dev/null

  echo; echo "--- Compose project (docker compose ls -a)"
  docker compose ls -a 2>/dev/null || echo "(không chạy được docker compose ls)"

  mapfile -t PROJECTS < <(docker ps -a --format '{{.Label "com.docker.compose.project"}}' | awk 'NF && !s[$0]++' | sort)
  for p in "${PROJECTS[@]}"; do
    echo; echo "### Project: $p"
    first=$(docker ps -aq --filter "label=com.docker.compose.project=$p" | head -n1)
    echo "Thư mục làm việc: $(docker inspect --format '{{index .Config.Labels "com.docker.compose.project.working_dir"}}' "$first" 2>/dev/null)"
    echo "Tệp compose:      $(docker inspect --format '{{index .Config.Labels "com.docker.compose.project.config_files"}}' "$first" 2>/dev/null)"
    echo "Container:"
    docker ps -a --filter "label=com.docker.compose.project=$p" \
      --format '  {{.Label "com.docker.compose.service"}}\t{{.Names}}\t{{.Image}}\t{{.Status}}\t{{.Ports}}' | sort | tbl
    echo "Volume:"
    docker volume ls -q --filter "label=com.docker.compose.project=$p" | sed 's/^/  /'
    echo "Network:"
    docker network ls --filter "label=com.docker.compose.project=$p" --format '  {{.Name}}'
  done

  echo; echo "--- Container KHÔNG thuộc compose project"
  docker ps -a --format '{{.ID}}\t{{.Label "com.docker.compose.project"}}\t{{.Names}}\t{{.Image}}\t{{.Status}}\t{{.Ports}}' \
    | awk -F'\t' '$2=="" {print "  "$3"\t"$4"\t"$5"\t"$6}' | tbl
  echo; echo "--- Volume không gắn compose project"
  comm -23 <(docker volume ls -q | sort) \
    <(for p in "${PROJECTS[@]}"; do docker volume ls -q --filter "label=com.docker.compose.project=$p"; done | sort) | sed 's/^/  /'
  if [ "$DEEP" = 1 ]; then
    echo; echo "--- Dung lượng từng volume"
    docker system df -v 2>/dev/null | sed -n '/VOLUME NAME/,/^$/p'
  fi
  echo; echo "--- Image"
  docker images --format '  {{.Repository}}:{{.Tag}}\t{{.Size}}\t{{.CreatedSince}}' | sort | tbl
else
  echo "Không có Docker hoặc không gọi được daemon (thử chạy bằng sudo)."
fi

section "Kubernetes / nền tảng khác"
for t in kubectl k3s microk8s podman pm2 supervisorctl; do have "$t" && echo "Có: $t"; done
have k3s && k3s kubectl get ns 2>/dev/null
have microk8s && microk8s kubectl get ns 2>/dev/null
have podman && podman ps -a 2>/dev/null
if have pm2; then echo "--- pm2 (root)"; pm2 ls 2>/dev/null; fi
for h in /home/*; do
  u=$(basename "$h")
  [ -d "$h/.pm2" ] && have sudo && { echo "--- pm2 (user $u)"; sudo -u "$u" -H bash -lc 'pm2 ls' 2>/dev/null; }
done
have supervisorctl && supervisorctl status 2>/dev/null

section "Cổng đang nghe"
if have ss; then ss -ltnup 2>/dev/null | awk 'NR==1 || !/127\.0\.0\.53/'
elif have netstat; then netstat -ltnup 2>/dev/null
else echo "Không có ss/netstat (cài iproute2)."; fi

section "Reverse proxy / web server"
if [ -d /etc/nginx ]; then
  echo "--- nginx ($(systemctl is-active nginx 2>/dev/null))"
  for f in /etc/nginx/sites-enabled/* /etc/nginx/conf.d/*.conf; do
    [ -f "$f" ] || continue
    echo "  $f"
    grep -hE '^\s*(server_name|listen|proxy_pass|root)\b' "$f" 2>/dev/null | sed 's/^\s*/      /' | awk '!s[$0]++'
  done
fi
for f in /etc/caddy/Caddyfile /etc/caddy/conf.d/*; do
  [ -f "$f" ] && { echo "--- caddy hệ thống ($(systemctl is-active caddy 2>/dev/null)): $f"; grep -E '^[^[:space:]#].*\{' "$f" | sed 's/^/      /'; }
done
if [ -d /etc/apache2 ] || [ -d /etc/httpd ]; then
  echo "--- apache"
  grep -rhE '^\s*(ServerName|ServerAlias|ProxyPass)\b' /etc/apache2/sites-enabled /etc/httpd/conf.d 2>/dev/null | sed 's/^\s*/      /'
fi
if [ -d /etc/letsencrypt/live ]; then
  echo "--- Chứng thư Let's Encrypt (certbot)"
  for d in /etc/letsencrypt/live/*/; do
    [ -f "$d/cert.pem" ] || continue
    echo "  $(basename "$d"): hết hạn $(openssl x509 -enddate -noout -in "$d/cert.pem" 2>/dev/null | cut -d= -f2)"
  done
fi

section "Dịch vụ systemd đang chạy (bỏ dịch vụ nền của hệ điều hành)"
systemctl list-units --type=service --state=running --no-legend --plain 2>/dev/null \
  | awk '{print $1}' \
  | grep -vE '^(systemd-|dbus|cron|ssh|sshd|rsyslog|polkit|snapd|networkd|getty|serial-getty|user@|unattended-upgrades|multipathd|udisks2|ModemManager|accounts-daemon|irqbalance|packagekit|qemu-guest-agent|chrony|chronyd|containerd|docker|atd|fwupd|upower|thermald|wpa_supplicant|NetworkManager|lvm2|iscsid|open-vm-tools|vgauth|cloud-|google-|walinuxagent|amazon-ssm|haveged|fail2ban|ufw|apparmor|blk-availability|keyboard-setup|setvbuf|kmod|plymouth|finalrd|rngd|auditd|tuned|firewalld|gssproxy|nscd|sssd|avahi|bluetooth|cups|smartd|mdmonitor|lxd|lxcfs|php.*-fpm-disabled)' \
  | sed 's/^/  /'
echo "--- Unit tự tạo trong /etc/systemd/system"
find /etc/systemd/system -maxdepth 1 -type f -name '*.service' 2>/dev/null | sed 's/^/  /'

section "Thư mục có tệp compose / Dockerfile"
find "${SEARCH_DIRS[@]}" -maxdepth 5 \( -name node_modules -o -name .git -o -name vendor \) -prune -o \
  -type f \( -name 'docker-compose*.yml' -o -name 'docker-compose*.yaml' -o -name 'compose.yml' -o -name 'compose.yaml' \) -print 2>/dev/null \
  | sed 's/^/  /' | sort

section "Repo git"
find "${SEARCH_DIRS[@]}" -maxdepth 5 -name node_modules -prune -o -type d -name .git -print 2>/dev/null | sort | while read -r g; do
  r=$(dirname "$g")
  url=$(git -C "$r" config --get remote.origin.url 2>/dev/null | mask)
  ref=$(git -C "$r" describe --tags --always --dirty 2>/dev/null)
  br=$(git -C "$r" rev-parse --abbrev-ref HEAD 2>/dev/null)
  when=$(git -C "$r" log -1 --format='%cd' --date=short 2>/dev/null)
  echo "  $r"
  echo "      remote=${url:-?}  nhánh=${br:-?}  commit=${ref:-?}  ($when)"
  envs=$(find "$r" -maxdepth 3 -name '.env' -not -path '*/node_modules/*' 2>/dev/null | sed "s#^$r/##" | tr '\n' ' ')
  [ -n "$envs" ] && echo "      có tệp .env (không in nội dung): $envs"
done

section "Cron"
for u in root $(ls /home 2>/dev/null); do
  c=$(crontab -l -u "$u" 2>/dev/null | grep -vE '^\s*(#|$)')
  [ -n "$c" ] && { echo "--- crontab $u"; echo "$c" | mask | sed 's/^/  /'; }
done
ls /etc/cron.d 2>/dev/null | grep -vE '^(e2scrub_all|popularity-contest|sysstat|\.placeholder)$' | sed 's#^#  /etc/cron.d/#'

section "Tường lửa"
have ufw && ufw status 2>/dev/null
have firewall-cmd && firewall-cmd --list-all 2>/dev/null

echo
echo "Đã lưu kết quả: $OUT (quyền 600). Đọc lại trước khi gửi cho người khác."
