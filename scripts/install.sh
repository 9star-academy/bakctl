#!/usr/bin/env bash
set -euo pipefail

REPO="9star-academy/bakctl"
BIN_NAME="bakctl"
INSTALL_DIR="${BAKCTL_INSTALL_DIR:-/usr/local/bin}"

# TrueColor / 256color / plain terminal styling (bakctl palette: Mineral Teal #4EA8A2 + Warm Sand #D4A76A)
C_RESET=''; C_ACCENT=''; C_SHADOW=''; C_BOLD=''; C_DIM=''; C_OK=''
if [[ -t 1 && ${TERM:-dumb} != dumb && -z ${NO_COLOR:-} ]]; then
  C_RESET=$'\033[0m'
  case "${COLORTERM:-}:${TERM:-}" in
    truecolor:*|24bit:*|*:xterm-kitty|*:xterm-ghostty|*:*direct*)
      C_ACCENT=$'\033[38;2;78;168;162m'
      C_SHADOW=$'\033[38;2;40;86;83m'
      C_BOLD=$'\033[1;38;2;236;236;232m'
      C_DIM=$'\033[38;2;122;127;133m'
      C_OK=$'\033[38;2;103;189;157m'
      ;;
    *:*-256color*)
      C_ACCENT=$'\033[38;5;73m'
      C_SHADOW=$'\033[38;5;23m'
      C_BOLD=$'\033[1;38;5;255m'
      C_DIM=$'\033[38;5;244m'
      C_OK=$'\033[38;5;114m'
      ;;
    *)
      C_ACCENT=$'\033[36m'; C_SHADOW=$'\033[90m'; C_BOLD=$'\033[1;37m'
      C_DIM=$'\033[90m'; C_OK=$'\033[32m'
      ;;
  esac
fi

