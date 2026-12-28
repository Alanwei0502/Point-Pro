import type { components } from "@/lib/api/schema";

type Schemas = components["schemas"];
export type Day = Schemas["ReservationDay"];
export type Reservation = Schemas["Reservation"];
export type Hold = Schemas["TableHold"];

// 一天之內的計算。整天的桌位佔用都已經在 day 裡，切換時間不用再問伺服器。

const ms = (iso: string) => Date.parse(iso);
const MINUTE = 60_000;

export type Period = { from: number; until: number };

const overlaps = (hold: Hold, { from, until }: Period) => ms(hold.startsAt) < until && ms(hold.endsAt) > from;

// 從某個時間開始訂位，會保留到什麼時候。修改訂位而時間不變時，沿用原本的結束時間，和 API 相同。
export function periodFrom(day: Day, start: string, editing?: Reservation): Period {
  const from = ms(start);
  const same = editing && ms(editing.startsAt) === from;
  return { from, until: same ? ms(editing.endsAt) : from + day.diningMinutes * MINUTE };
}

// 時間列上的時間：所有時段，加上不在時段裡的訂位（營業規則改過之後會有）。
export function timesOf(day: Day): string[] {
  const active = day.reservations.filter((r) => r.status === "confirmed" || r.status === "seated");
  const all = new Map([...day.slots, ...active.map((r) => r.startsAt)].reverse().map((iso) => [ms(iso), iso]));
  return [...all.entries()].sort(([a], [b]) => a - b).map(([, iso]) => iso);
}

// 還可以訂這個時間嗎。不看有沒有空桌。
export function bookable(day: Day, start: string, editing?: Reservation): boolean {
  const at = ms(start);
  if (editing && ms(editing.startsAt) === at) {
    return true;
  }
  return at >= ms(day.bookableFrom) && day.slots.some((s) => ms(s) === at);
}

// 某個時間點坐在店裡的人數。併桌的客人有好幾筆佔用，只算一次。
export function peopleAt(day: Day, start: string): number {
  const at = ms(start);
  const parties = new Map(
    day.holds
      .filter((h) => overlaps(h, { from: at, until: at + 1 }))
      .map((h) => [h.visitId ?? h.reservationId, h.partySize]),
  );
  return [...parties.values()].reduce((sum, n) => sum + n, 0);
}

// 一開始看哪個時間：今天看現在，其他天看人最多的時間。
export function startTime(day: Day, times: string[]): string | undefined {
  const now = ms(day.now);
  const first = times.at(0);
  const last = times.at(-1);
  if (first && last && now >= ms(first) && now < ms(last) + day.diningMinutes * MINUTE) {
    return times.findLast((t) => ms(t) <= now);
  }
  return times.reduce<string | undefined>(
    (best, t) => (best === undefined || peopleAt(day, t) > peopleAt(day, best) ? t : best),
    undefined,
  );
}

// 這張桌子在這段時間裡最早的佔用。except 是正在修改的訂位，自己的桌子不算被佔用；
// 時間不變時，就算上一組客人坐超時還沒走，原本保留的桌子也可以留著，和 API 相同。
export function holdOf(day: Day, table: string, period: Period, except?: Reservation): Hold | undefined {
  if (except && ms(except.startsAt) === period.from && day.holds.some((h) => h.tableId === table && h.reservationId === except.id)) {
    return undefined;
  }
  return day.holds
    .filter((h) => h.tableId === table && overlaps(h, period) && (!except || h.reservationId !== except.id))
    .sort((a, b) => ms(a.startsAt) - ms(b.startsAt))
    .at(0);
}

// 整段時間都空著的桌子。
export const freeTables = (day: Day, period: Period, except?: Reservation) =>
  day.tables.filter((t) => !holdOf(day, t.id, period, except));

export const seatsOf = (tables: Schemas["Table"][]) => tables.reduce((sum, t) => sum + t.capacity, 0);

// 訂位時間到了還沒入座：遲到幾分鐘；連用餐時間都過了，就是忘記處理。
export function lateness(r: Reservation, now: string): number | "ended" | undefined {
  if (r.status !== "confirmed" || ms(now) < ms(r.startsAt)) {
    return undefined;
  }
  return ms(now) >= ms(r.endsAt) ? "ended" : Math.floor((ms(now) - ms(r.startsAt)) / MINUTE);
}
