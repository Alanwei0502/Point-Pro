# Point Pro 的統一指令入口。
# 每個 target 後面的「## 說明」會被 `make help` 讀出來，新增 target 時記得補上。

.DEFAULT_GOAL := help

# 尚未實作的部分先印出提示：$(call todo,哪個部分,負責的 issue)
define todo
	@echo "⚠️  $@：$(1)尚未實作，見 $(2)"
endef

API_DIR := apps/api

.PHONY: help dev test test-api gen gen-api run-api migrate

help: ## 列出所有指令
	@echo "用法：make <target>"
	@echo
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z_-]+:.*## / {printf "  \033[36m%-10s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

dev: ## 啟動本機開發環境（PostgreSQL、API、Web、Caddy）
	$(call todo,,S0-4 https://github.com/Alanwei0502/Point-Pro/issues/24)

test: test-api ## 執行所有測試（Go 與 Web）
	$(call todo,Web 的測試,S0-3 https://github.com/Alanwei0502/Point-Pro/issues/23)

test-api: ## 執行 Go API 的測試
	cd $(API_DIR) && go test ./...

gen: gen-api ## 由 openapi.yaml 與 SQL 重新產生程式碼（oapi-codegen、openapi-typescript、sqlc）
	$(call todo,前端型別與 sqlc ,S0-3 / S0-4)

gen-api: ## 由 openapi.yaml 產生 Go 的 Gin server 介面與型別
	cd $(API_DIR) && go generate ./...

run-api: ## 在本機直接執行 Go API（http://localhost:8080）
	cd $(API_DIR) && go run ./cmd/api

migrate: ## 對本機資料庫執行 goose migration
	$(call todo,,S0-4 https://github.com/Alanwei0502/Point-Pro/issues/24)
