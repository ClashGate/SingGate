#!/usr/bin/env bash
# SingGate v0.59 one-click installer
#
#   curl -fsSL https://raw.githubusercontent.com/ClashGate/SingGate/main/install.sh | bash
#
# Installs sing-box (>= 1.14) + SingGate (Go binary with embedded React panel).
# Waits until a real HTTPS certificate is issued before printing the panel URL & credentials.
set -Eeuo pipefail

SG_VERSION="0.59"
# Release packaging pins this to the archive tag. Source installs follow stable.
SG_PACKAGED_TAG=""
SG_RELEASE_TAG="${SG_RELEASE_TAG:-$SG_PACKAGED_TAG}"
REPO_OWNER="${REPO_OWNER:-ClashGate}"
REPO_NAME="${REPO_NAME:-SingGate}"
REPO_SLUG="${REPO_SLUG:-$REPO_OWNER/$REPO_NAME}"
SINGBOX_MIN_MINOR="14"

ROOT_DIR="/etc/singgate"
CORE_BIN="$ROOT_DIR/sing-box"
SELF_BIN="$ROOT_DIR/bin/singgate"
SELF_LINK="/usr/local/bin/singgate"

CERT_MODE="ip"
MANUAL_CERT=""
MANUAL_KEY=""
CERT_MODE_SET=0
ACME_PORT=0
DOMAIN=""
CF_TOKEN="${SG_CF_TOKEN:-}"
unset SG_CF_TOKEN
TLS_ENV="production"
ACME_SERVER=""
PANEL_PORT=""
LOCAL_BINARY=""
SINGBOX_VERSION=""
PKG_MGR=""
SERVER_IP=""
SG_LANG=""
STEP=0
TOTAL=9

# ------------------------------------------------------------------ i18n (zh / en)
_norm_lang() {
  case "${1:-}" in
    en|EN|en_*|en-*) echo en ;;
    zh|ZH|zh_*|zh-*) echo zh ;;
  esac
}

has_tty() { [[ -t 1 ]] && { : </dev/tty; } 2>/dev/null; }

pick_language() {
  SG_LANG=$(_norm_lang "${SG_LANG:-${SINGGATE_LANG:-}}")
  if [[ -n $SG_LANG ]]; then return 0; fi
  local def
  def=$(_norm_lang "${LC_ALL:-}")
  [[ -n $def ]] || def=$(_norm_lang "${LANG:-}")
  def=${def:-zh}
  SG_LANG=$def
  if has_tty; then
    local n=1 c=""
    [[ $def == en ]] && n=2
    printf '\n\033[1mLanguage / 语言\033[0m\n  1) 中文\n  2) English\n' >/dev/tty
    while :; do
      printf '[1/2] (Enter = %s): ' "$n" >/dev/tty
      read -r c </dev/tty || true
      case "${c:-$n}" in
        1) SG_LANG=zh; break ;;
        2) SG_LANG=en; break ;;
      esac
    done
  fi
}

L() {
  if [[ $SG_LANG == en ]]; then
    printf '%s' "$2"
  else
    printf '%s' "$1"
  fi
}

