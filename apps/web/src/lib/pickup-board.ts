import { cookFrom, type Order } from "./kitchen";
import { dishes, remaining } from "./order-item";

// 看板上的一個號碼。客人都看得到這個畫面，所以只帶單號，不帶稱呼、電話與餐點。
export type Call = { id: string; number: number; ready: boolean; since: string };

// 一直沒有人來拿的不再叫號，否則每天忘記按的會越積越多；店員仍然能在待出餐找到。
const FORGOTTEN_MS = 12 * 60 * 60_000;

export const callsOf = (orders: Order[]): Call[] =>
  orders
    .filter((o) => o.awaitingPickup)
    .map((o) => ({ id: o.id, number: o.number, ready: o.items.flatMap(dishes).every((d) => remaining(d) === 0), since: cookFrom(o) }));

// 現在要顯示哪些。晚一點才要拿的線上外帶，到了該開始做的時間才出現；提早做好的馬上叫號。
export function boardAt(calls: Call[], now: number): { preparing: Call[]; ready: Call[] } {
  const current = calls.filter((c) => Date.parse(c.since) > now - FORGOTTEN_MS);
  return {
    preparing: current.filter((c) => !c.ready && Date.parse(c.since) <= now),
    ready: current.filter((c) => c.ready),
  };
}

// 可以取餐的順序：剛好的在最前面，其他的不動，客人才不用重新找。
export function callOrder(previous: string[], ready: string[]): string[] {
  const fresh = ready.filter((id) => !previous.includes(id));
  return [...fresh.reverse(), ...previous.filter((id) => ready.includes(id))];
}
