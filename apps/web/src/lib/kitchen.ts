import type { components } from "@/lib/api/schema";
import { type Dish, dishes, remaining } from "@/lib/order-item";

export type Order = components["schemas"]["Order"];
export type TicketLine = Dish & { remaining: number };
// since 是從什麼時候開始等。線上外帶是該開始做的時間，不是點餐的時間。
export type Ticket = Order & { lines: TicketLine[]; since: string };
// 把某一項改成總共上了幾份。version 不符合代表別人先改過了，伺服器會拒絕。
export type ServedChange = { item: string } & components["schemas"]["ServedInput"];

// 廚房要做的訂單。上完的餐點不列；取消的留著，廚房才知道不用做。套餐分成裡面的每一道。
// 清單裡還有「上完但沒結帳」的外帶，那是櫃檯的事。
// 晚一點才要拿的線上外帶，到了該開始做的時間才出現。
// shown 決定要看哪幾道，只看一個出餐區時用（inStation）。
export function tickets(orders: Order[], now: number, shown: (dish: Dish) => boolean = () => true): Ticket[] {
  return orders
    .filter((o) => !o.online || Date.parse(o.online.startAt) <= now)
    .map((o) => ({
      ...o,
      since: cookFrom(o),
      lines: o.items
        .flatMap(dishes)
        .filter(shown)
        .map((i) => ({ ...i, remaining: remaining(i) }))
        .filter((i) => i.remaining > 0 || i.cancelledQuantity > 0),
    }))
    .filter((o) => o.lines.some((l) => l.remaining > 0))
    .sort((a, b) => Date.parse(a.since) - Date.parse(b.since));
}

// 付款拖了一下才成立時，可能已經過了該開始做的時間，那就從成立算起。
export const cookFrom = ({ createdAt, online }: Order) =>
  online && Date.parse(online.startAt) > Date.parse(createdAt) ? online.startAt : createdAt;

// 是不是一份套餐裡列出來的第一道：套餐的名稱與備註每一道都帶著，畫面上只在這裡寫一次。
export const opensSet = (line: TicketLine, previous: TicketLine | undefined) =>
  line.set !== undefined && (line.set !== previous?.set || line.note !== previous.note);

// 品項是不是在這個出餐區做。station 是空字串代表沒有分區的；下單之後才刪除的出餐區也算在裡面。
export function inStation(station: string, stations: { id: string }[]) {
  return ({ stationId = "" }: { stationId?: string }) =>
    (stations.some((s) => s.id === stationId) ? stationId : "") === station;
}

export const waitedMinutes = (since: string, now: number) => Math.max(0, Math.floor((now - Date.parse(since)) / 60_000));

const LATE_MINUTES = 10;
const OVERDUE_MINUTES = 20;

export type Urgency = "normal" | "late" | "overdue";

export function urgency(minutes: number): Urgency {
  if (minutes >= OVERDUE_MINUTES) {
    return "overdue";
  }
  return minutes >= LATE_MINUTES ? "late" : "normal";
}

// 等太久時整條標題變色，遠遠看也知道先做哪一張。
export const headerColors: Record<Urgency, string> = {
  normal: "bg-muted",
  late: "bg-amber-400 text-black",
  overdue: "bg-red-600 text-white",
};

// 和看過的訂單比較，找出新來的。第一次（seen 是 undefined）只記住，不算新來的。
export function arrivals(seen: ReadonlySet<string> | undefined, ids: string[]) {
  return {
    fresh: seen ? ids.filter((id) => !seen.has(id)) : [],
    seen: new Set([...(seen ?? []), ...ids]),
  };
}

// 這幾項各上 count 份（沒有給就是剩下的全部），以及按錯時的復原。
export function serveAll(lines: TicketLine[], count?: number): { changes: ServedChange[]; undo: ServedChange[] } {
  const todo = lines.filter((l) => l.remaining > 0);
  return {
    changes: todo.map((l) => ({
      item: l.id,
      version: l.version,
      servedQuantity: l.servedQuantity + Math.min(count ?? l.remaining, l.remaining),
    })),
    // 每次修改版本會加一，所以復原時要帶下一版。這段時間別人改過的話版本又不同，不會蓋掉別人的操作。
    undo: todo.map((l) => ({ item: l.id, version: l.version + 1, servedQuantity: l.servedQuantity })),
  };
}
