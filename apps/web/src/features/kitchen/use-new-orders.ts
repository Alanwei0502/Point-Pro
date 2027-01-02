import { useEffect, useRef, useState } from "react";

import type { Ticket } from "@/lib/kitchen";
import { arrivals, attended, startWatching, type Watch } from "@/lib/new-orders";

const REPEAT_MS = 30_000;

// 新訂單馬上響，沒有人處理就一直響。碰一下畫面就算看到了；別台裝置開始上菜也算。
// 回傳還沒有人看的訂單。
export function useNewOrders(list: Ticket[], station: string | undefined, ring: () => void): string[] {
  // 看過哪些要記在 ref：記在 state 的話 React 可能重算，同一張訂單會響兩次。fresh 只用來顯示與重複提醒。
  const watch = useRef<Watch>(undefined);
  const [fresh, setFresh] = useState<string[]>([]);

  // 換一區看時，那一區原本就有的訂單不是新來的。要放在下面的提示音之前執行。
  useEffect(() => {
    watch.current = undefined;
  }, [station]);
  useEffect(() => {
    const ids = list.map((o) => o.id);
    const before = watch.current;
    const next = before ? arrivals(before, ids) : startWatching(ids);
    if (next === before) {
      return;
    }
    watch.current = next;
    setFresh(next.fresh);
    if (next.fresh.length > 0) {
      ring();
    }
  }, [list, ring]);

  useEffect(() => {
    const attend = () => {
      const before = watch.current;
      const next = before && attended(before);
      if (next !== before) {
        watch.current = next;
        setFresh([]);
      }
    };
    window.addEventListener("pointerdown", attend);
    window.addEventListener("keydown", attend);
    return () => {
      window.removeEventListener("pointerdown", attend);
      window.removeEventListener("keydown", attend);
    };
  }, []);

  const waiting = list.filter((o) => fresh.includes(o.id) && !o.started).map((o) => o.id);
  const ringing = waiting.length > 0;
  // 又來了新訂單時 fresh 會不同，從那時重新計時，才不會剛響完又響。
  useEffect(() => {
    if (!ringing) {
      return;
    }
    const timer = setInterval(ring, REPEAT_MS);
    return () => clearInterval(timer);
  }, [ringing, fresh, ring]);

  return waiting;
}
