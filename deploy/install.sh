#!/usr/bin/env bash
# sudo bash deploy/install.sh [quant.example.com]
set -euo pipefail

fail() { printf '安装中止：%s\n' "$*" >&2; exit 1; }
[[ $EUID == 0 ]] || fail '请用 sudo bash deploy/install.sh [域名] 运行'
[[ $(uname -m) == x86_64 && -d /run/systemd/system ]] || fail '需要 x86_64 Linux 与 systemd'
[[ $# -le 1 ]] || fail '仅接受一个可选域名参数'
DOMAIN="${1:-}"
APP=/opt/pitchlab
TEMPLATES="$(cd "$(dirname "$0")" && pwd)"
BIN="$TEMPLATES/../build/pitchlab-server-linux-amd64"
[[ -f "$BIN" ]] || BIN="$TEMPLATES/pitchlab-server-linux-amd64"
[[ -f "$BIN" && -f "$TEMPLATES/config.example.yaml" ]] || fail '请完整解压交付包，保留 build/ 与 deploy/ 层级'
ORIGIN=http://127.0.0.1:8080
COOKIE=false
CADDYFILE=/etc/caddy/Caddyfile
USE_CADDY=false
if [[ -n "$DOMAIN" ]]; then
  [[ "$DOMAIN" =~ ^([a-zA-Z0-9]([a-zA-Z0-9-]*[a-zA-Z0-9])?\.)+[a-zA-Z0-9-]+$ && "$DOMAIN" != your-domain.com ]] || fail '请填写已解析的完整域名，不含协议、端口或路径'
  [[ -f "$TEMPLATES/Caddyfile" ]] || fail '缺少 deploy/Caddyfile'
  ORIGIN="https://$DOMAIN"
  COOKIE=true
  if [[ "${PITCHLAB_EXISTING_PROXY:-0}" != 1 ]]; then
    USE_CADDY=true
    if [[ -f "$CADDYFILE" ]] && ! grep -Fxq '# Managed by PitchLab installer' "$CADDYFILE"; then
      fail '检测到现有 Caddy 配置，未覆盖。请参照运维指南使用已有反向代理。'
    fi
  fi
elif [[ -f "$CADDYFILE" ]] && grep -Fxq '# Managed by PitchLab installer' "$CADDYFILE"; then
  fail '检测到已绑定域名，请带原域名重新运行'
fi

printf '[1/4] 配置服务账号和数据目录\n'
if ! getent passwd pitchlab >/dev/null; then
  useradd --system --user-group --home-dir "$APP" --no-create-home --shell /usr/sbin/nologin pitchlab
fi
install -d -o root -g pitchlab -m 0750 "$APP"
install -d -o pitchlab -g pitchlab -m 0700 "$APP/data"
cd "$APP"
# Migrate the old root-run installation without deleting or replacing data.
for f in data/pitchlab.db data/pitchlab.db-shm data/pitchlab.db-wal data/.jwt_secret; do
  if [[ -f "$f" && ! -L "$f" ]]; then
    chown pitchlab:pitchlab "$f"
    chmod 0600 "$f"
  fi
done
if [[ ! -f config.yaml ]]; then
  password="$(od -An -N24 -tx1 /dev/urandom | tr -d '[:space:]')"
  [[ ${#password} == 48 ]] || fail '无法生成随机管理员口令'
  tmp="$(mktemp "$APP/config.yaml.XXXXXX")"
  while IFS= read -r line || [[ -n "$line" ]]; do
    case "$line" in
      admin_password:*) printf 'admin_password: "%s"\n' "$password" ;;
      cookie_secure:*) printf 'cookie_secure: %s\n' "$COOKIE" ;;
      *) printf '%s\n' "${line//https:\/\/your-domain.com/$ORIGIN}" ;;
    esac
  done < "$TEMPLATES/config.example.yaml" > "$tmp"
  unset password
  mv "$tmp" config.yaml
  echo '已生成独立管理员口令，保存在 /opt/pitchlab/config.yaml 中。'
else
  echo '保留已有配置。升级或更换域名时请按指南核对 base_url、addr、cookie_secure 与账号设置。'
fi
for f in config.yaml .env; do
  if [[ -f "$f" ]]; then
    chown root:pitchlab "$f"
    chmod 0640 "$f"
  fi
done

printf '[2/4] 预检配置并安装服务\n'
install -m 0755 "$BIN" "$APP/pitchlab-server.new"
runuser -u pitchlab -- ./pitchlab-server.new --config "$APP/config.yaml" --managed-origin "$ORIGIN" --check-config
mv -f "$APP/pitchlab-server.new" "$APP/pitchlab-server"
cat >/etc/systemd/system/pitchlab.service <<EOF
[Unit]
Description=PitchLab Server
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=pitchlab
Group=pitchlab
WorkingDirectory=$APP
ExecStart=$APP/pitchlab-server --config $APP/config.yaml --managed-origin $ORIGIN
Restart=on-failure
RestartSec=3
UMask=0077
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=$APP/data
LimitNOFILE=65535

[Install]
WantedBy=multi-user.target
EOF
systemctl daemon-reload
systemctl enable pitchlab.service
systemctl restart pitchlab.service

printf '[3/4] 验证本机服务\n'
ready=false
for attempt in {1..15}; do
  if systemctl is-active --quiet pitchlab.service && (
    exec 3<>/dev/tcp/127.0.0.1/8080
    printf 'GET /api/packages HTTP/1.1\r\nHost: localhost\r\nConnection: close\r\n\r\n' >&3
    read -r -t 2 status <&3
    [[ "$status" == 'HTTP/1.1 200 '* ]]
  ) 2>/dev/null; then
    ready=true
    break
  fi
  sleep 1
done
[[ "$ready" == true ]] || fail '服务未就绪，请运行 journalctl -u pitchlab -n 50 检查'

printf '[4/4] 配置访问入口\n'
if [[ "$USE_CADDY" == true ]]; then
  if ! command -v caddy >/dev/null; then
    command -v apt-get >/dev/null || fail '请先安装 Caddy 或使用支持 apt 的发行版'
    apt-get update -qq
    apt-get install -y caddy
  fi
  tmp="$(mktemp /etc/caddy/pitchlab.XXXXXX)"
  sed "s|your-domain.com|$DOMAIN|g" "$TEMPLATES/Caddyfile" > "$tmp"
  caddy validate --config "$tmp" --adapter caddyfile
  chmod 0644 "$tmp"
  mv "$tmp" "$CADDYFILE"
  systemctl enable caddy
  systemctl reload-or-restart caddy
  echo '反向代理已配置，请在公网检查 DNS、HTTPS 证书及首页。'
elif [[ -n "$DOMAIN" ]]; then
  echo '保留现有反向代理，请自行核对 HTTPS 及转发目标 127.0.0.1:8080。'
else
  echo '应用只监听回环地址，请从本地或通过 SSH 隧道访问。'
fi
printf '后台 %s/#admin\n配置 %s/config.yaml\n日志 journalctl -u pitchlab -f\n' "$ORIGIN" "$APP"
