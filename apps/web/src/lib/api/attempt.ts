import "server-only";

import { redirect, unstable_rethrow } from "next/navigation";

import type { ActionState } from "../action-state";
import { logError } from "../log";
import { ApiError } from "./result";

// Server Action 用：把 API 的錯誤轉成表單可以顯示的代碼。
// 不是 API 回的錯誤（例如連不上）只記在伺服器，使用者看到一般的錯誤訊息。
// action 可以回傳成功後要顯示的內容。
export async function attempt(
  action: () => Promise<Record<string, string> | void>,
  loginPath = "/auth/login",
): Promise<ActionState> {
  try {
    const data = (await action()) ?? undefined;
    return { succeededAt: Date.now(), data };
  } catch (error) {
    unstable_rethrow(error); // redirect() 與 notFound() 是用丟例外實作的，不能吃掉。
    if (error instanceof ApiError) {
      if (error.status === 401) {
        redirect(loginPath);
      }
      return { error: error.code, subject: error.subject };
    }
    logError("server action failed", error);
    return { error: "internal" };
  }
}

// 取出表單的文字欄位，去掉前後空白。
export function text(form: FormData, name: string): string {
  const value = form.get(name);
  return typeof value === "string" ? value.trim() : "";
}
