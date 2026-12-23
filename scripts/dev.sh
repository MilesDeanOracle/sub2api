#!/usr/bin/env bash
# make dev：先通过 SSH 隧道把远程后端服务转发到本机，再启动前端开发服务器。
#
# 用法：make dev port=8090（也兼容 make dev 8099 / make dev PORT=8090，不传则使用下方 REMOTE_PORT 默认值）
#
# 流程：
#   1. 提示输入 SSH 用户名（密码由 ssh 在连接时提示输入，脚本不保存密码）
#   2. 后台建立隧道 127.0.0.1:8099 -> 隧道服务器 43.254.164.2:22 上的后端服务
#   3. 以 VITE_DEV_PROXY_TARGET=http://127.0.0.1:8099 启动 vite 开发服务器
#   4. 前端退出（Ctrl+C）时自动关闭隧道
set -euo pipefail

# ===== 可按需修改的配置 =====
TUNNEL_HOST="43.254.164.2"     # 隧道服务器地址
SSH_PORT="22"                  # 隧道服务器 SSH 端口
LOCAL_PORT="8099"              # 本机访问后端的端口
REMOTE_HOST="127.0.0.1"        # 后端服务在隧道服务器上的地址
REMOTE_PORT="8099"             # 后端服务在隧道服务器上的端口
# ============================

# 第一个参数：远程后端端口（可选），覆盖上方 REMOTE_PORT 默认值
if [ -n "${1:-}" ]; then
  if ! [[ "$1" =~ ^[0-9]+$ ]] || [ "$1" -lt 1 ] || [ "$1" -gt 65535 ]; then
    echo "错误：端口必须是 1-65535 的数字，收到 '$1'"
    exit 1
  fi
  REMOTE_PORT="$1"
fi

cd "$(dirname "$0")/.."

BACKEND_URL="http://127.0.0.1:${LOCAL_PORT}"

# 避免把已经占用本地端口的其他服务误判为本次 SSH 隧道。
if (exec 3<>"/dev/tcp/127.0.0.1/${LOCAL_PORT}") 2>/dev/null; then
  echo "错误：本机端口 ${LOCAL_PORT} 已被占用，请先关闭占用该端口的服务。"
  exit 1
fi

# 1. 输入用户名；密码在 ssh 连接时由 ssh 自己提示，不在脚本中出现
read -rp "SSH 用户名: " SSH_USER
if [ -z "$SSH_USER" ]; then
  echo "错误：用户名不能为空"
  exit 1
fi

echo
echo "==> 建立隧道 ${BACKEND_URL} -> ${SSH_USER}@${TUNNEL_HOST}:${SSH_PORT} -> ${REMOTE_HOST}:${REMOTE_PORT}"
echo "==> 连接时会提示输入密码（输入时不回显，属正常现象）"
echo

# 2. 后台建立隧道；-N 只做端口转发不执行远程命令，绑定本机回环避免暴露到局域网
ssh -N \
  -p "${SSH_PORT}" \
  -o ExitOnForwardFailure=yes \
  -o StrictHostKeyChecking=accept-new \
  -o ServerAliveInterval=30 \
  -o ServerAliveCountMax=3 \
  -L "127.0.0.1:${LOCAL_PORT}:${REMOTE_HOST}:${REMOTE_PORT}" \
  "${SSH_USER}@${TUNNEL_HOST}" &
TUNNEL_PID=$!

cleanup() {
  echo
  echo "==> 关闭 SSH 隧道（PID ${TUNNEL_PID}）"
  kill "${TUNNEL_PID}" 2>/dev/null || true
}
trap cleanup EXIT INT TERM

# 3. 等待 SSH 认证并监听端口，避免密码提示被 Vite 日志覆盖。
deadline=$((SECONDS + 120))
while true; do
  if ! kill -0 "${TUNNEL_PID}" 2>/dev/null; then
    echo "错误：隧道建立失败（请检查用户名/密码，或本机能否访问 ${TUNNEL_HOST}:${SSH_PORT}）"
    exit 1
  fi
  if (exec 3<>"/dev/tcp/127.0.0.1/${LOCAL_PORT}") 2>/dev/null; then
    break
  fi
  if (( SECONDS >= deadline )); then
    echo "错误：等待 SSH 隧道超时，未启动前端。请重新运行 make dev 并及时完成认证。"
    exit 1
  fi
  sleep 0.5
done

# pnpm 不在 PATH 时回退到 corepack pnpm（Node 自带 corepack）
pnpm_cmd() {
  if command -v pnpm >/dev/null 2>&1; then
    pnpm "$@"
  elif command -v corepack >/dev/null 2>&1; then
    corepack pnpm "$@"
  else
    echo "错误：未找到 pnpm，请先安装（npm i -g pnpm 或 corepack enable）" >&2
    return 127
  fi
}

# 4. 启动前端开发服务器，API 代理指向隧道后的后端
echo "==> 隧道就绪，后端地址：${BACKEND_URL}"
echo "==> 启动前端开发服务器（Ctrl+C 退出并自动断开隧道）"
echo
export VITE_DEV_PROXY_TARGET="${BACKEND_URL}"
pnpm_cmd --dir frontend run dev
