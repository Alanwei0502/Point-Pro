"use client";

import { cn } from "cn";
import { Minus, Plus, X } from "lucide-react";
import { useTranslations } from "next-intl";
import { type KeyboardEvent, type PointerEvent, useEffect, useRef, useState } from "react";

import { fixtureClass, FloorMap, tableClass } from "@/components/floor-map";
import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { Field } from "@/components/forms/field";
import { Button } from "@/components/ui/button";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import type { components } from "@/lib/api/schema";
import { freeSpot, type Grid, move, overlapping, position, type Rect, resize, smallest, tableSize } from "@/lib/floor-plan";

import { saveFloorPlan } from "./actions";

type Schemas = components["schemas"];
type Shape = Schemas["TablePlacement"]["shape"];
type TableItem = Rect & { kind: "table"; key: string; shape: Shape };
type FixtureItem = Rect & { kind: "fixture"; key: string; label: string };
type Item = TableItem | FixtureItem;
type Layout = { grid: Grid; items: Item[] };

const PRESETS = ["door", "counter", "kitchen", "restroom", "wall", "other"] as const;
const ARROWS: Record<string, [number, number]> = {
  ArrowLeft: [-1, 0],
  ArrowRight: [1, 0],
  ArrowUp: [0, -1],
  ArrowDown: [0, 1],
};

const isTable = (item: Item): item is TableItem => item.kind === "table";
const domId = (key: string) => `plan-${key}`;

function toLayout(plan: Schemas["FloorPlan"], tables: Schemas["Table"][]): Layout {
  return {
    grid: { columns: plan.columns, rows: plan.rows },
    items: [
      ...plan.fixtures.map((f, i): Item => ({ ...f, kind: "fixture", key: `fixture-${i}` })),
      ...tables.flatMap((t): Item[] => (t.placement ? [{ ...t.placement, kind: "table", key: t.id }] : [])),
    ],
  };
}

function toInput({ grid, items }: Layout): Schemas["FloorPlanInput"] {
  const rect = ({ x, y, width, height }: Item) => ({ x, y, width, height });
  return {
    plan: { ...grid, fixtures: items.flatMap((i) => (isTable(i) ? [] : [{ ...rect(i), label: i.label.trim() }])) },
    tables: items.filter(isTable).map((i) => ({ id: i.key, placement: { ...rect(i), shape: i.shape } })),
  };
}

