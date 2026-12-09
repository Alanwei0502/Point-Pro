# Point Pro 的統一指令入口。
# 每個 target 後面的「## 說明」會被 `make help` 讀出來，新增 target 時記得補上。

.DEFAULT_GOAL := help

# 尚未實作的部分先印出提示：$(call todo,哪個部分,負責的 issue)
define todo
	@echo "⚠️  $@：$(1)尚未實作，見 $(2)"
endef

API_DIR := apps/api
WEB_DIR := apps/web

SQLC_IMAGE := sqlc/sqlc:1.31.1

# docker-compose.yml 用主機的 uid / gid 執行 api 與 web 容器，
# 容器寫進原始碼目錄的檔案才會是自己的（Linux 主機上才有差別）。
export HOST_UID := $(shell id -u)
export HOST_GID := $(shell id -g)

.PHONY: help dev down logs test test-api test-web gen gen-api gen-sql gen-web run-api run-web migrate migrate-new

help: ## 列出所有指令
	@echo "用法：make <target>"
	@echo
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z_-]+:.*## / {printf "  \033[36m%-12s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

dev: ## 啟動本機開發環境（PostgreSQL、API、Web、Caddy）並跑 migration，瀏覽 http://localhost
	docker compose up --detach --build --wait --wait-timeout 600
	$(MAKE) migrate
	@echo
	@echo "✅ 開發環境已啟動：http://localhost（make logs 看 log，make down 停止）"

down: ## 停止本機開發環境（資料庫的資料會保留；要清空用 docker compose down -v）
	docker compose down

logs: ## 持續顯示本機開發環境的 log（Ctrl+C 離開）
	docker compose logs --follow --tail 100

test: test-api test-web ## 執行所有測試（Go 與 Web）

test-api: ## 執行 Go API 的測試
	cd $(API_DIR) && go test ./...

test-web: ## 執行 Web 的測試（Vitest）
	cd $(WEB_DIR) && pnpm test

gen: gen-api gen-sql gen-web ## 由 openapi.yaml 與 SQL 重新產生程式碼（oapi-codegen、sqlc、openapi-typescript）

gen-api: ## 由 openapi.yaml 產生 Go 的 Gin server 介面與型別
	cd $(API_DIR) && go generate ./...

gen-sql: ## 由 db/queries 的 SQL 產生 Go 的查詢程式碼（sqlc，用 Docker 執行，不用另外安裝）
	docker run --rm --user "$$(id -u):$$(id -g)" --volume "$(CURDIR)/$(API_DIR):/src" --workdir /src $(SQLC_IMAGE) generate

gen-web: ## 由 openapi.yaml 產生前端的 TypeScript 型別
	cd $(WEB_DIR) && pnpm gen:api

run-api: ## 在本機直接執行 Go API（http://localhost:8080）
	cd $(API_DIR) && go run ./cmd/api

run-web: ## 在本機執行 Next.js 開發伺服器（http://localhost:3000）
	cd $(WEB_DIR) && pnpm dev

# 在 api 容器裡執行：DATABASE_URL 固定是 docker-compose.yml 裡指向本機 db 的那一個，
# 不會因為 shell 剛好 export 了別的 DATABASE_URL 就對其他資料庫跑 migration。
migrate: ## 對本機資料庫套用所有尚未執行的 migration（goose；make dev 要先啟動）
	docker compose exec -T api go run ./cmd/migrate up

migrate-new: ## 新增一個 migration 檔，例如 make migrate-new name=add_menu_items
	cd $(API_DIR) && go run ./cmd/migrate create '$(name)'