log() { printf '\033[1;34m[%d/%d]\033[0m %s\n' "$((++STEP))" "$TOTAL" "$1"; }
info() { printf '    %s\n' "$1"; }
warn() { printf '\033[1;33m%s\033[0m%s\n' "$(L '警告：' 'Warning: ')" "$1" >&2; }
die() {
  local msg="$1"
  if [[ -n $CF_TOKEN ]]; then msg=${msg//"$CF_TOKEN"/***} ; fi
  printf '\033[1;31m%s\033[0m%s\n' "$(L '错误：' 'Error: ')" "$msg" >&2
  exit 1
}

ask() {
  local prompt="$1" def="${2:-}" ans=""
  printf '%s' "$prompt" >/dev/tty
  read -r ans </dev/tty || true
  printf '%s' "${ans:-$def}"
}

ask_secret() {
  local prompt="$1" ans=""
  printf '%s' "$prompt" >/dev/tty
  read -rs ans </dev/tty || true
  printf '\n' >/dev/tty
  printf '%s' "$ans"
}

# ------------------------------------------------------------------ validation helpers
DOMAIN_RE='^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$'
WILDCARD_DOMAIN_RE='^(\*\.)?([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$'
IPV4_RE='^([0-9]{1,3}\.){3}[0-9]{1,3}$'

is_ipv4() {
  local ip="${1:-}" IFS=. o octs
  [[ $ip =~ $IPV4_RE ]] || return 1
  read -r -a octs <<<"$ip"
  for o in "${octs[@]}"; do
    [[ $o == 0 || $o != 0* ]] || return 1
    ((10#$o <= 255)) || return 1
  done
}

is_ipv6() {
  local ip="${1:-}" rest g n=0 parts=() IFS=:
  [[ $ip == *:* && $ip =~ ^[0-9A-Fa-f:]+$ && $ip != *:::* ]] || return 1
  rest=${ip#*::}
  [[ $rest != *::* ]] || return 1
  [[ $ip != :* || $ip == ::* ]] || return 1
  [[ $ip != *: || $ip == *:: ]] || return 1
  read -r -a parts <<<"$ip"
  for g in "${parts[@]}"; do
    [[ -z $g ]] && continue
    [[ $g =~ ^[0-9A-Fa-f]{1,4}$ ]] || return 1
    n=$((n + 1))
  done
  if [[ $ip == *::* ]]; then ((n <= 7)); else ((n == 8)); fi
}

is_ip() { is_ipv4 "${1:-}" || is_ipv6 "${1:-}"; }

is_public_ip() {
  local ip="${1:-}" low a b
  is_ip "$ip" || return 1
  low=${ip,,}
  if is_ipv4 "$low"; then
    IFS=. read -r a b _ _ <<<"$low"
    ((a == 0 || a == 10 || a == 127 || a >= 224)) && return 1
    ((a == 100 && b >= 64 && b <= 127)) && return 1
    ((a == 169 && b == 254)) && return 1
    ((a == 172 && b >= 16 && b <= 31)) && return 1
    ((a == 192 && b == 168)) && return 1
    return 0
  fi
  [[ $low == :: || $low == ::1 || $low == fc* || $low == fd* || $low == fe[89ab]* || $low == ff* || $low == 2001:db8:* || $low == ::ffff:* ]] && return 1
  return 0
}

normalize_host() {
  local d="${1:-}"
  d="${d#"${d%%[![:space:]]*}"}"
  d="${d%"${d##*[![:space:]]}"}"
  if [[ $d == \[*\] ]]; then
    local inner="${d#[}"
    inner="${inner%]}"
    [[ $inner == *:* ]] && d="$inner"
  fi
  printf '%s' "${d,,}"
}

detect_arch() {
  case "$(uname -m)" in
    x86_64|amd64) echo amd64 ;;
    aarch64|arm64) echo arm64 ;;
    *) die "$(L "不支持的 CPU 架构：$(uname -m)" "Unsupported CPU architecture: $(uname -m)")" ;;
  esac
}

# ------------------------------------------------------------------ parse flags
parse_args() {
  while (($#)); do
    case "$1" in
      --cert-mode) CERT_MODE="$2"; CERT_MODE_SET=1; shift 2 ;;
      --domain|-d) DOMAIN="$2"; shift 2 ;;
      --cert-file) MANUAL_CERT="$2"; shift 2 ;;
      --key-file) MANUAL_KEY="$2"; shift 2 ;;
      --cf-token)  CF_TOKEN="$2"; shift 2 ;;
      --panel-port) PANEL_PORT="$2"; shift 2 ;;
      --staging)   TLS_ENV="staging"; shift ;;
      --production) TLS_ENV="production"; shift ;;
      --acme-server) ACME_SERVER="$2"; shift 2 ;;
      --version)   SG_RELEASE_TAG="${2:?--version requires a release tag}"; shift 2 ;;
      --binary)    LOCAL_BINARY="$2"; shift 2 ;;
      --singbox-version) SINGBOX_VERSION="$2"; shift 2 ;;
      --lang)      SG_LANG=$(_norm_lang "$2"); shift 2 ;;
      -h|--help)
        printf 'SingGate installer [--version vX.YY[-test.N] | --binary PATH] [--cert-file PATH --key-file PATH [--domain HOST]]\n'
        exit 0 ;;
      *) shift ;;
    esac
  done
  if [[ -n $MANUAL_CERT || -n $MANUAL_KEY ]]; then
    [[ -n $MANUAL_CERT && -n $MANUAL_KEY ]] || die "$(L '请同时指定证书链和私钥路径' 'Supply both --cert-file and --key-file')"
    [[ $CERT_MODE_SET == 0 || $CERT_MODE == manual ]] || die "$(L '证书文件仅适用于手动模式' 'Certificate files require manual mode')"
    CERT_MODE=manual
    CERT_MODE_SET=1
  fi
}

resolve_singgate_release() {
  if [[ -n $LOCAL_BINARY ]]; then
    [[ -f $LOCAL_BINARY ]] || die "$(L "本地二进制不存在：$LOCAL_BINARY" "Local binary not found: $LOCAL_BINARY")"
    return 0
  fi
  local tag="$SG_RELEASE_TAG" latest base="https://github.com/$REPO_SLUG/releases"
  if [[ -z $tag ]]; then
    latest=$(curl -fsSL --proto '=https' --retry 2 --connect-timeout 15 --max-time 45 \
      -o /dev/null -w '%{url_effective}' "$base/latest") ||
      die "$(L '无法获取 SingGate 最新正式版' 'Failed to resolve the latest stable SingGate release')"
    tag="${latest##*/}"
    if [[ $latest != "$base/tag/$tag" || ! $tag =~ ^v[0-9]+[.][0-9]+([.][0-9]+)?$ ]]; then
      die "$(L '无法确认 SingGate 正式版标签' 'Unexpected SingGate stable release URL')"
    fi
  elif [[ ! $tag =~ ^v?[0-9]+[.][0-9]+([.][0-9]+)?(-test([.][1-9][0-9]*)?)?$ ]]; then
    die "$(L '无效的 SingGate 版本号' 'Invalid SingGate release tag')"
  fi
  SG_VERSION="${tag#v}"
}

