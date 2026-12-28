.PHONY: help version dev dev-local ensure-env build build-backend build-frontend build-docker build-arm up-file test test-backend test-frontend test-frontend-critical test-marketing-upstream

# 裸 make 仍保持编译行为（help 现在是第一个目标，需显式声明默认目标）
.DEFAULT_GOAL := build

ifeq ($(OS),Windows_NT)
# Windows（PowerShell/cmd 下 make 用 cmd 执行命令）：PATH 里没有 bash，
# $(shell) 探测也不可用，统一直接用 corepack pnpm（Node 自带 corepack）
PNPM := corepack pnpm
else
# Linux/macOS：优先用 PATH 里的 pnpm，找不到回退 corepack pnpm
PNPM := $(shell command -v pnpm >/dev/null 2>&1 && echo pnpm || echo corepack pnpm)
endif

FRONTEND_CRITICAL_VITEST := \
	src/i18n/__tests__/localeKeyCompleteness.spec.ts \
	src/api/__tests__/client.spec.ts \
	src/api/__tests__/tokenRefresh.spec.ts \
	src/api/__tests__/keys.bulkUpdate.spec.ts \
	src/composables/__tests__/useModelWhitelist.spec.ts \
	src/components/account/__tests__/OpenAIReferralCell.spec.ts \
	src/components/account/__tests__/OpenAIReferralCell.transport.spec.ts \
	src/components/account/__tests__/OpenAIQuotaResetCell.spark_shadow.spec.ts \
	src/constants/__tests__/platforms.spec.ts \
	src/components/account/__tests__/credentialsBuilder.platformCatalog.spec.ts \
	src/components/account/__tests__/CNProviderQuotaCell.spec.ts \
	src/components/account/__tests__/CreateAccountModal.spec.ts \
	src/components/account/__tests__/EditAccountModal.spec.ts \
	src/components/account/__tests__/credentialsBuilder.spec.ts \
	src/components/account/__tests__/OpenCodeGoProtocolRulesEditor.spec.ts \
	src/components/keys/__tests__/BulkEditKeysModal.spec.ts \
	src/components/admin/user/__tests__/UserPlatformQuotaModal.spec.ts \
	src/views/user/__tests__/KeysView.spec.ts \
	src/api/__tests__/channelMonitorV2.spec.ts \
	src/views/auth/__tests__/LinuxDoCallbackView.spec.ts \
	src/views/auth/__tests__/WechatCallbackView.spec.ts \
	src/views/user/__tests__/PaymentView.spec.ts \
	src/views/user/__tests__/PaymentResultView.spec.ts \
	src/views/user/__tests__/ChannelStatusView.mode.spec.ts \
	src/components/user/profile/__tests__/ProfileInfoCard.spec.ts \
	src/components/user/profile/__tests__/ProfileIdentityBindingsSection.spec.ts \
	src/views/admin/__tests__/SettingsView.spec.ts \
	src/features/channel-monitor-v2/__tests__/designSystem.structure.spec.ts \
	src/features/channel-monitor-v2/__tests__/monitorFormat.spec.ts \
	src/features/channel-monitor-v2/__tests__/monitorZoom.spec.ts \
	src/components/admin/channel/__tests__/PricingEntryCard.modelDefaultPrice.spec.ts

## 用法: make <target>
##
## 可用命令:
ifeq ($(OS),Windows_NT)
help: ## 显示所有可用命令
	@powershell -NoProfile -ExecutionPolicy Bypass -File scripts/make-help.ps1
else
help: ## 显示所有可用命令
	@awk -F ':.*##' '/^##/ { sub(/^## */, ""); print $$0; next } /^[a-zA-Z0-9_-]+:.*##/ { if (!seen[$$1]++) { sub(/^ +/, "", $$2); printf "  \033[36m%-24s\033[0m %s\n", $$1, $$2 } }' $(MAKEFILE_LIST)
endif

ifeq ($(OS),Windows_NT)
version: ## 查看当前项目版本（优先使用精确匹配的发布 tag，否则读取 backend/cmd/server/VERSION）
	@powershell -NoProfile -ExecutionPolicy Bypass -File backend/scripts/resolve-version.ps1
else
version: ## 查看当前项目版本（优先使用精确匹配的发布 tag，否则读取 backend/cmd/server/VERSION）
	@bash backend/scripts/resolve-version.sh
endif

# make dev port=8090：用 port 变量指定生产服务端口（也兼容 make dev 8090 / make dev PORT=8090）
# 需生成一条空规则吞掉这个多余 goal，否则 make 会把端口数字当作目标去构建
ifeq ($(firstword $(MAKECMDGOALS)),dev)
DEV_PORT := $(if $(port),$(port),$(if $(PORT),$(PORT),$(word 2,$(MAKECMDGOALS))))
ifneq ($(DEV_PORT),)
$(eval $(DEV_PORT):;@:)
endif
endif