print_logo() {
  local line
  while IFS= read -r line; do
    if [[ -n $C_ACCENT ]]; then
      line=${line//█/${C_ACCENT}█${C_RESET}}
      line=${line//╔/${C_SHADOW}╔${C_RESET}}
      line=${line//╗/${C_SHADOW}╗${C_RESET}}
      line=${line//╚/${C_SHADOW}╚${C_RESET}}
      line=${line//╝/${C_SHADOW}╝${C_RESET}}
      line=${line//═/${C_SHADOW}═${C_RESET}}
      line=${line//║/${C_SHADOW}║${C_RESET}}
    fi
    printf '%s\n' "$line"
  done <<'EOF'
██████╗  █████╗ ██╗  ██╗ ██████╗████████╗██╗     
██╔══██╗██╔══██╗██║ ██╔╝██╔════╝╚══██╔══╝██║     
██████╔╝███████║█████╔╝ ██║        ██║   ██║     
██╔══██╗██╔══██║██╔═██╗ ██║        ██║   ██║     
██████╔╝██║  ██║██║  ██╗╚██████╗   ██║   ███████╗
╚═════╝ ╚═╝  ╚═╝╚═╝  ╚═╝ ╚═════╝   ╚═╝   ╚══════╝
EOF
}

fail() { echo "错误: $*" >&2; exit 1; }
command -v curl >/dev/null || fail "需要 curl"
OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"
case "$ARCH" in
  x86_64|amd64) ARCH="amd64" ;;
  aarch64|arm64) ARCH="arm64" ;;
  *) fail "不支持的架构 $ARCH" ;;
esac
case "$OS" in linux|darwin) ;; *) fail "不支持的操作系统 $OS" ;; esac

TAG="${BAKCTL_VERSION:-}"
if [ -z "$TAG" ]; then
  RELEASE="$(curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest")" || fail "无法查询最新版本；可用 BAKCTL_VERSION 指定版本"
  TAG="$(printf '%s\n' "$RELEASE" | sed -nE 's/.*"tag_name"[[:space:]]*:[[:space:]]*"([^"]+)".*/\1/p' | head -n 1)"
fi
[[ "$TAG" =~ ^v[0-9][A-Za-z0-9._-]*$ ]] || fail "无效的发布版本"
FILE="${BIN_NAME}-${OS}-${ARCH}"
BASE_URL="https://github.com/${REPO}/releases/download/${TAG}"
WORK_DIR="$(mktemp -d)"
INSTALL_TMP=""
trap 'rm -rf "$WORK_DIR"; if [ -n "$INSTALL_TMP" ]; then rm -f "$INSTALL_TMP"; fi' EXIT

curl -fsSL "${BASE_URL}/${FILE}" -o "$WORK_DIR/$FILE" || fail "二进制下载失败"
curl -fsSL "${BASE_URL}/SHA256SUMS" -o "$WORK_DIR/SHA256SUMS" || fail "发布缺少 SHA256SUMS；请使用包含校验和的新版本或从源码构建"
EXPECTED="$(awk -v file="$FILE" '$2 == file { print $1 }' "$WORK_DIR/SHA256SUMS")"
[[ "$EXPECTED" =~ ^[0-9a-fA-F]{64}$ ]] || fail "发布校验和缺失或格式错误"
if command -v sha256sum >/dev/null; then
  ACTUAL="$(sha256sum "$WORK_DIR/$FILE" | awk '{print $1}')"
elif command -v shasum >/dev/null; then
  ACTUAL="$(shasum -a 256 "$WORK_DIR/$FILE" | awk '{print $1}')"
else
  fail "需要 sha256sum 或 shasum"
fi
[ "$ACTUAL" = "$EXPECTED" ] || fail "下载文件校验失败，未替换已安装版本"

mkdir -p "$INSTALL_DIR" || fail "无法创建安装目录；请使用 sudo 或设置 BAKCTL_INSTALL_DIR"
[ ! -d "$INSTALL_DIR/$BIN_NAME" ] || fail "安装目标是目录，拒绝替换: $INSTALL_DIR/$BIN_NAME"
INSTALL_TMP="$(mktemp "$INSTALL_DIR/.bakctl.XXXXXX")" || fail "安装目录不可写；请使用 sudo 或设置 BAKCTL_INSTALL_DIR"
install -m 0755 "$WORK_DIR/$FILE" "$INSTALL_TMP"
mv -f "$INSTALL_TMP" "$INSTALL_DIR/$BIN_NAME"
INSTALL_TMP=""

printf '\n'
print_logo
printf '%b%s %s%b %b— 文件、SQLite、PostgreSQL 加密冷备与按日恢复%b\n' "$C_BOLD" "$BIN_NAME" "$TAG" "$C_RESET" "$C_DIM" "$C_RESET"
printf '%b作者：%b%s%b  |  GitHub：%bhttps://github.com/%s\n' "$C_DIM" "$C_ACCENT" "tangbaichuan" "$C_DIM" "$C_RESET" "$REPO"
printf '%b────────────────────────────────────────────────────────────────────────────%b\n' "$C_DIM" "$C_RESET"
printf '%b✓%b [1/3] 环境校验  %s · %s\n' "$C_OK" "$C_RESET" "$OS" "$ARCH"
printf '%b✓%b [2/3] 校验产物  %s · SHA256SUMS 通过\n' "$C_OK" "$C_RESET" "$FILE"
printf '%b✓%b [3/3] 安装完成  %s %s 已安装至 %s\n\n' "$C_OK" "$C_RESET" "$BIN_NAME" "$TAG" "$INSTALL_DIR/$BIN_NAME"
printf '%b九星学院工具链（github.com/9star-academy）%b\n' "$C_DIM" "$C_RESET"
printf '  %bShellReady   服务器终端与 BBR%b\n' "$C_DIM" "$C_RESET"
printf '  %bservctl      常驻服务托管%b\n' "$C_DIM" "$C_RESET"
printf '%b> bakctl       加密备份与恢复                [当前 %s]%b\n' "$C_ACCENT" "$TAG" "$C_RESET"
printf '  %bcronctl      定时任务与告警%b\n\n' "$C_DIM" "$C_RESET"
printf '%b输入%b %bsudo bakctl%b %b打开菜单，或%b %bbakctl --help%b %b查看命令。%b\n' \
  "$C_DIM" "$C_RESET" "$C_BOLD" "$C_RESET" "$C_DIM" "$C_RESET" "$C_BOLD" "$C_RESET" "$C_DIM" "$C_RESET"