# ------------------------------------------------------------------ environment checks
check_os() {
  [[ $EUID -eq 0 ]] || die "$(L '请以 root 身份运行（可执行 sudo -i 后重试）' 'Please run as root (try sudo -i first)')"
  [[ "$(uname -s)" == Linux ]] || die "$(L '仅支持 Linux 系统' 'Linux only')"
  command -v systemctl >/dev/null 2>&1 || die "$(L '需要 systemd 作为服务管理器' 'systemd is required')"
  if command -v apt-get >/dev/null 2>&1; then PKG_MGR=apt
  elif command -v dnf >/dev/null 2>&1; then PKG_MGR=dnf
  elif command -v yum >/dev/null 2>&1; then PKG_MGR=yum
  else die "$(L '需要支持 apt / dnf / yum 的主流 Linux 发行版' 'Requires apt, dnf, or yum')"
  fi
}

check_existing() {
  [[ -f $ROOT_DIR/state.json ]] || return 0
  if has_tty; then
    local ans
    ans=$(ask "$(L '检测到已安装 SingGate，是否卸载后重新安装？节点与密码会重新生成 [y/N]：' 'SingGate is already installed. Uninstall and reinstall? Nodes and password will be regenerated [y/N]: ')" n)
    [[ $ans == [yY]* ]] || { printf '%s\n' "$(L '已取消。运行 singgate 查看现有安装。' 'Cancelled. Run singgate to manage the existing install.')"; exit 0; }
    if [[ -x $SELF_BIN ]]; then
      "$SELF_BIN" uninstall --yes >/dev/null 2>&1 || true
    else
      systemctl disable --now singgate singgate-core >/dev/null 2>&1 || true
      rm -rf "$ROOT_DIR"
    fi
  else
    die "$(L '检测到已安装 SingGate，请在终端中运行重装或先卸载' 'SingGate is already installed; uninstall first or run interactively')"
  fi
}

interactive_setup() {
  has_tty || return 0
  if ((!CERT_MODE_SET)); then
    printf '\n\033[1mSingGate v%s\033[0m\n\n' "$SG_VERSION" >/dev/tty
    printf '%s\n' "$(L '请选择 HTTPS 证书方式：' 'Choose HTTPS certificate mode:')" >/dev/tty
    printf '  1) %s\n' "$(L 'IP 证书模式（默认）：免域名、免 Cloudflare，直接用本机公网 IP 申请（优先 TCP 80，占用时尝试 443）' 'IP certificate (default): no domain or Cloudflare needed; uses public IP (TCP 80, or 443 if busy)')" >/dev/tty
    printf '  2) %s\n' "$(L '端口模式：域名解析到本机，优先 TCP 80，占用时尝试 443' 'Port mode: point DNS here, TCP 80 or 443')" >/dev/tty
    printf '  3) %s\n' "$(L 'DNS API 模式：使用 Cloudflare API Token（无需 80 端口，支持 *.泛域名）' 'DNS API mode: Cloudflare API Token (no port 80 needed, supports *.wildcards)')" >/dev/tty
    printf '  4) %s\n' "$(L '手动证书模式：使用已有证书或上传文件' 'Manual certificate: use existing files or upload')" >/dev/tty
    local c
    while :; do
      c=$(ask "$(L '请输入 [1/2/3/4]（回车默认 1）：' 'Choose [1/2/3/4] (Enter = 1): ')" 1)
      case "$c" in
        1) CERT_MODE=ip; break ;;
        2) CERT_MODE=port; break ;;
        3) CERT_MODE=dns; break ;;
        4) CERT_MODE=manual; break ;;
      esac
    done
  fi

  case "$CERT_MODE" in
    ip) ;;
    port)
      while :; do
        [[ -n $DOMAIN ]] && DOMAIN=$(normalize_host "$DOMAIN")
        if [[ -n $DOMAIN && $DOMAIN =~ $DOMAIN_RE ]]; then break; fi
        [[ -n $DOMAIN ]] && printf '%s\n' "$(L "域名格式不正确：$DOMAIN" "Invalid domain: $DOMAIN")" >/dev/tty
        DOMAIN=$(ask "$(L '请输入域名（需已将 A / AAAA 记录解析到本机）：' 'Enter domain (A / AAAA pointing to this server): ')" '')
      done ;;
    dns)
      while :; do
        [[ -n $DOMAIN ]] && DOMAIN=$(normalize_host "$DOMAIN")
        if [[ -n $DOMAIN && $DOMAIN =~ $WILDCARD_DOMAIN_RE ]]; then break; fi
        [[ -n $DOMAIN ]] && printf '%s\n' "$(L "域名格式不正确：$DOMAIN" "Invalid domain: $DOMAIN")" >/dev/tty
        DOMAIN=$(ask "$(L '请输入域名（如 example.com 或 *.example.com）：' 'Enter domain (e.g. example.com or *.example.com): ')" '')
      done
      while [[ -z $CF_TOKEN || $CF_TOKEN =~ [[:space:]\"\'] ]]; do
        [[ -n $CF_TOKEN ]] && printf '%s\n' "$(L 'API Token 不能包含空格或引号' 'API Token cannot contain spaces or quotes')" >/dev/tty
        CF_TOKEN=$(ask_secret "$(L '请输入 Cloudflare API Token（输入不回显，需 Zone.DNS 编辑权限）：' 'Enter Cloudflare API Token (hidden input, Zone.DNS Edit permission): ')")
      done ;;
    manual) ;; # Select the host only after reading the certificate.
    *) die "$(L "不支持的证书模式：$CERT_MODE" "Unsupported cert mode: $CERT_MODE")" ;;
  esac
}

