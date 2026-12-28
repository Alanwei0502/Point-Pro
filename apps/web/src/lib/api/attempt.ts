import "server-only";

import { revalidatePath } from "next/cache";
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

// 讓所有頁面下次都重新讀取，目前的頁面立刻更新。
// 不逐頁指定：同一筆資料會出現在很多頁（例如桌位在座位圖、現場、入座），漏掉一頁就會看到舊的內容。
export const refreshPages = () => revalidatePath("/", "layout");

// 修改資料：成功後重新讀取頁面。失敗時不重新讀取，API 連不上時才不會把填到一半的表單換成錯誤頁。
export async function save(...args: Parameters<typeof attempt>): Promise<ActionState> {
  let failed = false;
  try {
    const state = await attempt(...args);
    failed = state.error !== undefined;
    return state;
  } finally {
    // redirect() 會丟例外離開，那也是成功。
    if (!failed) {
      refreshPages();
    }
  }
}

// 修改很多人同時在操作的資料：失敗也重新讀取，通常是別人剛剛先改了，要看到最新的內容才能再試一次。
export async function change(...args: Parameters<typeof attempt>): Promise<ActionState> {
  try {
    return await attempt(...args);
  } finally {
    refreshPages();
  }
}

// 取出表單的文字欄位，去掉前後空白。
export function text(form: FormData, name: string): string {
  const value = form.get(name);
  return typeof value === "string" ? value.trim() : "";
}
