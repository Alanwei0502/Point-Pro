import { useMemo, useState, useSyncExternalStore } from "react";

import { type Cart, newCart, parseCart } from "@/lib/cart";

const noChanges = () => () => {};

function read(key?: string): string | null {
  try {
    return key ? sessionStorage.getItem(key) : null;
  } catch {
    return null; // 瀏覽器設定成不能儲存資料時，只是重新整理後不會保留。
  }
}

function write(key: string, cart: Cart) {
  try {
    if (cart.lines.length > 0) {
      sessionStorage.setItem(key, JSON.stringify(cart));
    } else {
      sessionStorage.removeItem(key);
    }
  } catch {
    // 同上。
  }
}

// 購物車。有 storageKey 時，重新整理頁面後內容還在，關閉分頁才清除。
export function useCart(storageKey?: string) {
  // 伺服器讀不到瀏覽器的資料，所以第一次畫面是空的，載入後才換成存下來的內容。
  const stored = useSyncExternalStore(noChanges, () => read(storageKey), () => null);
  const restored = useMemo(() => parseCart(stored), [stored]);
  const [current, setCurrent] = useState<Cart>();

  const setLines = (lines: Cart["lines"]) => {
    const next = newCart(lines);
    setCurrent(next);
    if (storageKey) {
      write(storageKey, next);
    }
  };
  return [current ?? restored, setLines] as const;
}