install_deps() {
  log "$(L '安装基础依赖' 'Installing dependencies')"
  local missing=()
  for c in curl gzip tar openssl; do command -v "$c" >/dev/null 2>&1 || missing+=("$c"); done
  if ! command -v ss >/dev/null 2>&1; then
    [[ $PKG_MGR == apt ]] && missing+=(iproute2) || missing+=(iproute)
  fi
  if ! command -v getent >/dev/null 2>&1; then
    [[ $PKG_MGR == apt ]] && missing+=(libc-bin) || missing+=(glibc-common)
  fi
  if ((${#missing[@]})); then
    info "$PKG_MGR: ${missing[*]}"
    if [[ $PKG_MGR == apt ]]; then
      apt-get update -qq >/dev/null 2>&1 || die "$(L 'apt-get update 失败' 'apt-get update failed')"
      DEBIAN_FRONTEND=noninteractive apt-get install -y -qq "${missing[@]}" ca-certificates >/dev/null 2>&1 || die "$(L '依赖安装失败' 'Failed to install dependencies')"
    else
      "$PKG_MGR" install -y -q "${missing[@]}" ca-certificates >/dev/null 2>&1 || die "$(L '依赖安装失败' 'Failed to install dependencies')"
    fi
  fi
}

detect_ip() {
  log "$(L '探测服务器公网 IP' 'Detecting public IP')"
  local u ip
  for u in https://api.ipify.org https://ifconfig.me https://ipv4.icanhazip.com; do
    ip=$(curl -fsS -4 --max-time 6 "$u" 2>/dev/null | tr -d '[:space:]') || continue
    if is_ipv4 "$ip"; then SERVER_IP="$ip"; break; fi
  done
  if [[ -z $SERVER_IP ]]; then
    for u in https://api64.ipify.org https://ipv6.icanhazip.com https://ifconfig.co; do
      ip=$(curl -fsS -6 --max-time 6 "$u" 2>/dev/null | tr -d '[:space:]') || continue
      if is_ipv6 "$ip"; then SERVER_IP="$ip"; break; fi
    done
  fi
  [[ -n $SERVER_IP ]] || die "$(L '无法自动探测公网 IP，请检查服务器网络' 'Could not detect public IP')"
  info "$SERVER_IP"
  if [[ $CERT_MODE == ip && -z $DOMAIN ]]; then
    DOMAIN="$SERVER_IP"
  fi
  DOMAIN=$(normalize_host "$DOMAIN")
}

offer_dns() {
  warn "$(L '可改用 DNS API 申请域名证书，需要域名和 Cloudflare API Token。' 'DNS API requires a domain and Cloudflare API token. It cannot issue an IP certificate.')"
  has_tty || return 1
  local answer
  answer=$(ask "$(L '切换到 DNS API 模式？[Y/n] ' 'Switch to DNS API mode? [Y/n] ')" y)
  [[ $answer == [yY] || $answer == [yY][eE][sS] ]] || return 1
  if [[ $CERT_MODE == ip ]]; then DOMAIN=""; fi
  CERT_MODE=dns
  CERT_MODE_SET=1
  ACME_PORT=0
  interactive_setup
}

select_acme_port() {
  local port listeners
  for port in 80 443; do
    listeners=$(ss -Hltn "sport = :$port") || die "$(L '无法检查 TCP 端口' 'Cannot inspect TCP ports')"
    if [[ -z $listeners ]]; then
      ACME_PORT=$port
      if has_tty; then info "$(L "证书申请与续期需放行 TCP $port" "Allow TCP $port for issuance and renewal")"; fi
      return 0
    fi
  done
  if ! has_tty; then echo SG_ACME_PORTS_BUSY >&2; fi
  warn "$(L 'TCP 80 和 443 均已占用。' 'TCP ports 80 and 443 are both in use.')"
  offer_dns || die "$(L '无法进行端口验证' 'No validation port available')"
}

preflight_checks() {
  log "$(L '检查端口与证书前置条件' 'Running certificate preflight checks')"
  case "$CERT_MODE" in
    ip)
      is_ip "$DOMAIN" || die "$(L "IP 证书模式需要公网 IP：$DOMAIN" "IP certificate mode requires a public IP: $DOMAIN")"
      if [[ -z $ACME_SERVER ]] && ! is_public_ip "$DOMAIN"; then
        die "$(L "不支持内网或保留 IP：$DOMAIN" "Private/reserved IP not supported: $DOMAIN")"
      fi
      ;;
    port)
      [[ $DOMAIN =~ $DOMAIN_RE ]] || die "$(L "域名格式不正确：$DOMAIN" "Invalid domain: $DOMAIN")"
      if [[ -z $ACME_SERVER ]]; then
        local ips v6 mine6 bad6="" a
        ips=$(getent ahostsv4 "$DOMAIN" 2>/dev/null | awk '{print $1}' | sort -u | tr '\n' ' ' || true)
        v6=$(getent ahostsv6 "$DOMAIN" 2>/dev/null | awk '$1 !~ /^::ffff:/ {print $1}' | sort -u || true)
        mine6=$(ip -6 addr show scope global 2>/dev/null | awk '/inet6/{sub(/\/.*/, "", $2); print tolower($2)}' || true)
        for a in $v6; do grep -qixF "$a" <<<"$mine6" || bad6+="$a "; done
        if [[ $SERVER_IP == *:* ]]; then
          grep -qixF "$SERVER_IP" <<<"$v6" || die "$(L "域名 $DOMAIN 没有 AAAA 记录指向本机 $SERVER_IP" "Domain $DOMAIN has no AAAA record pointing to $SERVER_IP")"
        else
          [[ " $ips " == *" $SERVER_IP "* ]] || die "$(L "域名 $DOMAIN 未解析到本机 $SERVER_IP（当前：${ips:-无}），Cloudflare 请设为灰云" "Domain $DOMAIN does not resolve to $SERVER_IP (got: ${ips:-none}); disable Cloudflare proxy")"
          [[ -z $bad6 ]] || die "$(L "域名 $DOMAIN 存在非本机的 AAAA 记录（${bad6% }），请先删除" "Domain $DOMAIN has unrelated AAAA record(s): ${bad6% }")"
        fi
        info "$(L "域名解析正常：$DOMAIN -> $SERVER_IP" "DNS OK: $DOMAIN -> $SERVER_IP")"
      fi ;;
    dns)
      [[ $DOMAIN =~ $WILDCARD_DOMAIN_RE ]] || die "$(L "域名格式不正确：$DOMAIN" "Invalid domain: $DOMAIN")"
      [[ -n $CF_TOKEN ]] || die "$(L 'DNS API 模式需要 Cloudflare API Token' 'Cloudflare API Token is required for DNS mode')"
      if [[ -z $ACME_SERVER ]]; then
        local check_dom="${DOMAIN#\*.}" found=0 code cf_tmp
        cf_tmp=$(mktemp /tmp/sg-cf-check.XXXXXX)
        while [[ $check_dom == *.* ]]; do
          code=$(curl -sS --max-time 15 -o "$cf_tmp" -w '%{http_code}' \
            -H "Authorization: Bearer $CF_TOKEN" \
            "https://api.cloudflare.com/client/v4/zones?name=$check_dom&per_page=1" 2>/dev/null || echo 000)
          if [[ $code == 401 || $code == 403 ]]; then
            rm -f "$cf_tmp"
            die "$(L 'Cloudflare API Token 无效或缺少 Zone.DNS 编辑权限' 'Invalid Cloudflare API Token or missing Zone.DNS permission')"
          fi
          if [[ $code == 200 ]] && grep -q '"id"' "$cf_tmp" 2>/dev/null; then
            found=1; break
          fi
          check_dom="${check_dom#*.}"
        done
        rm -f "$cf_tmp"
        ((found)) || die "$(L "该 Cloudflare Token 找不到域名 $DOMAIN 所在的 Zone" "Cloudflare Token cannot access the zone for $DOMAIN")"
        info "$(L 'Cloudflare Token 校验通过' 'Cloudflare Token verified')"
      fi ;;
    manual)
      [[ -z $DOMAIN ]] || is_ip "$DOMAIN" || [[ $DOMAIN =~ $DOMAIN_RE ]] || die "$(L "域名或 IP 格式不正确：$DOMAIN" "Invalid domain or IP: $DOMAIN")" ;;
  esac
}

