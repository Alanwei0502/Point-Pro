# 章魚小二的統一指令入口。
# 每個 target 後面的「## 說明」會被 `make help` 讀出來，新增 target 時記得補上。

.DEFAULT_GOAL := help

# 尚未實作的部分先印出提示：$(call todo,哪個部分,負責的 issue)
define todo
	@echo "⚠️  $@：$(1)尚未實作，見 $(2)"
endef

API_DIR := apps/api
WEB_DIR := apps/web

SQLC_IMAGE := sqlc/sqlc:1.31.1
# 版本要和 .github/workflows/ci.yml 裡 golangci-lint-action 的 version 一致，本機與 CI 的結果才相同。
GOLANGCI_LINT_IMAGE := golangci/golangci-lint:v2.16.0

# 每個 Terraform root module 一個目錄，各有自己的 state。
TF_DIRS := infra/bootstrap infra/shared infra/envs/qa/persistent infra/envs/qa/app infra/envs/prod/persistent infra/envs/prod/app

# infra-* 操作哪個環境，預設是 QA：make infra-up ENV=prod
ENV ?= qa

# docker-compose.yml 用主機的 uid / gid 執行 api 與 web 容器，
# 容器寫進原始碼目錄的檔案才會是自己的（Linux 主機上才有差別）。
export HOST_UID := $(shell id -u)
export HOST_GID := $(shell id -g)

.PHONY: help dev preview showcase demo test-demo observe down logs test test-api test-web test-e2e lint lint-api lint-web lint-infra gen gen-api gen-sql gen-web check-gen run-api run-web migrate seed migrate-new infra-up infra-check infra-down infra-seed infra-env

help: ## 列出所有指令
	@echo "用法：make <target>"
	@echo
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z_-]+:.*## / {printf "  \033[36m%-12s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

dev: ## 啟動本機開發環境（PostgreSQL、API、Web、Caddy）並跑 migration，瀏覽 http://localhost
	docker compose up --detach --build --wait --wait-timeout 600
	$(MAKE) migrate
	@echo
	@echo "✅ 開發環境已啟動：http://localhost（make logs 看 log，make down 停止）"
	@echo "   第一次使用：make seed 建立示範品牌「ABC熱炒」"

preview: ## 網站改用正式版本（速度和正式環境相同，改程式不會自動更新），要先 make dev
	docker compose -f docker-compose.yml -f docker-compose.preview.yml up --detach --build --wait --no-deps web
	@echo
	@echo "✅ 正式版本的網站：http://localhost（make dev 回到開發模式）"

showcase: ## 把產品首頁輸出成靜態檔（apps/web/out），main 有變動時由 GitHub Actions 發布到 GitHub Pages。SHOWCASE_APP_URL 是後台網址，沒有就連到「即將開放」頁
	cd $(WEB_DIR) && SHOWCASE_BASE_PATH=/takotable pnpm build
	rm -rf $(WEB_DIR)/out && mkdir -p $(WEB_DIR)/out/_next $(WEB_DIR)/out/en
	cp $(WEB_DIR)/.next/server/app/zh-TW/site.html $(WEB_DIR)/out/index.html
	cp $(WEB_DIR)/.next/server/app/en/site.html $(WEB_DIR)/out/en.html
	cp $(WEB_DIR)/.next/server/app/en/site.html $(WEB_DIR)/out/en/index.html # 有了 en/ 資料夾，/en 可能被轉到 /en/
	cp $(WEB_DIR)/.next/server/app/zh-TW/site/soon.html $(WEB_DIR)/out/soon.html
	cp $(WEB_DIR)/.next/server/app/en/site/soon.html $(WEB_DIR)/out/en/soon.html
	cp $(WEB_DIR)/src/app/favicon.ico $(WEB_DIR)/src/app/icon.svg $(WEB_DIR)/src/app/apple-icon.png $(WEB_DIR)/out/
	cp -R $(WEB_DIR)/.next/static $(WEB_DIR)/out/_next/
	mkdir -p $(WEB_DIR)/out/demo/en # 示範的入口頁，裡面的畫面由 make demo 產生
	cp $(WEB_DIR)/.next/server/app/zh-TW/site/demo.html $(WEB_DIR)/out/demo/index.html
	cp $(WEB_DIR)/.next/server/app/en/site/demo.html $(WEB_DIR)/out/demo/en/index.html

