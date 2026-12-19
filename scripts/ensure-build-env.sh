#!/usr/bin/env bash
# make build 前置检查：确保 Go、Node.js、pnpm 与前端依赖可用，
# 缺失或版本不满足时自动安装（支持 Linux 与 macOS）。
set -euo pipefail

cd "$(dirname "$0")/.."
REPO_ROOT="$(pwd)"

GO_VERSION="$(awk '/^go[[:space:]]/{print $2; exit}' backend/go.mod 2>/dev/null || true)"
GO_VERSION="${GO_VERSION:-1.27.5}"
case "$GO_VERSION" in
    *.*.*) ;;
    *.*) GO_VERSION="${GO_VERSION}.0" ;;
esac
NODE_MAJOR=24
PNPM_VERSION='11.12.0'

log() { printf '==> %s\n' "$*"; }
warn() { printf '警告：%s\n' "$*" >&2; }
die() { printf '错误：%s\n' "$*" >&2; exit 1; }

SUDO=''
if [ "$(id -u)" -ne 0 ] && command -v sudo >/dev/null 2>&1; then
    SUDO='sudo'
fi
as_root() {
    if [ "$(id -u)" -eq 0 ]; then
        "$@"
    elif [ -n "$SUDO" ]; then
        $SUDO "$@"
    else
        die "需要 root 权限执行：$*"
    fi
}

version_ge() {
    awk -v a="$1" -v b="$2" 'BEGIN {
        na = split(a, x, "."); nb = split(b, y, ".");
        for (i = 1; i <= 3; i++) {
            xi = (i <= na ? x[i] : 0) + 0;
            yi = (i <= nb ? y[i] : 0) + 0;
            if (xi > yi) exit 0;
            if (xi < yi) exit 1;
        }
        exit 0;
    }'
}

download() {
    local url="$1" dest="$2"
    if command -v curl >/dev/null 2>&1; then
        curl -fL --retry 3 --connect-timeout 15 --max-time 600 -o "$dest" "$url"
    elif command -v wget >/dev/null 2>&1; then
        wget -T 30 -O "$dest" "$url"
    else
        die '需要 curl 或 wget 才能下载安装包'
    fi
}

http_get() {
    local url="$1"
    if command -v curl >/dev/null 2>&1; then
        curl -fsSL --connect-timeout 15 --max-time 60 "$url"
    elif command -v wget >/dev/null 2>&1; then
        wget -q -T 30 -O- "$url"
    else
        die '需要 curl 或 wget 才能下载安装包'
    fi
}

sha256_of() {
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum "$1" | awk '{print $1}'
    elif command -v shasum >/dev/null 2>&1; then
        shasum -a 256 "$1" | awk '{print $1}'
    fi
}

ensure_base_tools() {
    [ "$(uname -s)" = 'Linux' ] || return 0
    local need=''
    if ! command -v curl >/dev/null 2>&1 && ! command -v wget >/dev/null 2>&1; then
        need='curl'
    fi
    if ! command -v tar >/dev/null 2>&1; then
        need="${need:+$need }tar"
    fi
    if [ ! -f /etc/ssl/certs/ca-certificates.crt ] && [ ! -d /etc/ssl/certs ]; then
        need="${need:+$need }ca-certificates"
    fi
    [ -n "$need" ] || return 0

    log "安装基础工具：${need}"
    if command -v apt-get >/dev/null 2>&1; then
        as_root env DEBIAN_FRONTEND=noninteractive apt-get update -y
        # shellcheck disable=SC2086
        as_root env DEBIAN_FRONTEND=noninteractive apt-get install -y $need ca-certificates
    elif command -v dnf >/dev/null 2>&1; then
        # shellcheck disable=SC2086
        as_root dnf install -y $need
    elif command -v yum >/dev/null 2>&1; then
        # shellcheck disable=SC2086
        as_root yum install -y $need
    elif command -v apk >/dev/null 2>&1; then
        # shellcheck disable=SC2086
        as_root apk add --no-cache $need
    else
        die "未识别的包管理器，请手动安装：${need}"
    fi
}