install_binaries() {
  log "$(L '安装 singbox 与 SingGate 二进制' 'Installing singbox and SingGate binaries')"
  local arch tag ver tmp url
  arch=$(detect_arch)

  # Ensure sing-box system user and directories
  local nologin=/usr/sbin/nologin
  [[ -x $nologin ]] || nologin=/sbin/nologin
  id sing-box >/dev/null 2>&1 || useradd --system --no-create-home --shell "$nologin" sing-box
  install -d -m 755 "$ROOT_DIR" "$ROOT_DIR/bin"
  install -d -m 750 -o sing-box -g sing-box "$ROOT_DIR/acme"
  install -d -m 750 -o sing-box -g sing-box "$ROOT_DIR/tailscale" "$ROOT_DIR/Taildrop"
  install -d -m 750 -o root -g sing-box "$ROOT_DIR/certs"
  install -d -m 750 -o root -g sing-box "$ROOT_DIR/renewed"
  install -d -m 700 -o root -g root "$ROOT_DIR/client"

  # 1. Install sing-box (latest preview / stable >= 1.14.0)
  if [[ -n $SINGBOX_VERSION ]]; then
    ver="${SINGBOX_VERSION#v}"
  else
    tag=$(curl -fsSL --connect-timeout 15 --max-time 30 \
      -H 'Accept: application/vnd.github+json' \
      "https://api.github.com/repos/SagerNet/sing-box/releases?per_page=30" 2>/dev/null |
      grep -oE '"tag_name"[[:space:]]*:[[:space:]]*"v[0-9]+\.[0-9]+\.[0-9]+(-(alpha|beta|rc)\.[0-9]+)?"' |
      sed -E 's/.*"v([^"]+)"/\1/; s/-/~/g' | sort -V | tail -n1 | sed 's/~/-/g' || true)
    if [[ -n $tag ]]; then
      ver="$tag"
    else
      tag=$(curl -fsSIL --connect-timeout 15 --max-time 30 -o /dev/null -w '%{url_effective}' \
        "https://github.com/SagerNet/sing-box/releases/latest" 2>/dev/null || true)
      ver="${tag##*/tag/v}"
    fi
    [[ $ver =~ ^[0-9]+\.[0-9]+(\.[0-9]+)?(-(alpha|beta|rc)\.[0-9]+)?$ ]] || die "$(L '无法获取 singbox 最新版本号（请确认服务器可以访问 GitHub）' 'Failed to fetch latest singbox version from GitHub')"
  fi
  local ver_base major minor
  ver_base="${ver%%-*}"
  major=$(cut -d. -f1 <<<"$ver_base")
  minor=$(cut -d. -f2 <<<"$ver_base")
  ((10#$major > 1 || (10#$major == 1 && 10#$minor >= SINGBOX_MIN_MINOR))) || die "$(L "需要 singbox 1.${SINGBOX_MIN_MINOR}+（当前检测到 $ver）" "singbox 1.${SINGBOX_MIN_MINOR}+ is required (got $ver)")"

  local suffix sb_found sb_ok=0
  for suffix in "" "-musl" "-glibc"; do
    tmp=$(mktemp -d /tmp/sg-core.XXXXXX)
    url="https://github.com/SagerNet/sing-box/releases/download/v${ver}/sing-box-${ver}-linux-${arch}${suffix}.tar.gz"
    if curl -fsSL --retry 3 --connect-timeout 15 --max-time 180 "$url" | tar -xz -C "$tmp" 2>/dev/null; then
      sb_found=$(find "$tmp" -type f -name sing-box | head -n1)
      if [[ -n $sb_found ]]; then
        install -m 755 "$sb_found" "$CORE_BIN"
        if "$CORE_BIN" version >/dev/null 2>&1; then
          sb_ok=1
          rm -rf "$tmp"
          break
        fi
      fi
    fi
    rm -rf "$tmp"
  done
  ((sb_ok)) || die "$(L "下载或运行 singbox 失败（v${ver} ${arch}）" "Failed to download or run singbox (v${ver} ${arch})")"
  info "singbox v${ver} -> $CORE_BIN"

  # 2. Install SingGate binary (from --binary or GitHub Releases)
  if [[ -n $LOCAL_BINARY ]]; then
    [[ -f $LOCAL_BINARY ]] || die "$(L "本地二进制不存在：$LOCAL_BINARY" "Local binary not found: $LOCAL_BINARY")"
    install -m 755 "$LOCAL_BINARY" "$SELF_BIN"
  else
    tmp=$(mktemp -d /tmp/sg-bin.XXXXXX)
    url="https://github.com/${REPO_SLUG}/releases/download/v${SG_VERSION}/singgate-linux-${arch}.tar.gz"
    curl -fsSL --retry 3 --connect-timeout 15 --max-time 180 "$url" | tar -xz -C "$tmp" \
      || { rm -rf "$tmp"; die "$(L "下载 SingGate 失败：$url" "Failed to download SingGate: $url")"; }
    local sg_found
    sg_found=$(find "$tmp" -type f -name singgate | head -n1)
    [[ -n $sg_found ]] || { rm -rf "$tmp"; die "$(L '压缩包中未找到 singgate 可执行文件' 'singgate binary not found in archive')"; }
    install -m 755 "$sg_found" "$SELF_BIN"
    if [[ -f "$tmp/install.sh" ]]; then
      install -m 755 "$tmp/install.sh" "$ROOT_DIR/install.sh" 2>/dev/null || true
    fi
    rm -rf "$tmp"
  fi
  ln -sfn "$SELF_BIN" "$SELF_LINK"
  if [[ -n $LOCAL_BINARY && -f ${BASH_SOURCE[0]:-} ]]; then
    install -m 755 "${BASH_SOURCE[0]}" "$ROOT_DIR/install.sh" 2>/dev/null || true
  fi
  info "singgate v${SG_VERSION} -> $SELF_BIN"
}

prepare_manual_cert() {
  [[ $CERT_MODE == manual ]] || return 0
  log "$(L '校验手动证书' 'Validating manual certificate')"
  local choice selected ans
  local -a verify
  while :; do
    if has_tty && [[ -z $MANUAL_CERT && -z $MANUAL_KEY ]]; then
      printf '%s\n' "$(L '1. 使用服务器已有证书' '1. Use existing server certificate')" \
        "$(L '2. 上传证书文件' '2. Upload certificate files')" >/dev/tty
      choice=$(ask "$(L '请选择 [1/2]（q 取消）：' 'Choose [1/2] (q to cancel): ')" 1)
      case $choice in
        1)
          MANUAL_CERT=$(ask "$(L '证书链绝对路径：' 'Certificate chain absolute path: ')")
          MANUAL_KEY=$(ask "$(L '私钥绝对路径：' 'Private key absolute path: ')")
          if [[ -z $MANUAL_CERT || -z $MANUAL_KEY ]]; then MANUAL_CERT=""; MANUAL_KEY=""; continue; fi ;;
        2)
          printf '%s %s/certs/\n%s\n' "$(L '证书目录已创建：' 'Certificate directory ready:')" "$ROOT_DIR" \
            "$(L '请上传 fullchain.pem 和 privkey.pem' 'Upload fullchain.pem and privkey.pem')" >/dev/tty
          ans=$(ask "$(L '上传后按回车检测（q 取消）：' 'Press Enter to check (q to cancel): ')")
          if [[ $ans == [qQ]* ]]; then exit 0; fi ;;
        q|Q) exit 0 ;;
        *) continue ;;
      esac
    fi
    verify=(verify-cert --select --domain "$DOMAIN" --server-ip "$SERVER_IP" --cert-file "$MANUAL_CERT" --key-file "$MANUAL_KEY")
    if has_tty; then
      if ! selected=$(SINGGATE_LANG="$SG_LANG" "$SELF_BIN" "${verify[@]}" --interactive </dev/tty); then
        MANUAL_CERT=""; MANUAL_KEY=""; DOMAIN=""
        continue
      fi
    else
      selected=$(SINGGATE_LANG="$SG_LANG" "$SELF_BIN" "${verify[@]}") || die "$(L '手动证书校验失败' 'Manual certificate validation failed')"
    fi
    [[ -n $selected ]] || die "$(L '未识别证书地址' 'No certificate address selected')"
    DOMAIN="$selected"
    info "$(L '证书校验通过，面板地址将使用' 'Certificate verified, panel host:') $DOMAIN"
    return 0
  done
}

