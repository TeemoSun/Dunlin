# Dunlin 构建入口。主要目标是 `make build`：构建前端、同步到 Go 嵌入目录、编译单二进制。
# 详细说明见 docs/deployment.md。

SHELL := /bin/sh
ROOT := $(CURDIR)

GO ?= go
NPM ?= npm
BINARY ?= dunlin
WEB_SRC := frontend/dist
WEB_DST := backend/internal/webui/dist

.DEFAULT_GOAL := help

.PHONY: help frontend web-ensure sync-web web-clean build test vet bench docker compose-check clean

help: ## 显示可用目标
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z0-9_-]+:.*## / {printf "  %-16s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

frontend: ## 在 frontend/ 安装依赖并构建生产产物（需要 Node 24 / npm）
	cd frontend && $(NPM) ci --no-audit --no-fund && $(NPM) run build

web-ensure: ## （内部）缺少 frontend/dist 时自动执行 make frontend
	@if [ ! -f "$(WEB_SRC)/index.html" ]; then \
		echo "frontend/dist not found; building the front-end first (needs Node 24/npm)"; \
		$(MAKE) frontend; \
	fi

sync-web: web-ensure ## 把 frontend/dist 复制到 backend/internal/webui/dist（缺产物时先构建前端）
	sh scripts/sync-web.sh "$(WEB_SRC)" "$(WEB_DST)"

web-clean: ## 清空嵌入目录，恢复到“前端未构建”的占位页（保留 .gitkeep）
	find "$(WEB_DST)" -mindepth 1 -maxdepth 1 ! -name .gitkeep -exec rm -rf {} +

build: sync-web ## 构建含真实前端的单二进制（输出 ./dunlin；缺前端产物时自动构建）
	cd backend && CGO_ENABLED=0 $(GO) build -trimpath -ldflags="-s -w" -o "$(ROOT)/$(BINARY)" ./cmd/dunlin

test: ## 运行全部 Go 测试（无需 Node，使用构建时嵌入的产物）
	cd backend && $(GO) test -count=1 ./...

vet: ## 运行 go vet
	cd backend && $(GO) vet ./...

bench: ## 运行热点基准（约 1 分钟）
	cd backend && $(GO) test ./internal/... -run '^$$' -bench . -benchtime=200ms -benchmem -count=1

docker: ## 构建镜像（linux/amd64，镜像内构建前端）
	docker build --platform linux/amd64 -t $(or $(IMAGE),dunlin:local) .

compose-check: ## 校验 docker-compose.yml（使用测试密钥，不启动容器）
	DUNLIN_ENCRYPTION_KEY=$${DUNLIN_ENCRYPTION_KEY:-$$(openssl rand -base64 32)} docker compose config --quiet

clean: ## 删除本地二进制
	rm -f "$(ROOT)/$(BINARY)"
