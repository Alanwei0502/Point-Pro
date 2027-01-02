"use client";

import { useEffect } from "react";

// 訂單成立之後清掉購物車，下次點餐才不會是上一次的內容。
export function ClearCart({ storageKey }: { storageKey: string }) {
  useEffect(() => {
    try {
      sessionStorage.removeItem(storageKey);
    } catch {
      // 瀏覽器設定成不能儲存資料時，本來就沒有存。
    }
  }, [storageKey]);
  return null;
}
