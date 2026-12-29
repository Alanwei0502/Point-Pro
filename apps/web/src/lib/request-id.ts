import type { ActionState } from "./action-state";

// 一張表單送出時帶的識別碼，API 用它認出重送。
//
// 只有不確定上一次有沒有成功時才沿用。收到明確的結果就換新的：
// 成功之後再填一次是另一筆；被拒絕的話什麼都沒有成立，內容也通常會改。
export class RequestId {
  #current: string | undefined;

  // 這一次送出要用的識別碼。
  take(): string {
    return (this.#current ??= crypto.randomUUID());
  }

  // 送出有了結果。離開頁面（redirect）也是明確的結果，不用帶 error。
  settle(error?: ActionState["error"]) {
    if (error !== "no_response" && error !== "internal") {
      this.#current = undefined;
    }
  }
}