ensure_go() {
    local cur=''
    if command -v go >/dev/null 2>&1; then
        cur="$(go version 2>/dev/null | awk '{print $3}' | sed 's/^go//')"
    fi
    if [ -n "$cur" ] && version_ge "$cur" "$GO_VERSION"; then
        log "Go 已安装：${cur}"
        return 0
    fi
    if [ -z "$cur" ] && [ -x /usr/local/go/bin/go ]; then
        cur="$(/usr/local/go/bin/go version | awk '{print $3}' | sed 's/^go//')"
        if version_ge "$cur" "$GO_VERSION"; then
            log "检测到 /usr/local/go 中的 Go ${cur}，补充 PATH 软链"
            as_root mkdir -p /usr/local/bin
            as_root ln -sf /usr/local/go/bin/go /usr/local/bin/go
            as_root ln -sf /usr/local/go/bin/gofmt /usr/local/bin/gofmt
            return 0
        fi
    fi

    log "安装 Go ${GO_VERSION} ..."
    ensure_base_tools

    local os arch archive url tmpd ok=0
    os="$(uname -s | tr '[:upper:]' '[:lower:]')"
    arch="$(uname -m)"
    case "$arch" in
        x86_64|amd64) arch='amd64' ;;
        arm64|aarch64) arch='arm64' ;;
        *) die "不支持的 CPU 架构：${arch}" ;;
    esac
    archive="go${GO_VERSION}.${os}-${arch}.tar.gz"
    tmpd="$(mktemp -d)"
    for url in \
        "https://mirrors.aliyun.com/golang/${archive}" \
        "https://mirrors.tuna.tsinghua.edu.cn/golang/${archive}" \
        "https://go.dev/dl/${archive}" \
        "https://golang.google.cn/dl/${archive}"; do
        log "下载 ${url}"
        if download "$url" "${tmpd}/${archive}" 2>/dev/null && tar -tzf "${tmpd}/${archive}" >/dev/null 2>&1; then
            ok=1
            break
        fi
        rm -f "${tmpd}/${archive}"
    done
    [ "$ok" = '1' ] || { rm -rf "$tmpd"; die 'Go 安装包下载失败'; }

    as_root rm -rf /usr/local/go
    as_root tar -C /usr/local -xzf "${tmpd}/${archive}"
    rm -rf "$tmpd"
    as_root mkdir -p /usr/local/bin
    as_root ln -sf /usr/local/go/bin/go /usr/local/bin/go
    as_root ln -sf /usr/local/go/bin/gofmt /usr/local/bin/gofmt
    command -v go >/dev/null 2>&1 || die 'Go 安装后仍不在 PATH 中，请确认 /usr/local/bin 在 PATH 中'
    log "Go 安装完成：$(go version)"
}

configure_go_env() {
    local proxy sumdb
    proxy="$(go env GOPROXY 2>/dev/null || true)"
    if [ -z "$proxy" ] || [ "$proxy" = 'https://proxy.golang.org,direct' ]; then
        log '配置 GOPROXY=https://mirrors.aliyun.com/goproxy/,direct'
        go env -w GOPROXY='https://mirrors.aliyun.com/goproxy/,direct' >/dev/null 2>&1 || true
    fi
    sumdb="$(go env GOSUMDB 2>/dev/null || true)"
    if [ -z "$sumdb" ] || [ "$sumdb" = 'sum.golang.org' ]; then
        log '配置 GOSUMDB=sum.golang.google.cn'
        go env -w GOSUMDB=sum.golang.google.cn >/dev/null 2>&1 || true
    fi
}

ensure_node() {
    local cur=''
    if command -v node >/dev/null 2>&1; then
        cur="$(node -v 2>/dev/null | sed 's/^v//')"
    fi
    if [ -n "$cur" ] && version_ge "$cur" "${NODE_MAJOR}.0.0" && command -v npm >/dev/null 2>&1; then
        log "Node.js 已安装：v${cur}"
        return 0
    fi

    log "安装 Node.js ${NODE_MAJOR}.x ..."
    ensure_base_tools

    local os arch tmpd base sums filename version url ok=0
    os="$(uname -s | tr '[:upper:]' '[:lower:]')"
    arch="$(uname -m)"
    case "$arch" in
        x86_64|amd64) arch='x64' ;;
        arm64|aarch64) arch='arm64' ;;
        *) die "不支持的 CPU 架构：${arch}" ;;
    esac
    tmpd="$(mktemp -d)"
    for base in \
        "https://mirrors.tuna.tsinghua.edu.cn/nodejs-release" \
        "https://npmmirror.com/mirrors/node" \
        "https://nodejs.org/dist"; do
        sums="$(http_get "${base}/latest-v${NODE_MAJOR}.x/SHASUMS256.txt" 2>/dev/null || true)"
        [ -n "$sums" ] || continue
        filename="$(printf '%s\n' "$sums" | awk '{print $2}' | grep -E "^node-v${NODE_MAJOR}\.[0-9.]+-${os}-${arch}\.tar\.gz$" | head -n 1 || true)"
        [ -n "$filename" ] || continue
        version="${filename#node-v}"
        version="${version%%-*}"
        url="${base}/v${version}/${filename}"
        log "下载 ${url}"
        if download "$url" "${tmpd}/${filename}" 2>/dev/null && tar -tzf "${tmpd}/${filename}" >/dev/null 2>&1; then
            local expected actual
            expected="$(printf '%s\n' "$sums" | awk -v f="$filename" '$2 == f {print $1; exit}')"
            actual="$(sha256_of "${tmpd}/${filename}" || true)"
            if [ -n "$expected" ] && [ -n "$actual" ] && [ "$actual" != "$expected" ]; then
                warn "${filename} 校验和不匹配，重试其他源"
                rm -f "${tmpd}/${filename}"
                continue
            fi
            ok=1
            break
        fi
        rm -f "${tmpd}/${filename}"
    done
    [ "$ok" = '1' ] || { rm -rf "$tmpd"; die 'Node.js 安装包下载失败'; }

    as_root tar -C /usr/local --strip-components=1 -xzf "${tmpd}/${filename}"
    rm -rf "$tmpd"
    hash -r 2>/dev/null || true
    cur="$(node -v 2>/dev/null | sed 's/^v//' || true)"
    if [ -z "$cur" ] || ! version_ge "$cur" "${NODE_MAJOR}.0.0"; then
        die 'Node.js 安装后仍不是所需版本，请确认 /usr/local/bin 在 PATH 中且优先级高于旧版本'
    fi
    log "Node.js 安装完成：$(node -v)"
}

