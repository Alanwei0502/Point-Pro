import "server-only";

import { text } from "@/lib/api/attempt";
import type { CartLine } from "@/lib/cart";

// 取出購物車表單的內容。這裡不檢查格式，由 API 依契約檢查。
export function orderFrom(form: FormData) {
  return {
    requestId: text(form, "requestId"),
    expectedTotal: Number(text(form, "total")),
    items: (JSON.parse(text(form, "items")) as CartLine[]).map(({ itemId, optionIds, picks, quantity, note }) => ({
      itemId,
      optionIds,
      picks,
      quantity,
      note,
    })),
  };
}
