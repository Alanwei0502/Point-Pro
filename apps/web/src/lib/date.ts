// 日曆日期一律用 YYYY-MM-DD 字串，不含時區；計算時當成 UTC，才不會受執行環境的時區影響。
export function addDays(date: string, days: number): string {
  const d = new Date(`${date}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + days);
  return d.toISOString().slice(0, 10);
}

// 網址上的日期是使用者可以亂改的值，格式不對或不存在的日期都當成沒有指定。
export function parseDate(value: string | string[] | undefined): string | undefined {
  if (typeof value !== "string" || !/^\d{4}-\d{2}-\d{2}$/.test(value)) {
    return undefined;
  }
  const d = new Date(`${value}T00:00:00Z`);
  return !Number.isNaN(d.getTime()) && d.toISOString().startsWith(value) ? value : undefined;
}

// 某個時間點在當地是哪一天。瑞典的日期格式剛好是 YYYY-MM-DD。
export const dateIn = (iso: string, timeZone: string) =>
  new Intl.DateTimeFormat("sv-SE", { timeZone, dateStyle: "short" }).format(new Date(iso));

// 給 format.dateTime(calendarDate(date), dayFormat) 使用。
export const calendarDate = (date: string) => new Date(`${date}T00:00:00Z`);

export const dayFormat = {
  timeZone: "UTC",
  year: "numeric",
  month: "long",
  day: "numeric",
  weekday: "short",
} as const;

export const clockFormat = { hour: "2-digit", minute: "2-digit", hourCycle: "h23" } as const;

// 一眼看得出是哪一天，用在空間小的地方。
export const shortDayFormat = { timeZone: "UTC", month: "numeric", day: "numeric", weekday: "short" } as const;

// 訂單的時間。通常只要幾點幾分；不是今天的要加上日期，否則會以為是今天的。
export function stampFormat(iso: string, now: string, timeZone: string) {
  const time = { ...clockFormat, timeZone };
  const today = dateIn(iso, timeZone) === dateIn(now, timeZone);
  return today ? time : ({ ...time, month: "numeric", day: "numeric" } as const);
}