// 座位圖編輯器。滑鼠與手指用拖的，鍵盤用方向鍵；改完按「儲存」才會一次送出。
export function Editor({
  brand,
  location,
  plan,
  tables,
}: {
  brand: string;
  location: string;
  plan: Schemas["FloorPlan"];
  tables: Schemas["Table"][];
}) {
  const t = useTranslations("FloorPlan");
  const common = useTranslations("Common");
  const [layout, setLayout] = useState(() => toLayout(plan, tables));
  const [initial] = useState(layout);
  const [saved, setSaved] = useState(layout);
  const [selectedKey, setSelectedKey] = useState<string>();
  const [announcement, setAnnouncement] = useState("");
  const map = useRef<HTMLDivElement>(null);
  const drag = useRef<{ item: Item; mode: "move" | "resize"; x: number; y: number }>(undefined);
  const submitted = useRef(layout);
  const added = useRef(0);
  // 剛擺上去的東西要等畫出來才能移動焦點。
  const focusNext = useRef<string>(undefined);
  useEffect(() => {
    if (focusNext.current) {
      document.getElementById(domId(focusNext.current))?.focus();
      focusNext.current = undefined;
    }
  });

  const byId = new Map(tables.map((table) => [table.id, table]));
  // 編輯途中被別人移除的桌位就不顯示了。
  const items = layout.items.filter((i) => !isTable(i) || byId.has(i.key));
  const { grid } = layout;
  const selected = items.find((i) => i.key === selectedKey);
  const unplaced = tables.filter((table) => !items.some((i) => i.key === table.id));
  const crowded = overlapping(items.filter(isTable));
  const unnamed = items.some((i) => !isTable(i) && !i.label.trim());
  const dirty = layout !== saved;
  useLeaveWarning(dirty, t("leave"));

  const nameOf = (item: Item) => (isTable(item) ? (byId.get(item.key)?.name ?? "") : item.label);
  const describe = (item: Item) =>
    t("position", { x: item.x + 1, y: item.y + 1, width: item.width, height: item.height });
  const setItems = (next: Item[]) => setLayout({ grid, items: next });
  const replace = (next: Item) => setItems(items.map((i) => (i.key === next.key ? next : i)));

  function placeTables(list: Schemas["Table"][]) {
    const next = [...items];
    for (const table of list) {
      const spot = freeSpot(tableSize(table.capacity), next, grid);
      next.push({ ...spot, kind: "table", key: table.id, shape: "rectangle" });
    }
    setItems(next);
    const last = next[next.length - 1];
    setSelectedKey(last.key);
    focusNext.current = last.key;
  }

  function addFixture(preset: (typeof PRESETS)[number]) {
    const key = `added-${added.current++}`;
    setItems([...items, { ...freeSpot({ width: 3, height: 1 }, items, grid), kind: "fixture", key, label: t(preset) }]);
    setSelectedKey(key);
    focusNext.current = key;
  }

  function remove(item: Item) {
    setItems(items.filter((i) => i.key !== item.key));
    setSelectedKey(undefined);
    setAnnouncement(t("removed", { name: nameOf(item) }));
    map.current?.focus();
  }

  function onPointerDown(event: PointerEvent, item: Item, mode: "move" | "resize") {
    if (event.button !== 0) {
      return;
    }
    event.currentTarget.setPointerCapture(event.pointerId);
    drag.current = { item, mode, x: event.clientX, y: event.clientY };
    setSelectedKey(item.key);
  }

  function onPointerMove(event: PointerEvent) {
    if (!drag.current || !map.current) {
      return;
    }
    const { item, mode, x, y } = drag.current;
    const box = map.current.getBoundingClientRect();
    const dx = Math.round(((event.clientX - x) / box.width) * grid.columns);
    const dy = Math.round(((event.clientY - y) / box.height) * grid.rows);
    // 從按下去的位置算起，不是從上一次移動算起，才不會越拖越偏。
    const next = (mode === "move" ? move : resize)(item, dx, dy, grid);
    const now = items.find((i) => i.key === item.key);
    if (now && (now.x !== next.x || now.y !== next.y || now.width !== next.width || now.height !== next.height)) {
      replace({ ...now, x: next.x, y: next.y, width: next.width, height: next.height });
    }
  }

  const endDrag = () => {
    drag.current = undefined;
  };

  function onKeyDown(event: KeyboardEvent, item: Item) {
    const arrow = ARROWS[event.key];
    if (arrow) {
      event.preventDefault();
      const next = (event.shiftKey ? resize : move)(item, ...arrow, grid);
      setSelectedKey(item.key);
      replace(next);
      setAnnouncement(`${nameOf(next)} ${describe(next)}`);
    } else if (event.key === "Delete" || event.key === "Backspace") {
      event.preventDefault();
      remove(item);
    }
  }

  const min = smallest(items);
  const problem = crowded.size > 0 ? t("overlap") : unnamed ? t("unnamed") : undefined;

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div className="flex flex-wrap gap-4">
          <Stepper
            label={t("columns")}
            value={grid.columns}
            min={min.columns}
            max={48}
            onChange={(columns) => setLayout({ grid: { ...grid, columns }, items })}
          />
          <Stepper
            label={t("rows")}
            value={grid.rows}
            min={min.rows}
            max={48}
            onChange={(rows) => setLayout({ grid: { ...grid, rows }, items })}
          />
        </div>
        <ActionForm
          action={() => {
            submitted.current = layout;
            return saveFloorPlan(brand, location, toInput({ grid, items }));
          }}
          onSuccess={() => setSaved(submitted.current)}
          className="flex flex-wrap items-center gap-3"
        >
          <p role="status" className="text-sm text-muted-foreground">
            {problem ?? (dirty ? t("unsaved") : saved !== initial && t("upToDate"))}
          </p>
          {/* 存好之後按鈕會停用，留著焦點，用鍵盤的人才不會被丟回頁首。 */}
          <SubmitButton disabled={!dirty || problem !== undefined} focusableWhenDisabled>
            {common("save")}
          </SubmitButton>
        </ActionForm>
      </div>

      {unplaced.length > 0 && (
        <section aria-label={t("unplaced")} className="flex flex-wrap items-center gap-2">
          <h2 className="text-sm font-medium">{t("unplaced")}</h2>
          {unplaced.map((table) => (
            <Button
              key={table.id}
              variant="outline"
              size="sm"
              aria-label={t("place", { name: table.name })}
              onClick={() => placeTables([table])}
            >
              <Plus aria-hidden />
              {table.name}
            </Button>
          ))}
          {unplaced.length > 1 && (
            <Button size="sm" variant="secondary" onClick={() => placeTables(unplaced)}>
              {t("placeAll")}
            </Button>
          )}
        </section>
      )}

      <section aria-label={t("fixtures")} className="flex flex-wrap items-center gap-2">
        <h2 className="text-sm font-medium">{t("fixtures")}</h2>
        {PRESETS.map((preset) => (
          <Button
            key={preset}
            variant="outline"
            size="sm"
            aria-label={t("place", { name: t(preset) })}
            onClick={() => addFixture(preset)}
          >
            <Plus aria-hidden />
            {t(preset)}
          </Button>
        ))}
      </section>

      <FloorMap
        ref={map}
        grid={grid}
        role="group"
        aria-label={t("title")}
        aria-describedby="plan-help"
        tabIndex={-1}
        className="outline-none"
        style={{
          backgroundImage:
            "linear-gradient(to right, var(--border) 1px, transparent 1px), linear-gradient(to bottom, var(--border) 1px, transparent 1px)",
          backgroundSize: `${100 / grid.columns}% ${100 / grid.rows}%`,
        }}
      >
        {items.map((item) => {
          const active = item.key === selectedKey;
          const handlers = { onPointerMove, onPointerUp: endDrag, onPointerCancel: endDrag };
          return (
            <div
              key={item.key}
              style={position(item, grid)}
              // 固定設施在下面，桌子在上面，選到的在最上面。
              className={cn("absolute p-0.5", active ? "z-20" : isTable(item) && "z-10")}
            >
              <button
                id={domId(item.key)}
                type="button"
                aria-pressed={active}
                onClick={() => setSelectedKey(item.key)}
                onKeyDown={(event) => onKeyDown(event, item)}
                onPointerDown={(event) => onPointerDown(event, item, "move")}
                {...handlers}
                className={cn(
                  isTable(item) ? cn(tableClass(item), "border-field bg-background") : fixtureClass,
                  "touch-none outline-none select-none not-disabled:cursor-grab focus-visible:ring-3 focus-visible:ring-ring active:cursor-grabbing",
                  active && "ring-2 ring-foreground",
                  isTable(item) && crowded.has(item) && "border-destructive bg-destructive/20",
                )}
              >
                <span className="text-sm font-medium">{nameOf(item)}</span>
                {isTable(item) && (
                  <span className="text-xs text-muted-foreground">
                    {t("seats", { count: byId.get(item.key)?.capacity ?? 0 })}
                  </span>
                )}
                <span className="sr-only">{describe(item)}</span>
              </button>
              {active && (
                <>
                  {/* 貼著上緣或右緣時往內收，才不會被座位圖的邊界切掉。 */}
                  <Button
                    size="icon-xs"
                    aria-label={t("remove", { name: nameOf(item) })}
                    onClick={() => remove(item)}
                    className={cn(
                      "absolute rounded-full border-2 border-background bg-destructive text-background hover:bg-destructive/80",
                      item.y === 0 ? "top-0" : "-top-3",
                      item.x + item.width === grid.columns ? "right-0" : "-right-3",
                    )}
                  >
                    <X aria-hidden />
                  </Button>
                  {/* 只給滑鼠與手指；鍵盤用 Shift 加方向鍵，或下面的按鈕。 */}
                  <span
                    aria-hidden
                    onPointerDown={(event) => onPointerDown(event, item, "resize")}
                    {...handlers}
                    className="absolute -right-1.5 -bottom-1.5 size-4 cursor-nwse-resize touch-none rounded-full border-2 border-background bg-foreground pointer-coarse:-right-3 pointer-coarse:-bottom-3 pointer-coarse:size-6"
                  />
                </>
              )}
            </div>
          );
        })}
      </FloorMap>
      <p id="plan-help" className="text-sm text-muted-foreground">
        {t("help")}
      </p>
      <p role="status" className="sr-only">
        {announcement}
      </p>

      {selected && (
        <section
          aria-label={t("selected", { name: nameOf(selected) })}
          className="flex flex-wrap items-end gap-4 rounded-lg border p-4"
        >
          {isTable(selected) ? (
            <>
              <p className="self-center text-lg font-semibold">{nameOf(selected)}</p>
              <Field name="shape" label={t("shape")}>
                <NativeSelect
                  id="shape"
                  value={selected.shape}
                  onChange={(event) => replace({ ...selected, shape: event.target.value as Shape })}
                >
                  <NativeSelectOption value="rectangle">{t("rectangle")}</NativeSelectOption>
                  <NativeSelectOption value="round">{t("round")}</NativeSelectOption>
                </NativeSelect>
              </Field>
            </>
          ) : (
            <Field
              name="label"
              label={t("label")}
              value={selected.label}
              maxLength={20}
              autoComplete="off"
              onChange={(event) => replace({ ...selected, label: event.target.value })}
            />
          )}
          <Stepper
            label={t("width")}
            value={selected.width}
            min={1}
            max={grid.columns - selected.x}
            onChange={(width) => replace({ ...selected, width })}
          />
          <Stepper
            label={t("height")}
            value={selected.height}
            min={1}
            max={grid.rows - selected.y}
            onChange={(height) => replace({ ...selected, height })}
          />
        </section>
      )}
    </div>
  );
}

