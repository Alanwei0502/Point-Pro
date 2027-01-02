import { clearData, writeData } from "./store";

const TIMEOUT_MS = 10_000;

export type Kept = "kept" | "not_register" | "unreachable";

// 取得最新的資料並存起來。這台已經不是離線收銀機時，把存過的刪掉。
// 連不上或伺服器出錯時保留原本的：這正是要用它的時候。
export async function keepData(): Promise<Kept> {
  let response: Response;
  try {
    response = await fetch("/pos/offline/data", { cache: "no-store", signal: AbortSignal.timeout(TIMEOUT_MS) });
    if (response.ok) {
      await writeData(await response.json());
      return "kept";
    }
  } catch {
    return "unreachable";
  }
  // 409：指定了別台。401：這台被撤銷了。
  if (response.status === 409 || response.status === 401) {
    await clearData();
    return "not_register";
  }
  return "unreachable";
}
