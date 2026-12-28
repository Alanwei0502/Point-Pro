import type { components } from "@/lib/api/schema";
import type { Grid, Rect } from "@/lib/floor-plan";

// 編輯中的座位圖。API 把桌子和固定設施分開存，編輯時放在同一個清單，才能用同樣的方式移動。
type Schemas = components["schemas"];
export type Shape = Schemas["TablePlacement"]["shape"];
type TableItem = Rect & { kind: "table"; key: string; shape: Shape };
type FixtureItem = Rect & { kind: "fixture"; key: string; label: string };
export type Item = TableItem | FixtureItem;
export type Layout = { grid: Grid; items: Item[] };

export const isTable = (item: Item): item is TableItem => item.kind === "table";

export function toLayout(plan: Schemas["FloorPlan"], tables: Schemas["Table"][]): Layout {
  return {
    grid: { columns: plan.columns, rows: plan.rows },
    items: [
      ...plan.fixtures.map((f, i): Item => ({ ...f, kind: "fixture", key: `fixture-${i}` })),
      ...tables.flatMap((t): Item[] => (t.placement ? [{ ...t.placement, kind: "table", key: t.id }] : [])),
    ],
  };
}

export function toInput({ grid, items }: Layout): Schemas["FloorPlanInput"] {
  const rect = ({ x, y, width, height }: Item) => ({ x, y, width, height });
  return {
    plan: { ...grid, fixtures: items.flatMap((i) => (isTable(i) ? [] : [{ ...rect(i), label: i.label.trim() }])) },
    tables: items.filter(isTable).map((i) => ({ id: i.key, placement: { ...rect(i), shape: i.shape } })),
  };
}
