import "server-only";

import { refresh, updateTag } from "next/cache";
import { redirect, unstable_rethrow } from "next/navigation";

import type { ActionState } from "../action-state";
import { logError } from "../log";
import { publicTag } from "../public-tag";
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

// 目前的頁面立刻更新，這個瀏覽器看過的其他頁面下次也會重新讀取。
// 不用 revalidatePath("/", "layout")：它會清掉全站的公開菜單快取，而隨時都有門市在點餐。
export const refreshPages = () => refresh();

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

// 修改會出現在公開菜單上的資料（餐點、供應狀態、門市名稱、品牌停用）：另外清掉這個品牌的快取。
// 失敗時也清掉：沒收到 API 的回應時，資料可能已經改了；多清一次只是多產生一次頁面。
export async function savePublic(brand: string, ...args: Parameters<typeof attempt>): Promise<ActionState> {
  try {
    return await save(...args);
  } finally {
    updateTag(publicTag(brand));
  }
}

// 修改很多人同時在操作的資料：被拒絕也重新讀取，通常是別人剛剛先改了，要看到最新的內容才能再試一次。
// 連不上 API 或 API 自己出錯時不讀取：讀取也會失敗，廚房和收銀的畫面就會被換成錯誤頁。
// 其實已經改成功的話，即時更新會通知畫面。
export async function change(...args: Parameters<typeof attempt>): Promise<ActionState> {
  let broken = false;
  try {
    const state = await attempt(...args);
    broken = state.error === "internal";
    return state;
  } finally {
    if (!broken) {
      refreshPages();
    }
  }
}

// 取出表單的文字欄位，去掉前後空白。
export function text(form: FormData, name: string): string {
  const value = form.get(name);
  return typeof value === "string" ? value.trim() : "";
}