demo: ## 產生公開示範（apps/web/out/demo）：建立ABC熱炒的資料，把每一頁存成靜態檔。要先 make showcase，說明見 apps/web/demo/README.md
	$(WEB_DIR)/demo/build.sh

test-demo: ## 用真的 Chrome 檢查產生好的示範（要先 make showcase demo），紀錄在 apps/web/demo-record.html
	cd $(WEB_DIR) && pnpm exec playwright test --config demo/playwright.config.ts

observe: ## 額外啟動 Grafana（儀表板，:3001）、Jaeger（trace，:16686）與 Prometheus（指標，:9091），要先 make dev
	OTEL_TRACES=http://jaeger:4318/v1/traces OTEL_METRICS=http://prometheus:9090/api/v1/otlp/v1/metrics \
		docker compose --profile observability up --detach --wait api jaeger prometheus grafana
	@echo
	@echo "✅ 儀表板：http://localhost:3001　trace：http://localhost:16686　指標與告警：http://localhost:9091（make dev 會停止送出資料）"

down: ## 停止本機開發環境（資料庫的資料會保留；要清空用 docker compose down -v）
	docker compose --profile observability down

logs: ## 持續顯示本機開發環境的 log（Ctrl+C 離開）
	docker compose logs --follow --tail 100

test: test-api test-web ## 執行所有測試（Go 與 Web）

test-api: ## 執行 Go API 的測試（整合測試需要 Docker）
	cd $(API_DIR) && go test ./...

test-web: ## 執行 Web 的測試（Vitest）
	cd $(WEB_DIR) && pnpm test

test-e2e: ## 用真的 Chrome 走完點餐到結帳、顧客線上訂位，要先 make dev；每次會建立新的測試品牌
	cd $(WEB_DIR) && pnpm test:e2e

lint: lint-api lint-web lint-infra ## 執行所有靜態檢查（Go、Web、Terraform），和 CI 跑的一樣

lint-api: ## 用 golangci-lint 檢查 Go 程式碼（用 Docker 執行，不用另外安裝）
	docker run --rm --volume "$(CURDIR)/$(API_DIR):/src" --volume takotable-golangci-cache:/root/.cache --workdir /src $(GOLANGCI_LINT_IMAGE) golangci-lint run

lint-web: ## 用 ESLint 與 TypeScript 檢查 Web 程式碼
	cd $(WEB_DIR) && pnpm lint && pnpm typecheck

# -backend=false：只下載 provider 做檢查，不碰遠端 state，也不需要 AWS 憑證。
# 每個目錄用同一份 provider（約 700 MB），不用各下載一次。
lint-infra: export TF_PLUGIN_CACHE_DIR ?= $(CURDIR)/.cache/terraform
lint-infra: ## 檢查 Terraform 的格式與語法，並測試 QA 與 prod 互相隔離（不連 AWS）
	terraform fmt -check -recursive infra
	@mkdir -p "$$TF_PLUGIN_CACHE_DIR"
	@for dir in $(TF_DIRS); do \
		echo "→ terraform validate $$dir"; \
		terraform -chdir=$$dir init -backend=false -input=false >/dev/null && terraform -chdir=$$dir validate || exit 1; \
	done
	terraform -chdir=infra/modules/app init -backend=false -input=false >/dev/null
	terraform -chdir=infra/modules/app test

gen: gen-api gen-sql gen-web ## 由 openapi.yaml 與 SQL 重新產生程式碼（oapi-codegen、sqlc、openapi-typescript）

gen-api: ## 由 openapi.yaml 產生 Go 的 Gin server 介面與型別
	cd $(API_DIR) && go generate ./...

gen-sql: ## 由 db/queries 的 SQL 產生 Go 的查詢程式碼（sqlc，用 Docker 執行，不用另外安裝）
	docker run --rm --user "$$(id -u):$$(id -g)" --volume "$(CURDIR)/$(API_DIR):/src" --workdir /src $(SQLC_IMAGE) generate

