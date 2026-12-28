import type { components } from "./schema";

export type ApiErrorBody = components["schemas"]["Error"];

// Go API 回傳的錯誤。code 對應訊息檔的 Errors.{code}。
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly subject?: string,
  ) {
    super(`${status} ${code}: ${message}`);
    this.name = "ApiError";
  }
}

// 取出成功的資料；失敗時丟出 ApiError。
export function unwrap<T>(result: { data?: T; error?: ApiErrorBody; response: Response }): T {
  if (result.error || !result.response.ok) {
    throw new ApiError(
      result.response.status,
      result.error?.code ?? "internal",
      result.error?.message ?? "",
      result.error?.subject,
    );
  }
  return result.data as T;
}