write_systemd_units() {
  cat > /etc/systemd/system/singgate-core.service <<'EOF'
[Unit]
Description=singbox proxy server - SingGate
Documentation=https://sing-box.sagernet.org/en/docs/
After=network-online.target nss-lookup.target
Wants=network-online.target

[Service]
Type=simple
User=sing-box
Group=sing-box
WorkingDirectory=/etc/singgate
CapabilityBoundingSet=CAP_NET_ADMIN CAP_NET_BIND_SERVICE CAP_DAC_READ_SEARCH
AmbientCapabilities=CAP_NET_ADMIN CAP_NET_BIND_SERVICE CAP_DAC_READ_SEARCH
NoNewPrivileges=true
ExecStartPre=/etc/singgate/sing-box check -c /etc/singgate/config.json
ExecStart=/etc/singgate/sing-box run -c /etc/singgate/config.json
ExecReload=/bin/sh -c 'kill -HUP $MAINPID'
Restart=on-failure
RestartSec=5
LimitNOFILE=1048576

[Install]
WantedBy=multi-user.target
EOF

  cat > /etc/systemd/system/singgate.service <<'EOF'
[Unit]
Description=SingGate HTTPS web panel
After=network-online.target singgate-core.service
Wants=network-online.target

[Service]
Type=simple
WorkingDirectory=/etc/singgate
ExecStart=/etc/singgate/bin/singgate serve
Restart=on-failure
RestartSec=3
PrivateTmp=true
NoNewPrivileges=true

[Install]
WantedBy=multi-user.target
EOF
  chmod 644 /etc/systemd/system/singgate-core.service /etc/systemd/system/singgate.service
  systemctl daemon-reload
}

