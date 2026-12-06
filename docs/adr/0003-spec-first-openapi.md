# API 以 OpenAPI 契約為先（spec-first）

先手寫 `openapi.yaml`，再用 `oapi-codegen` 產生 Go 的 server 介面、用 `openapi-typescript` 產生前端型別；改 API 一律先改契約。契約是前後端共同的真實來源，跨語言（Go / TypeScript）時型別不會各自漂移。

## Considered Options

- **Code-first（從 Go 註解產生 spec，例如 swaggo）**：寫起來快，但 spec 變成副產品，前端型別容易跟實作不同步。
