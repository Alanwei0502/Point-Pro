// 座位圖的格子計算。單位都是「格」，左上角是 (0, 0)。

export type Rect = { x: number; y: number; width: number; height: number };
export type Grid = { columns: number; rows: number };

const clamp = (n: number, min: number, max: number) => Math.min(Math.max(n, min), max);

// 移動後仍然留在範圍內。
export function move<T extends Rect>(item: T, dx: number, dy: number, grid: Grid): T {
  return {
    ...item,
    x: clamp(item.x + dx, 0, grid.columns - item.width),
    y: clamp(item.y + dy, 0, grid.rows - item.height),
  };
}

// 左上角不動，改變大小。至少一格，也不會超出範圍。
export function resize<T extends Rect>(item: T, dw: number, dh: number, grid: Grid): T {
  return {
    ...item,
    width: clamp(item.width + dw, 1, grid.columns - item.x),
    height: clamp(item.height + dh, 1, grid.rows - item.y),
  };
}

export const overlaps = (a: Rect, b: Rect) =>
  a.x < b.x + b.width && b.x < a.x + a.width && a.y < b.y + b.height && b.y < a.y + a.height;

// 和其他東西重疊的有哪些。
export function overlapping<T extends Rect>(items: T[]): Set<T> {
  return new Set(items.filter((a) => items.some((b) => a !== b && overlaps(a, b))));
}

// 由左到右、由上到下找第一個放得下的空位，四周盡量留一格走道。都放不下時放在左上角，讓使用者自己移。
export function freeSpot(size: Pick<Rect, "width" | "height">, taken: Rect[], grid: Grid): Rect {
  for (const gap of [1, 0]) {
    for (let y = gap; y + size.height + gap <= grid.rows; y++) {
      for (let x = gap; x + size.width + gap <= grid.columns; x++) {
        const around = { x: x - gap, y: y - gap, width: size.width + gap * 2, height: size.height + gap * 2 };
        if (!taken.some((t) => overlaps(around, t))) {
          return { ...size, x, y };
        }
      }
    }
  }
  return { ...size, x: 0, y: 0 };
}

// 把拿掉的桌子放回原位；原位已經有別的桌子或不在場地裡時，另外找空位。
export function putBack<T extends Rect>(item: T, tables: Rect[], grid: Grid): T {
  const fits = item.x + item.width <= grid.columns && item.y + item.height <= grid.rows;
  if (fits && !tables.some((t) => overlaps(t, item))) {
    return item;
  }
  const size = { width: Math.min(item.width, grid.columns), height: Math.min(item.height, grid.rows) };
  return { ...item, ...freeSpot(size, tables, grid) };
}

// 照店家自己的編法接著編桌號：A6 之後是 A7，「包廂」之後是「包廂2」。跳過已經有的。
export function nextName(previous: string | undefined, taken: string[]): string {
  const [, prefix, digits] = /^(.*?)(\d{0,9})$/.exec(previous ?? "")!;
  for (let n = Number(digits || (prefix ? 1 : 0)) + 1; ; n++) {
    // 保留補零的寫法，例如 01 之後是 02。
    const name = prefix.slice(0, 40) + String(n).padStart(digits.length, "0");
    if (!taken.includes(name)) {
      return name;
    }
  }
}

// 能縮到多小：不能把已經擺好的東西切掉。
export function smallest(items: Rect[]): Grid {
  return {
    columns: Math.max(8, ...items.map((i) => i.x + i.width)),
    rows: Math.max(6, ...items.map((i) => i.y + i.height)),
  };
}

// 換算成畫面上的位置。用百分比，格局會跟著螢幕寬度縮放。
export function position(rect: Rect, grid: Grid) {
  const percent = (n: number, total: number) => `${(n / total) * 100}%`;
  return {
    left: percent(rect.x, grid.columns),
    top: percent(rect.y, grid.rows),
    width: percent(rect.width, grid.columns),
    height: percent(rect.height, grid.rows),
  };
}
