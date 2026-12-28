SHELL := /bin/sh
GO ?= go
BIN_DIR ?= bin
MIGRATIONS_DIR ?= ./migrations
export MIGRATIONS_DIR

# 本地开发从 .env 读取变量（不存在则跳过）
ifneq (,$(wildcard .env))
include .env
export
endif

.PHONY: help run run-worker run-cron build test test-race vet lint migrate migrate-down tidy up down logs ps

help: ## 显示可用命令
	@echo "神秘花园 Secret Garden — 常用命令"
	@echo "  make run            启动 API（:8080）"
	@echo "  make run-worker     启动异步 Worker"
	@echo "  make run-cron       启动定时任务进程"
	@echo "  make build          编译三个入口到 bin/"
	@echo "  make test           运行单元测试"
	@echo "  make vet            go vet 静态检查"
	@echo "  make lint           gofmt 检查 + go vet"
	@echo "  make migrate        执行数据库迁移（up）"
	@echo "  make migrate-down   回滚最近一个迁移"
	@echo "  make up             启动本地依赖（Postgres/Redis/MinIO）"
	@echo "  make down           停止本地依赖"

run: ## 启动 API
	$(GO) run ./cmd/api

run-worker: ## 启动 Worker
	$(GO) run ./cmd/worker

run-cron: ## 启动 Cron
	$(GO) run ./cmd/cron

build: ## 编译全部入口
	@mkdir -p $(BIN_DIR)
	$(GO) build -trimpath -o $(BIN_DIR)/api ./cmd/api
	$(GO) build -trimpath -o $(BIN_DIR)/worker ./cmd/worker
	$(GO) build -trimpath -o $(BIN_DIR)/cron ./cmd/cron
	$(GO) build -trimpath -o $(BIN_DIR)/migrate ./cmd/migrate

test: ## 运行单元测试
	$(GO) test ./... -count=1

test-race: ## 运行单元测试（含竞态检测）
	$(GO) test -race ./... -count=1

vet: ## go vet
	$(GO) vet ./...

lint: ## 格式与静态检查
	@unformatted="$$(gofmt -l $$(find . -name '*.go' -not -path './vendor/*'))"; \
	if [ -n "$$unformatted" ]; then \
		echo "以下文件需要 gofmt："; echo "$$unformatted"; exit 1; \
	fi
	$(GO) vet ./...

migrate: ## 执行数据库迁移（up）
	$(GO) run ./cmd/migrate -direction up

migrate-down: ## 回滚最近一个迁移
	$(GO) run ./cmd/migrate -direction down -steps 1

tidy: ## 整理依赖
	$(GO) mod tidy

up: ## 启动本地依赖
	docker compose up -d postgres redis minio minio-init

down: ## 停止本地依赖
	docker compose down

logs: ## 查看依赖日志
	docker compose logs -f --tail=100

ps: ## 查看依赖状态
	docker compose ps
