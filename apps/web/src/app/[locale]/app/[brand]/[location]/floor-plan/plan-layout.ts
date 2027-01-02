import type { components } from "@/lib/api/schema";
import type { Grid, Rect } from "@/lib/floor-plan";

// 編輯中的座位圖。API 把桌子和固定設施分開存，編輯時放在同一個清單，才能用同樣的方式移動。
type Schemas = components["schemas"];
export type Shape = Schemas["TablePlacement"]["shape"];
// 桌位的 key 就是它的 id，新增的也一樣，重送同一次儲存才不會變成兩張桌子。
type TableItem = Rect & { kind: "table"; key: string; name: string; capacity: number; onlineBookable: boolean; shape: Shape };
type FixtureItem = Rect & { kind: "fixture"; key: string; name: string };
export type Item = TableItem | FixtureItem;
export type Layout = { grid: Grid; items: Item[] };

export const isTable = (item: Item): item is TableItem => item.kind === "table";

export function toLayout(plan: Schemas["FloorPlan"], tables: Schemas["Table"][]): Layout {
  return {
    grid: { columns: plan.columns, rows: plan.rows },
    items: [
      ...plan.fixtures.map(
        ({ label, ...rect }, i): Item => ({ ...rect, kind: "fixture", key: `fixture-${i}`, name: label }),
      ),
      ...tables.map(
        (t): Item => ({
          ...t.placement,
          kind: "table",
          key: t.id,
          name: t.name,
          capacity: t.capacity,
          onlineBookable: t.onlineBookable,
        }),
      ),
    ],
  };
}

// saved 是上次儲存的樣子，用來知道刪除了哪些桌位。
export function toInput({ grid, items }: Layout, saved: Layout): Schemas["FloorPlanInput"] {
  const rect = ({ x, y, width, height }: Item) => ({ x, y, width, height });
  return {
    plan: { ...grid, fixtures: items.flatMap((i) => (isTable(i) ? [] : [{ ...rect(i), label: i.name.trim() }])) },
    tables: items.filter(isTable).map((i) => ({
      id: i.key,
      name: i.name.trim(),
      capacity: i.capacity,
      onlineBookable: i.onlineBookable,
      placement: { ...rect(i), shape: i.shape },
    })),
    removedTables: saved.items.filter((i) => isTable(i) && !items.some((now) => now.key === i.key)).map((i) => i.key),
  };
}

export function onlineSeats({ items }: Layout) {
  const seats = (tables: TableItem[]) => tables.reduce((sum, t) => sum + t.capacity, 0);
  const tables = items.filter(isTable);
  return { open: seats(tables.filter((t) => t.onlineBookable)), total: seats(tables) };
}
