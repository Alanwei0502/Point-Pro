import type { components } from "@/lib/api/schema";

type Schemas = components["schemas"];
export type Day = Schemas["ReservationDay"];
export type Reservation = Schemas["Reservation"];
export type Hold = Schemas["TableHold"];

// 一天之內的計算。整天的桌位佔用都已經在 day 裡，切換時間不用再問伺服器。

const ms = (iso: string) => Date.parse(iso);
const MINUTE = 60_000;

// start 是訂位的時間，from 是桌子從什麼時候開始要空著，通常相同。
export type Period = { start: number; from: number; until: number };

const overlaps = (hold: Hold, { from, until }: Pick<Period, "from" | "until">) => ms(hold.startsAt) < until && ms(hold.endsAt) > from;

// 從某個時間開始訂位，桌子要保留多久。修改訂位而時間不變時，和 API 相同：沿用原本的結束時間；
// 客人遲到的話，桌子只要從現在開始空著，換得到剛空出來的桌子。
export function periodFrom(day: Day, time: string, editing?: Reservation): Period {
  const start = ms(time);
  if (!editing || ms(editing.startsAt) !== start) {
    return { start, from: start, until: start + day.diningMinutes * MINUTE };
  }
  const now = ms(day.now);
  const until = ms(editing.endsAt);
  return { start, from: now < until ? Math.max(start, now) : start, until };
}

// 看這段時間的座位圖時，桌子的狀態以什麼時候為準：正在進行就是現在，否則是開始的時候。
export function momentOf(day: Day, { from, until }: Period): number {
  const now = ms(day.now);
  return now > from && now < until ? now : from;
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

// 這張桌子在這段時間裡最早的佔用；已經離開的排在後面，才看得到現在是誰的桌子。except 是正在修改的訂位，自己的桌子不算被佔用；
// 時間不變時，就算上一組客人坐超時還沒走，原本保留的桌子也可以留著，和 API 相同。
export function holdOf(day: Day, table: string, period: Period, except?: Reservation): Hold | undefined {
  if (except && ms(except.startsAt) === period.start && day.holds.some((h) => h.tableId === table && h.reservationId === except.id)) {
    return undefined;
  }
  const moment = momentOf(day, period);
  const gone = (h: Hold) => Number(ms(h.endsAt) <= moment);
  return day.holds
    .filter((h) => h.tableId === table && overlaps(h, period) && (!except || h.reservationId !== except.id))
    .sort((a, b) => gone(a) - gone(b) || ms(a.startsAt) - ms(b.startsAt))
    .at(0);
}

// 整段時間都空著的桌子。
export const freeTables = (day: Day, period: Period, except?: Reservation) =>
  day.tables.filter((t) => !holdOf(day, t.id, period, except));

export const seatsOf = (tables: Pick<Schemas["Table"], "capacity">[]) => tables.reduce((sum, t) => sum + t.capacity, 0);

// 訂位時間到了還沒入座：遲到幾分鐘；連用餐時間都過了，就是忘記處理。
export function lateness(r: Reservation, now: string): number | "ended" | undefined {
  if (r.status !== "confirmed" || ms(now) < ms(r.startsAt)) {
    return undefined;
  }
  return ms(now) >= ms(r.endsAt) ? "ended" : Math.floor((ms(now) - ms(r.startsAt)) / MINUTE);
}
