#!/usr/bin/env bash
# make build：在本机用 Docker 构建镜像 sub2api:<版本号>（不导出 tar、不上传服务器）。
# 流程：
#   1. 读取版本号（backend/cmd/server/VERSION，读取失败回退 dev）
#   2. 检查 Docker 是否可用
#   3. 用仓库根目录 Dockerfile 构建镜像（多阶段构建，宿主机无需 Go/Node）
set -euo pipefail

# ===== 可按需修改的配置 =====
IMAGE_NAME='sub2api'            # 镜像名
# 目标平台：置空按本机架构构建；例如 linux/amd64
TARGET_PLATFORM="${TARGET_PLATFORM:-}"
# 构建期代理（可选）：例如 http://127.0.0.1:7897；置空则直连
BUILD_PROXY="${BUILD_PROXY:-}"
GO_PROXY="${GO_PROXY:-https://mirrors.aliyun.com/goproxy/,direct}"
# npm 源（可选）：例如 https://registry.npmmirror.com；置空使用 npm 默认源
NPM_CONFIG_REGISTRY="${NPM_CONFIG_REGISTRY:-}"
# ============================

cd "$(dirname "$0")/.."
REPO_ROOT="$(pwd)"

# 1. 版本号：backend/cmd/server/VERSION，读取失败回退 dev
VERSION='dev'
if [ -f backend/cmd/server/VERSION ]; then
    v="$(tr -d '[:space:]' < backend/cmd/server/VERSION)"
    [ -n "$v" ] && VERSION="$v"
fi
TAG="${IMAGE_NAME}:${VERSION}"

echo ""
echo "==> 目标镜像：${TAG}"
if [ -n "${TARGET_PLATFORM}" ]; then
    echo "==> 目标平台：${TARGET_PLATFORM}"
fi
echo "==> 构建上下文：${REPO_ROOT}"
echo ""

# 2. 检查 docker
if ! command -v docker >/dev/null 2>&1; then
    echo '错误：未找到 docker 命令，请先安装并启动 Docker'
    exit 1
fi
if ! docker version --format '{{.Server.Version}}' >/dev/null 2>&1; then
    echo '错误：Docker daemon 不可用（docker version 失败）。请确认 Docker 已启动'
    exit 1
fi

# 3. 构建镜像（构建上下文为整个仓库，根目录 Dockerfile）
set -- docker build
if [ -n "${TARGET_PLATFORM}" ]; then
    set -- "$@" --platform "${TARGET_PLATFORM}"
fi
if [ -n "${BUILD_PROXY}" ]; then
    set -- "$@" --network=host \
        --build-arg "HTTP_PROXY=${BUILD_PROXY}" \
        --build-arg "HTTPS_PROXY=${BUILD_PROXY}" \
        --build-arg 'NO_PROXY=127.0.0.1,localhost'
fi
set -- "$@" --build-arg "GOPROXY=${GO_PROXY}"
if [ -n "${NPM_CONFIG_REGISTRY}" ]; then
    set -- "$@" --build-arg "NPM_CONFIG_REGISTRY=${NPM_CONFIG_REGISTRY}"
fi
set -- "$@" -t "$TAG" "$REPO_ROOT"

echo "==> $*"
echo '    （首次构建需下载基础镜像与依赖，耗时较长）'
echo ""
"$@"

echo ""
echo "==> 完成！镜像已构建：${TAG}"
echo "    docker images ${IMAGE_NAME}"
echo "    docker run --rm ${TAG} --help   # 查看启动参数"
