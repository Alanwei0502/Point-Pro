import { useEffect, useState } from "react";

import type { Ticket } from "@/lib/kitchen";
import { arrivals, attended, startWatching } from "@/lib/new-orders";

const REPEAT_MS = 30_000;

// 新訂單馬上響，沒有人處理就一直響。碰一下畫面就算看到了；別台裝置開始上菜也算。
// 回傳還沒有人看的訂單。
export function useNewOrders(list: Ticket[], station: string | undefined, ring: () => void): string[] {
  const ids = list.map((o) => o.id);
  const [state, setState] = useState(() => ({ station, watch: startWatching(ids) }));
  // 換一區看時，那一區原本就有的訂單不是新來的。
  const watch = state.station === station ? arrivals(state.watch, ids) : startWatching(ids);
  if (watch !== state.watch) {
    setState({ station, watch });
  }

  useEffect(() => {
    const attend = () =>
      setState((current) => {
        const next = attended(current.watch);
        return next === current.watch ? current : { ...current, watch: next };
      });
    window.addEventListener("pointerdown", attend);
    window.addEventListener("keydown", attend);
    return () => {
      window.removeEventListener("pointerdown", attend);
      window.removeEventListener("keydown", attend);
    };
  }, []);

  const { fresh } = watch;
  const waiting = list.filter((o) => fresh.includes(o.id) && !o.started).map((o) => o.id);
  const ringing = waiting.length > 0;
  // fresh 只有又來了新訂單時才會不同，那時馬上再響並重新計時。
  useEffect(() => {
    if (!ringing) {
      return;
    }
    ring();
    const timer = setInterval(ring, REPEAT_MS);
    return () => clearInterval(timer);
  }, [ringing, fresh, ring]);

  return waiting;
}