gen-web: ## 由 openapi.yaml 產生前端的 TypeScript 型別
	cd $(WEB_DIR) && pnpm gen:api

# 重新產生後和 commit 裡的版本比較。CI 一定是乾淨的 checkout；
# 本機要在沒有未提交改動時跑，結果才有意義。
check-gen: gen ## 確認產生的程式碼和 openapi.yaml、SQL 一致（改了卻忘了 make gen 會失敗）
	@if [ -n "$$(git status --porcelain -- $(API_DIR) $(WEB_DIR))" ]; then \
		echo "❌ 產生的程式碼和 commit 裡的不一致：改了 openapi.yaml 或 SQL 後要跑 make gen，並把結果一起 commit。"; \
		git status --short -- $(API_DIR) $(WEB_DIR); \
		git --no-pager diff -- $(API_DIR) $(WEB_DIR); \
		exit 1; \
	fi
	@echo "✅ 產生的程式碼沒有落差"

run-api: ## 在本機直接執行 Go API（http://localhost:8080）
	cd $(API_DIR) && go run ./cmd/api

run-web: ## 在本機執行 Next.js 開發伺服器（http://localhost:3000）
	cd $(WEB_DIR) && pnpm dev

# 在 api 容器裡執行：DATABASE_URL 固定是 docker-compose.yml 裡指向本機 db 的那一個，
# 不會因為 shell 剛好 export 了別的 DATABASE_URL 就對其他資料庫跑 migration。
migrate: ## 對本機資料庫套用所有尚未執行的 migration（goose；make dev 要先啟動）
	docker compose exec -T api go run ./cmd/migrate up

seed: ## 在本機建立示範品牌「ABC熱炒」（菜單、桌位、訂位與帳號），要先 make dev；重複執行不會覆蓋資料
	docker compose exec -T -e SEED_S3_ENDPOINT=http://s3:9090 api go run ./cmd/devseed

migrate-new: ## 新增一個 migration 檔，例如 make migrate-new name=add_menu_items
	cd $(API_DIR) && go run ./cmd/migrate create '$(name)'

# 以下幾個會操作 AWS，在 CloudShell 執行（見 infra/README.md），不在自己的電腦上跑。
# apply 與 destroy 都會先列出變更，輸入 yes 才會執行。
infra-env:
	@case "$(ENV)" in qa|prod) ;; *) echo "✗ ENV 只能是 qa 或 prod，收到「$(ENV)」" >&2; exit 1 ;; esac

infra-up: infra-env ## 建立 QA（VPC、EC2、RDS），開始按小時計費；prod 加上 ENV=prod。在 CloudShell 執行
	terraform -chdir=infra/envs/$(ENV)/app init -input=false
	terraform -chdir=infra/envs/$(ENV)/app apply
	@echo
	@echo "💰 $(ENV) 開始計費，每小時約 US\$$0.05。用 make infra-check ENV=$(ENV) 檢查環境"

infra-check: infra-env ## 檢查 QA：SSM、Docker、EC2 連到 RDS；prod 加上 ENV=prod。在 CloudShell 執行
	infra/deploy/check.sh $(ENV)

infra-seed: ## 在 QA 建立示範品牌，EMAIL 是已經在 QA 註冊的管理者；在 CloudShell 執行
	@test -n "$(EMAIL)" || { echo "✗ 用法：make infra-seed EMAIL=你在 QA 註冊的 email" >&2; exit 1; }
	infra/deploy/seed.sh "$(EMAIL)"

# 只能拆 QA。prod 有真實的顧客資料，而且 RDS 的刪除保護只擋得住資料庫，主機還是會先被刪掉。
infra-down: ## 拆掉 QA，停止計費，資料庫的資料會一起刪除；在 CloudShell 執行
	@test "$(ENV)" = qa || { echo "✗ 只能拆 QA。真的要拆 prod，步驟見 infra/README.md" >&2; exit 1; }
	terraform -chdir=infra/envs/qa/app init -input=false
	terraform -chdir=infra/envs/qa/app destroy
	@echo
	@echo "✅ QA 按小時計費的資源都拆掉了（映像檔、帳號與圖片會保留）"