ifeq ($(OS),Windows_NT)
dev: ## 通过 SSH 隧道连接远程后端并启动前端开发服务器（可指定生产服务端口：make dev port=8090）
	@powershell -NoProfile -ExecutionPolicy Bypass -File scripts/dev.ps1 -BackendPort "$(DEV_PORT)"
else
dev: ## 通过 SSH 隧道连接远程后端并启动前端开发服务器（可指定生产服务端口：make dev port=8090）
	@bash scripts/dev.sh "$(DEV_PORT)"
endif

ifeq ($(OS),Windows_NT)
dev-local: ## 启动本地前后端开发服务（连接本地 PostgreSQL 和 Redis）
	@powershell -NoProfile -ExecutionPolicy Bypass -File scripts/dev-local.ps1
else
dev-local: ## 启动本地前后端开发服务（连接本地 PostgreSQL 和 Redis）
	@bash scripts/dev-local.sh
endif

ifeq ($(OS),Windows_NT)
build-docker: ## 用 WSL Docker 打包镜像并上传到服务器 /data/docker-img（输入用户名密码后上传）
	@powershell -NoProfile -ExecutionPolicy Bypass -File scripts/build-docker.ps1
else
build-docker: ## 用 Docker 打包镜像并上传到服务器 /data/docker-img（输入用户名密码后上传）
	@bash scripts/build-docker.sh
endif

ifeq ($(OS),Windows_NT)
build-arm: ## 在 ARM 机器上交叉构建 x86(linux/amd64) 镜像并上传到服务器 /data/docker-img
	@powershell -NoProfile -ExecutionPolicy Bypass -File scripts/build-docker.ps1 -TargetPlatform 'linux/amd64'
else
build-arm: ## 在 ARM 机器上交叉构建 x86(linux/amd64) 镜像并上传到服务器 /data/docker-img
	@TARGET_PLATFORM=linux/amd64 bash scripts/build-docker.sh
endif

# make up-file <tar路径>：把目标后面的 tar 路径取出来（等价写法：make up-file FILE=<tar路径>）
# 需生成一条空规则吞掉这个多余 goal，否则 make 会把 tar 路径当作目标去构建
ifeq ($(firstword $(MAKECMDGOALS)),up-file)
TAR_FILE := $(if $(FILE),$(FILE),$(word 2,$(MAKECMDGOALS)))
ifneq ($(TAR_FILE),)
$(eval $(TAR_FILE):;@:)
endif
endif

# make up-file [tar路径] [host=地址:端口]：host 是 make 变量（不会进入 MAKECMDGOALS），
# 缺省用脚本内置的服务器，指定后按输入的地址和 SSH 端口上传（等价写法：HOST=地址:端口）
UP_FILE_HOST := $(firstword $(host) $(HOST))

ifeq ($(OS),Windows_NT)
up-file: ## 上传已打包的镜像 tar 到服务器（不带参数自动选 dist/ 最新 tar；host=地址:端口 可指定目标）
	@powershell -NoProfile -ExecutionPolicy Bypass -File scripts/up-file.ps1 -TarPath "$(TAR_FILE)" -TargetHost "$(UP_FILE_HOST)"
else
up-file: ## 上传已打包的镜像 tar 到服务器（不带参数自动选 dist/ 最新 tar；host=地址:端口 可指定目标）
	@UP_FILE_HOST="$(UP_FILE_HOST)" bash scripts/up-file.sh "$(TAR_FILE)"
endif

ifeq ($(OS),Windows_NT)
ensure-env: ## 检查构建环境（Go/Node/pnpm，Windows 请自行确认已安装）
	@echo Windows 请确认已安装 Go、Node.js 与 pnpm
else
ensure-env: ## 检查构建环境（Go/Node/pnpm/前端依赖），缺失时自动安装
	@bash scripts/ensure-build-env.sh
endif

ifneq ($(OS),Windows_NT)
build: ## 用 Docker 构建镜像 sub2api:<版本号>（当前主机架构，不导出/不上传）
	@bash scripts/build-image.sh
else
build: build-backend build-frontend ## 编译前后端（后端 + 前端）
endif

build-backend: ## 编译后端（复用 backend/Makefile）
	@$(MAKE) -C backend build

build-frontend: ## 编译前端（需要已安装依赖）
	@$(PNPM) --dir frontend run build

test: test-backend test-frontend ## 运行全部测试（后端 + 前端）

test-backend: ## 运行后端测试
	@$(MAKE) -C backend test

test-frontend: ## 运行前端检查（lint + 类型检查 + 关键单测）
	@$(PNPM) --dir frontend run lint:check
	@$(PNPM) --dir frontend run typecheck
	@$(MAKE) test-frontend-critical

test-frontend-critical: ## 运行前端关键单测
	@$(PNPM) --dir frontend exec vitest run $(FRONTEND_CRITICAL_VITEST)

test-marketing-upstream: ## 合并上游后验证营销奖励、账务与迁移契约
	@bash scripts/test-marketing-upstream.sh "$(MODE)"
