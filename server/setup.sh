#!/usr/bin/env bash
# Private room and TURN installer for a dedicated Debian / Ubuntu host.
set -Eeuo pipefail
umask 077
export LC_ALL=C
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
here=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)
base=/opt/bvn-online
conf=/etc/bvn-online
units=/etc/systemd/system
die() { printf '错误  %s\n' "$*" >&2; exit 1; }
usage() {
  cat <<'HELP'
用法  sudo bash setup.sh [服务器公网 IPv4]
      sudo bash setup.sh --check
      sudo bash setup.sh --show-code
      sudo bash setup.sh --rotate-invite
首次安装需一台使用 systemd 的 Debian 12+ 或 Ubuntu 24.04+ 主机。
先在云安全组和主机防火墙放行 TCP 443 和 3478、UDP 3478 和 49160–49200。
使用独立服务和本服证书，无需域名。脚本不改防火墙、SSH 或系统证书库。
HELP
}
ipv4() {
  local ip=$1 a b c d
  [[ $ip =~ ^(0|[1-9][0-9]{0,2})(\.(0|[1-9][0-9]{0,2})){3}$ ]] || return 1
  IFS=. read -r a b c d <<<"$ip"
  ((a>0 && a<224 && a!=127 && b<=255 && c<=255 && d<=255 && !(a==169 && b==254)))
}
health() {
  local bind sockets
  bind=$(cut -d= -f2 < <(grep '^DVN_BIND=' "$conf/server.env"))
  ipv4 "$bind" || die "本机地址无效"
  systemctl is-active --quiet bvn-turn || return 1
  systemctl is-active --quiet bvn-signal || return 1
  sockets=$(ss -H -lnut)
  for type in udp tcp; do
    awk -v t="$type" -v addr="$bind:3478" '$1==t&&$5==addr {ok=1} END{exit !ok}' <<<"$sockets" || return 1
  done
  /usr/bin/node "$base/current/health.mjs" "$conf/bvn-server.txt" "$bind" || return 1
  printf '%s\n' 'TURN 已监听 UDP 和 TCP 3478。公网连通性需用两端客户端实测。'
}
wait_ready() {
  local n
  for ((n=0; n<12; n++)); do
    if health 2>/dev/null; then return; fi
    sleep 1
  done
  die "服务未就绪。请查看 sudo journalctl -u bvn-signal -u bvn-turn -n 50"
}
show_result() {
  echo "私发给玩家的文件在 $conf/bvn-server.txt"
  echo "查看整行 BVN1 连接码请运行 sudo cat $conf/bvn-server.txt"
  echo "请勿分享服务器私钥、server.env 或 turnserver.conf。"
}
write_invite() {
  local address=$1 token=$2 bind=$3 cert relays=$1
  if [[ "$bind" != "$address" ]]; then relays="$address,$bind"; fi
  cert=$(openssl x509 -in "$conf/cert.pem" -outform DER | openssl base64 -A)
  printf 'BVN1|https://%s/%s/|%s|%s\n' "$address" "$token" "$relays" "$cert" >"$conf/.invite.next"
  mv -fT "$conf/.invite.next" "$conf/bvn-server.txt"
}
write_env() {
  printf 'DVN_DOMAIN=%s\nDVN_BIND=%s\nDVN_PATH=%s\nDVN_SECRET=%s\nDVN_TURN_PORT=3478\n' \
    "$1" "$2" "$3" "$4" >"$conf/.env.next"
  mv -fT "$conf/.env.next" "$conf/server.env"
}
main() {
  [[ $# -le 1 ]] || { usage; exit 2; }
  local arg=${1:-} public_ip local_ip token secret needs release target packages changes=0
  case "$arg" in -h|--help) usage; return;; esac
  [[ $EUID -eq 0 ]] || die "请用 sudo bash setup.sh 运行"
  [[ -d /run/systemd/system ]] || die "需要正在运行的 systemd"
  exec 9>/run/bvn-online-install.lock
  flock -n 9 || die "另一个安装进程正在运行"
  case "$arg" in
    --check) health || die "服务检查未通过"; return;;
    --show-code) cat "$conf/bvn-server.txt"; return;;
    --rotate-invite)
      [[ -f $conf/managed && -s $conf/server.env && -s $conf/cert.pem ]] || die "尚未安装"
      public_ip=$(sed -n 's/^DVN_DOMAIN=//p' "$conf/server.env")
      local_ip=$(sed -n 's/^DVN_BIND=//p' "$conf/server.env")
      secret=$(sed -n 's/^DVN_SECRET=//p' "$conf/server.env")
      token=$(openssl rand -hex 18)
      write_env "$public_ip" "$local_ip" "$token" "$secret"
      write_invite "$public_ip" "$token" "$local_ip"
      systemctl restart bvn-signal
      wait_ready; show_result; return;;
    -*) usage; exit 2;;
  esac
  # shellcheck source=/dev/null
  . /etc/os-release
  case "$ID" in
    debian) ((${VERSION_ID%%.*}>=12)) || die "需要 Debian 12 或以上版本";;
    ubuntu) dpkg --compare-versions "$VERSION_ID" ge 24.04 || die "需要 Ubuntu 24.04 或以上版本";;
    *) die "当前仅支持 Debian 和 Ubuntu";;
  esac
  # RELEASE_FILES
  local file name
  for file in index.mjs rooms.mjs health.mjs package-lock.json turnserver.conf.in systemd/bvn-{signal,turn}.service; do
    [[ -r "$here/$file" ]] || die "请完整解压服务端，缺少 $file"
  done
  public_ip=$arg
  if [[ -z $public_ip && -f $conf/managed && -s $conf/server.env ]]; then
    public_ip=$(sed -n 's/^DVN_DOMAIN=//p' "$conf/server.env")
  fi
  if [[ -z $public_ip ]]; then
    read -rp '输入玩家能访问的服务器 IPv4 地址  ' public_ip || die "需要服务器 IPv4"
  fi
  ipv4 "$public_ip" || die "请输入有效的服务器 IPv4 地址"
  local_ip=${BVN_BIND_IP:-}
  if [[ -z $local_ip && -f $conf/managed && -s $conf/server.env ]]; then
    local_ip=$(sed -n 's/^DVN_BIND=//p' "$conf/server.env")
  fi
  local_ip=${local_ip:-$(ip -4 route get 192.0.2.1 | awk '{for(i=1;i<NF;i++)if($i=="src"){print $(i+1); exit}}')}
  ipv4 "$local_ip" || die "无法识别网卡，请指定 BVN_BIND_IP"
  ip -o -4 addr show | awk -v ip="$local_ip" '{split($4,a,"/"); if(a[1]==ip)ok=1}END{exit !ok}' || die "BVN_BIND_IP 不在本机网卡上"
  if [[ -e $conf/managed ]]; then
    if [[ -s $conf/server.env ]]; then
      if ! grep -qxF "DVN_DOMAIN=$public_ip" "$conf/server.env" || ! grep -qxF "DVN_BIND=$local_ip" "$conf/server.env"; then
        die "现有服务器的地址不同，已保留原配置"
      fi
    fi
  else
    [[ ! -e $base && ! -e $conf && ! -L $base && ! -L $conf ]] || die "目标目录已存在，未覆盖"
    for name in bvn-signal bvn-turn; do
      if systemctl cat "$name.service" >/dev/null 2>&1; then die "$name.service 已存在，未覆盖"; fi
    done
    if ss -H -lnut | awk '{n=split($5,a,":");p=a[n];if(p==3478||($1=="tcp"&&p==443)||($1=="udp"&&p>=49160&&p<=49200))used=1} END{exit !used}'; then
      die "端口已占用。请选择独立服务器，已有服务未被修改"
    fi
    install -d -m 0700 "$conf"
    printf '%s\n' 'bvn-online-v1' >"$conf/managed"
  fi
  install -d -m 0755 "$base" "$base/releases" "$base/cache"
  export DEBIAN_FRONTEND=noninteractive
  echo '正在从系统软件源获取 Node.js 和 coturn。'
  apt-get -o Acquire::Retries=2 update
  # Do not install or enable a distribution-wide coturn service. Extract
  # just its executable, and let APT satisfy the shared library dependencies.
  local candidate
  candidate=$(apt-cache policy coturn | awk '/Candidate:/ {print $2}')
  [[ -n $candidate && $candidate != '(none)' && $candidate != */* ]] || die "找不到 coturn 候选版本，请检查系统软件源"
  packages="$base/cache/$candidate"
  install -d -m 0755 "$packages"
  (cd "$packages" && apt-get -o Acquire::Retries=2 download coturn)
  local -a deb=("$packages"/coturn_*.deb)
  [[ ${#deb[@]} == 1 && -f ${deb[0]} ]] || die "找不到 coturn 软件包"
  needs=$(dpkg-deb -f "${deb[0]}" Depends | tr ',' '\n' | sed 's/^ *//' | grep '^lib' | paste -sd, -)
  apt-get -q -y --no-remove --no-install-recommends -o Acquire::Retries=2 satisfy \
    "nodejs (>= 18), ca-certificates, curl, openssl, $needs"
  release=$(cd "$here" && { sha256sum index.mjs rooms.mjs health.mjs package-lock.json turnserver.conf.in systemd/bvn-*.service "${deb[0]}"; } | sha256sum | cut -c1-16)
  target="$base/releases/$release"
  if [[ ! -f $target/ready ]]; then
    install -d -m 0755 "$target" "$target/node_modules" "$target/node_modules/ws"
    dpkg-deb --fsys-tarfile "${deb[0]}" | tar -xOf - ./usr/bin/turnserver > "$target/turnserver"
    chmod 0755 "$target/turnserver"
    dpkg-deb --fsys-tarfile "${deb[0]}" | tar -xOf - ./usr/share/doc/coturn/copyright >"$target/coturn-copyright"
    install -m 0644 "$here"/{index,rooms,health}.mjs "$target/"
    local ws archive digest
    ws=$(node -p 'require(process.argv[1]).packages["node_modules/ws"].version' "$here/package-lock.json")
    [[ $ws =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "ws 版本无效"
    archive="$base/cache/ws-$ws.tgz"
    if [[ ! -s $archive ]]; then
      curl --proto '=https' -fsSL --retry 3 --max-time 90 "https://registry.npmjs.org/ws/-/ws-$ws.tgz" -o "$archive.part"
      mv -fT "$archive.part" "$archive"
    fi
    digest=$(node -p 'require(process.argv[1]).packages["node_modules/ws"].integrity' "$here/package-lock.json")
    [[ "sha512-$(openssl dgst -sha512 -binary "$archive" | openssl base64 -A)" == "$digest" ]] || die "ws 校验失败，未启动"
    (umask 022; tar --no-same-owner --strip-components=1 -xzf "$archive" -C "$target/node_modules/ws")
    (cd "$target"; node --check index.mjs && node --check health.mjs && node -e 'import("./rooms.mjs")')
    printf '%s\n' "$release" > "$target/ready"
  fi
  if [[ ! -s $conf/server.env ]]; then
    token=$(openssl rand -hex 18); secret=$(openssl rand -hex 32)
    write_env "$public_ip" "$local_ip" "$token" "$secret"
    changes=1
  fi
  token=$(sed -n 's/^DVN_PATH=//p' "$conf/server.env")
  secret=$(sed -n 's/^DVN_SECRET=//p' "$conf/server.env")
  [[ $token =~ ^[a-f0-9]{36}$ && $secret =~ ^[a-f0-9]{64}$ ]] || die "现有凭据格式错误，未覆盖"
  if [[ ! -s $conf/key.pem && ! -s $conf/cert.pem ]]; then
    openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 3650 -sha256 \
      -keyout "$conf/key.pem" -out "$conf/cert.pem" -subj '/CN=BVN Online' \
      -addext "subjectAltName=IP:$public_ip" -addext 'basicConstraints=critical,CA:FALSE' \
      -addext 'keyUsage=critical,digitalSignature' -addext 'extendedKeyUsage=serverAuth'
    changes=1
  fi
  [[ -s $conf/key.pem && -s $conf/cert.pem ]] || die "原有证书文件不完整，请从备份恢复"
  openssl x509 -in "$conf/cert.pem" -checkend 0 -noout >/dev/null || die "证书已过期"
  write_invite "$public_ip" "$token" "$local_ip"
  # Keep the TURN secret off the process command line.
  local line
  while IFS= read -r line; do
    line=${line//@LOCAL@/$local_ip}; printf '%s\n' "${line//@SECRET@/$secret}"
  done <"$here/turnserver.conf.in" >"$conf/.turn.next"
  if ! cmp -s "$conf/.turn.next" "$conf/turnserver.conf"; then changes=1; fi
  mv -fT "$conf/.turn.next" "$conf/turnserver.conf"
  # Both peers allocate on this same restricted relay. Advertising its
  # bound address avoids relying on the cloud NAT's hairpin support.
  for name in bvn-turn bvn-signal; do
    if ! cmp -s "$here/systemd/$name.service" "$units/$name.service"; then
      install -m 0644 "$here/systemd/$name.service" "$units/$name.service"
      changes=1
    fi
  done
  if [[ $(readlink "$base/current" || true) != "$target" ]]; then
    ln -sfnT "$target" "$base/current"
    changes=1
  fi
  systemctl daemon-reload
  systemctl enable bvn-turn bvn-signal
  if ((changes)); then systemctl restart bvn-turn bvn-signal
  else systemctl start bvn-turn bvn-signal; fi
  wait_ready; show_result
}
if [[ ${BASH_SOURCE[0]} == "$0" ]]; then main "$@"; fi
