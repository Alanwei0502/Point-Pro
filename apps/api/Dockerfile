# syntax=docker/dockerfile:1

# ---- 第一階段：編譯 ----
# 用建置機器原生的架構跑 Go 編譯器（--platform=$BUILDPLATFORM），
# 再交叉編譯成目標架構（TARGETARCH，正式環境 EC2 t4g 是 arm64），比用模擬器快很多。
FROM --platform=$BUILDPLATFORM golang:1.27 AS build
WORKDIR /src

# 先只複製 go.mod / go.sum 下載依賴：只要依賴沒變，這一層會沿用快取。
COPY go.mod go.sum ./
RUN go mod download

COPY . .
ARG TARGETOS=linux
ARG TARGETARCH
ARG VERSION=dev
# CGO_ENABLED=0 產生不依賴 C 函式庫的靜態執行檔，才能放進 distroless/static。
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/ ./cmd/api ./cmd/migrate ./cmd/devseed

# ---- 第二階段：執行 ----
# distroless 只有執行檔需要的最少檔案：沒有 shell、沒有套件管理器，攻擊面最小。
# nonroot 版本以 UID 65532 執行，不用 root。
FROM gcr.io/distroless/static-debian12:nonroot AS runtime
ENV APP_ENV=production
USER nonroot:nonroot

# 建立示範資料的程式，只在 QA 使用（infra/deploy/seed.sh）。分開成另一份映像檔，API 的映像檔不包含它。
FROM runtime AS seed
COPY --from=build /out/devseed /
ENTRYPOINT ["/devseed"]

# 沒有指定 target 時建置最後這一個。
FROM runtime AS api
# migrate 只在部署時執行，和 API 放在同一份映像檔，兩者的版本才會一致。
COPY --from=build /out/api /out/migrate /
EXPOSE 8080
ENTRYPOINT ["/api"]