install_pnpm_global() {
    local registry="$1"
    if [ -n "$registry" ]; then
        npm install -g "pnpm@${PNPM_VERSION}" --registry="$registry" --silent
    else
        npm install -g "pnpm@${PNPM_VERSION}" --silent
    fi
}

ensure_pnpm() {
    local cur=''
    if command -v pnpm >/dev/null 2>&1; then
        cur="$(pnpm -v 2>/dev/null || true)"
    fi
    if [ -n "$cur" ] && version_ge "$cur" "$PNPM_VERSION"; then
        log "pnpm 已安装：${cur}"
        return 0
    fi

    log "安装 pnpm ${PNPM_VERSION} ..."
    command -v npm >/dev/null 2>&1 || die '未找到 npm，无法安装 pnpm'
    if ! install_pnpm_global '' >/dev/null 2>&1; then
        if [ "$(id -u)" -ne 0 ] && [ -n "$SUDO" ] && $SUDO npm install -g "pnpm@${PNPM_VERSION}" --silent >/dev/null 2>&1; then
            :
        elif ! install_pnpm_global 'https://registry.npmmirror.com' >/dev/null 2>&1; then
            log 'npm 官方源与 npmmirror 均安装失败'
            install_pnpm_global 'https://registry.npmmirror.com'
        fi
    fi
    hash -r 2>/dev/null || true
    if ! command -v pnpm >/dev/null 2>&1; then
        local pnpm_bin
        pnpm_bin="$(npm prefix -g 2>/dev/null || true)/bin/pnpm"
        if [ -x "$pnpm_bin" ]; then
            as_root ln -sf "$pnpm_bin" /usr/local/bin/pnpm
            hash -r 2>/dev/null || true
        fi
    fi
    command -v pnpm >/dev/null 2>&1 || die 'pnpm 安装完成但不在 PATH 中'
    log "pnpm 安装完成：$(pnpm -v)"
}

ensure_localhost() {
    if command -v getent >/dev/null 2>&1; then
        getent hosts localhost >/dev/null 2>&1 && return 0
    elif grep -Eq '^[[:space:]]*(127\.0\.0\.1|::1)[[:space:]]+([^#]*[[:space:]])?localhost([[:space:]]|$)' /etc/hosts 2>/dev/null; then
        return 0
    fi
    log '修复 localhost 解析：向 /etc/hosts 添加映射'
    if ! grep -Eq '^[[:space:]]*127\.0\.0\.1[[:space:]].*localhost([[:space:]]|$)' /etc/hosts 2>/dev/null; then
        printf '127.0.0.1 localhost\n' | as_root tee -a /etc/hosts >/dev/null
    fi
    if ! grep -Eq '^[[:space:]]*::1[[:space:]].*localhost([[:space:]]|$)' /etc/hosts 2>/dev/null; then
        printf '::1 localhost ip6-localhost ip6-loopback\n' | as_root tee -a /etc/hosts >/dev/null
    fi
    if command -v getent >/dev/null 2>&1 && ! getent hosts localhost >/dev/null 2>&1; then
        warn 'localhost 仍无法解析，请检查 /etc/nsswitch.conf 的 hosts 配置'
    fi
}

ensure_frontend_deps() {
    if [ -f frontend/node_modules/.modules.yaml ] && [ -d frontend/node_modules/.bin ]; then
        return 0
    fi
    log '安装前端依赖（pnpm install --frozen-lockfile）...'
    if ! pnpm --dir frontend install --frozen-lockfile; then
        log '官方 npm 源失败，尝试 npmmirror ...'
        npm_config_registry='https://registry.npmmirror.com' pnpm --dir frontend install --frozen-lockfile
    fi
}

ensure_go
configure_go_env
ensure_node
ensure_pnpm
ensure_localhost
ensure_frontend_deps
log "构建环境就绪：$(go version | awk '{print $3}') / node $(node -v) / pnpm $(pnpm -v)"