open_firewall_ports() {
  local specs=("$@")
  ((${#specs[@]})) || return 0
  if command -v ufw >/dev/null 2>&1 && LC_ALL=C ufw status 2>/dev/null | grep -q '^Status: active'; then
    local st
    st=$(LC_ALL=C ufw status 2>/dev/null || true)
    local p
    for p in "${specs[@]}"; do
      grep -qE "^${p}[[:space:]]+ALLOW" <<<"$st" && continue
      ufw allow "$p" >/dev/null 2>&1 || true
    done
    info "$(L "已通过 ufw 放行：${specs[*]}" "Allowed via ufw: ${specs[*]}")"
  elif command -v firewall-cmd >/dev/null 2>&1 && firewall-cmd --state >/dev/null 2>&1; then
    local p
    for p in "${specs[@]}"; do
      firewall-cmd --permanent --query-port="$p" >/dev/null 2>&1 && continue
      firewall-cmd --permanent --add-port="$p" >/dev/null 2>&1 || true
    done
    firewall-cmd --reload >/dev/null 2>&1 || true
    info "$(L "已通过 firewalld 放行：${specs[*]}" "Allowed via firewalld: ${specs[*]}")"
  fi
}

cleanup_failed_install() {
  systemctl disable --now singgate singgate-core >/dev/null 2>&1 || true
  rm -f "$ROOT_DIR/state.json" "$ROOT_DIR/panel.json" "$ROOT_DIR/config.json"
}

json_str() {
  sed -n "s/^[[:space:]]*\"$1\"[[:space:]]*:[[:space:]]*\"\([^\"]*\)\".*/\1/p" "$2" | head -n1
}

json_num() {
  sed -n "s/^[[:space:]]*\"$1\"[[:space:]]*:[[:space:]]*\([0-9]*\).*/\1/p" "$2" | head -n1
}

main() {
  parse_args "$@"
  pick_language
  check_os
  # Resolve before a reinstall can remove a working configuration.
  local deps_ready=0
  if [[ -z $LOCAL_BINARY && -z $SG_RELEASE_TAG ]] && ! command -v curl >/dev/null 2>&1; then
    install_deps
    deps_ready=1
  fi
  resolve_singgate_release
  interactive_setup
  ((deps_ready)) || install_deps
  detect_ip
  check_existing
  if [[ $CERT_MODE == ip || $CERT_MODE == port ]]; then select_acme_port; fi
  preflight_checks
  install_binaries
  prepare_manual_cert

  log "$(L '生成初始配置与默认 Hysteria2 节点' 'Generating initial config and default Hysteria2 node')"
  # Keep the path in scope for the EXIT trap after main returns.
  summary_file=$(mktemp /tmp/sg-summary.XXXXXX)
  chmod 600 "$summary_file"
  trap 'rm -f "$summary_file"' EXIT

  while :; do
    local init_args=(
      --cert-mode "$CERT_MODE"
      --domain "$DOMAIN"
      --server-ip "$SERVER_IP"
      --tls "$TLS_ENV"
      --lang "$SG_LANG"
      --out-secrets "$summary_file"
    )
    if [[ $CERT_MODE == manual ]]; then init_args+=(--cert-file "$MANUAL_CERT" --key-file "$MANUAL_KEY"); fi
    [[ -n $PANEL_PORT ]] && init_args+=(--panel-port "$PANEL_PORT")
    [[ -n $ACME_SERVER ]] && init_args+=(--acme-server "$ACME_SERVER")

    SG_ACME_PORT="$ACME_PORT" SG_CF_TOKEN="$CF_TOKEN" "$SELF_BIN" install-init "${init_args[@]}" \
      || { cleanup_failed_install; die "$(L '初始化配置失败' 'Failed to initialize config')"; }
    chown root:sing-box "$ROOT_DIR/config.json" 2>/dev/null || true
    chmod 640 "$ROOT_DIR/config.json"

    local p_port n_port fw_specs=()
    p_port=$(json_num panel_port "$summary_file")
    n_port=$(json_num node_port "$summary_file")
    if ((ACME_PORT)); then fw_specs+=("${ACME_PORT}/tcp"); fi
    fw_specs+=("${p_port}/tcp" "${n_port}/udp")

    log "$(L '配置系统服务与防火墙' 'Configuring systemd services and firewall')"
    write_systemd_units
    if ((ACME_PORT)); then open_firewall_ports "${ACME_PORT}/tcp"; fi

    # Start sing-box core and wait until a real HTTPS certificate is issued (never use temp/self-signed certs).
    log "$(L '启动 singbox 并等待证书签发' 'Starting singbox and waiting for HTTPS certificate')"
    systemctl enable --now singgate-core >/dev/null 2>&1 \
      || { cleanup_failed_install; journalctl -u singgate-core -n 20 --no-pager >&2 || true; die "$(L 'singbox 启动失败' 'singbox failed to start')"; }

    if [[ $CERT_MODE != manual ]]; then
      local cert_out=""
      if ! cert_out=$("$SELF_BIN" wait-cert --timeout 120 2>&1); then
        cleanup_failed_install
        if [[ -n $CF_TOKEN ]]; then cert_out=${cert_out//"$CF_TOKEN"/***} ; fi
        printf '%s\n' "$cert_out" | tail -n 15 >&2
        if ((ACME_PORT)) && offer_dns; then
          TOTAL=$((TOTAL + 3))
          preflight_checks
          continue
        fi
        die "$(L 'HTTPS 证书申请失败，安装已停止（未残留配置，修复后可直接重跑安装命令）' 'HTTPS certificate issuance failed; installation aborted cleanly so you can fix and re-run')"
      fi
      info "$(L 'HTTPS 证书已就绪' 'HTTPS certificate is ready')"
    fi

    break
  done
  open_firewall_ports "${p_port}/tcp" "${n_port}/udp"

  log "$(L '启动管理面板并校验服务状态' 'Starting panel and verifying services')"
  systemctl enable --now singgate >/dev/null 2>&1 \
    || die "$(L '管理面板启动失败' 'Failed to start panel service')"

  "$SELF_BIN" verify || {
    journalctl -u singgate -n 20 --no-pager >&2 || true
    die "$(L '安装后健康检查未通过' 'Post-install verification failed')"
  }

  local panel_url sub_url pass
  panel_url=$(json_str panel_url "$summary_file")
  sub_url=$(json_str sub_url "$summary_file")
  pass=$(json_str password "$summary_file")

  printf '\n\033[1;32m✔ %s (SingGate v%s)\033[0m\n' "$(L '安装完成' 'Installation complete')" "$SG_VERSION"
  printf '%s %s\n' "$(L '请在云服务商防火墙放行端口：' 'Open these ports in your cloud firewall:')" "${fw_specs[*]}"
  if [[ ${SG_DEPLOY_RESULT:-} == 1 ]]; then
    printf 'SG_PANEL_RESULT %s %s\n' "$panel_url" "$pass"
    return 0
  fi
  printf '%s \033[1;36m%s\033[0m\n' "$(L '管理面板：' 'Panel URL:')" "$panel_url"
  printf '%s admin\n' "$(L '用户名：' 'Username:')"
  printf '%s %s%s\n' "$(L '密码：' 'Password:')" "$pass" "$(L '（仅显示一次）' ' (shown once)')"
  printf '%s \033[1;36m%s\033[0m\n' "$(L '订阅链接：' 'Subscription:')" "$sub_url"
  if [[ $TLS_ENV == staging && $CERT_MODE != manual ]]; then
    warn "$(L '当前为 Let'\''s Encrypt 测试证书（staging），客户端可能拒绝连接' 'Using Let'\''s Encrypt staging certificate; clients may reject it')"
  fi
  printf '%s \033[1msinggate\033[0m %s\n' "$(L '运行' 'Run')" "$(L '打开管理菜单' 'to open the management menu')"
}

main "$@"
