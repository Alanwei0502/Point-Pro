import "server-only";

import createClient from "openapi-fetch";

import type { paths } from "./schema";

// 本機是 http://localhost:8080；Docker Compose 裡改成服務名稱，例如 http://api:8080。
export const apiBaseUrl = () => process.env.API_URL ?? "http://localhost:8080";

// 呼叫 Go API 的 client，只在伺服器端（Server Component、Route Handler）使用：
// 瀏覽器不直接打 Go API，由 Next.js 代為呼叫（BFF，見 ADR-0005）。
// 路徑、參數與回應型別都來自 openapi.yaml 產生的 schema.d.ts。
// 這一個不帶登入身分；需要登入的 API 用 lib/auth/session.ts 的 sessionApi。
export const api = createClient<paths>({ baseUrl: apiBaseUrl() });