function Stepper({
  label,
  value,
  min,
  max,
  onChange,
}: {
  label: string;
  value: number;
  min: number;
  max: number;
  onChange: (value: number) => void;
}) {
  const t = useTranslations("FloorPlan");
  return (
    <div role="group" aria-label={label} className="flex flex-col gap-1.5">
      <span className="text-sm font-medium">{label}</span>
      <div className="flex items-center gap-1">
        <Button
          variant="outline"
          size="icon"
          aria-label={t("decrease", { label })}
          disabled={value <= min}
          focusableWhenDisabled
          onClick={() => onChange(value - 1)}
        >
          <Minus aria-hidden />
        </Button>
        <output className="w-8 text-center tabular-nums">{value}</output>
        <Button
          variant="outline"
          size="icon"
          aria-label={t("increase", { label })}
          disabled={value >= max}
          focusableWhenDisabled
          onClick={() => onChange(value + 1)}
        >
          <Plus aria-hidden />
        </Button>
      </div>
    </div>
  );
}

// 還沒儲存就要離開時先問一聲：關閉分頁由瀏覽器處理，站內連結要自己攔。
function useLeaveWarning(active: boolean, message: string) {
  useEffect(() => {
    if (!active) {
      return;
    }
    const onUnload = (event: BeforeUnloadEvent) => event.preventDefault();
    const onClick = (event: MouseEvent) => {
      const link = (event.target as Element).closest?.("a[href]:not([target=_blank], [href^='#'])");
      if (link && !event.metaKey && !event.ctrlKey && !window.confirm(message)) {
        event.preventDefault();
        event.stopPropagation();
      }
    };
    window.addEventListener("beforeunload", onUnload);
    document.addEventListener("click", onClick, true);
    return () => {
      window.removeEventListener("beforeunload", onUnload);
      document.removeEventListener("click", onClick, true);
    };
  }, [active, message]);
}
