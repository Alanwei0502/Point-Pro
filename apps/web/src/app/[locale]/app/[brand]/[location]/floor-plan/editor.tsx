"use client";

import { cn } from "cn";
import { Plus, X } from "lucide-react";
import { useTranslations } from "next-intl";
import { type KeyboardEvent, useEffect, useRef, useState } from "react";

import { fixtureClass, FloorMap, tableClass } from "@/components/floor-map";
import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { Field } from "@/components/forms/field";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { seatsOf } from "@/features/reservations/day";
import type { components } from "@/lib/api/schema";
import { freeSpot, move, nextName, overlapping, position, putBack, resize, smallest } from "@/lib/floor-plan";

import { saveFloorPlan } from "./actions";
import { isTable, type Item, type Shape, toInput, toLayout } from "./plan-layout";
import { Stepper } from "./stepper";
import { useDrag } from "./use-drag";
import { useLeaveWarning } from "./use-leave-warning";

type Schemas = components["schemas"];

const PRESETS = ["door", "counter", "kitchen", "restroom", "wall", "other"] as const;
const ARROWS: Record<string, [number, number]> = {
  ArrowLeft: [-1, 0],
  ArrowRight: [1, 0],
  ArrowUp: [0, -1],
  ArrowDown: [0, 1],
};

const domId = (key: string) => `plan-${key}`;

// 座位圖編輯器，桌位也在這裡新增、修改與刪除。滑鼠與手指用拖的，鍵盤用方向鍵；改完按「儲存」才會一次送出。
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

  const { grid, items } = layout;
  const placed = items.filter(isTable);
  const selected = items.find((i) => i.key === selectedKey);
  const online = placed.filter((i) => i.onlineBookable);
  const crowded = overlapping(placed);
  const unnamed = items.some((i) => !i.name.trim());
  const names = placed.map((i) => i.name.trim());
  const duplicate = names.find((name, i) => names.indexOf(name) !== i);
  const dirty = layout !== saved;
  useLeaveWarning(dirty, t("leave"));

  const describe = (item: Item) =>
    t("position", { x: item.x + 1, y: item.y + 1, width: item.width, height: item.height });
  const setItems = (next: Item[]) => setLayout({ grid, items: next });
  const replace = (next: Item) => setItems(items.map((i) => (i.key === next.key ? next : i)));
  const draggable = useDrag({
    map,
    grid,
    onStart: (item) => setSelectedKey(item.key),
    onChange: (key, rect) => setItems(items.map((i) => (i.key === key ? { ...i, ...rect } : i))),
  });

  function add(item: Item) {
    setItems([...items, item]);
    setSelectedKey(item.key);
    focusNext.current = item.key;
  }

  // 照著選到的（沒有就是最後一張）桌子再加一張：同一區的桌子通常一樣，桌號也接著編。
  function addTable() {
    const like = selected && isTable(selected) ? selected : placed.at(-1);
    add({
      ...freeSpot(like ?? { width: 2, height: 2 }, items, grid),
      kind: "table",
      key: crypto.randomUUID(),
      name: nextName(like?.name.trim(), names),
      capacity: like?.capacity ?? 4,
      onlineBookable: true,
      shape: like?.shape ?? "rectangle",
    });
  }

  function addFixture(preset: (typeof PRESETS)[number]) {
    const key = `added-${added.current++}`;
    add({ ...freeSpot({ width: 3, height: 1 }, items, grid), kind: "fixture", key, name: t(preset) });
  }

  async function save() {
    submitted.current = layout;
    const result = await saveFloorPlan(brand, location, toInput(layout, saved));
    // 還有人要用的桌子不能刪除，放回來讓使用者繼續編輯。
    const kept =
      result.error === "table_in_use" && saved.items.find((i) => isTable(i) && i.name.trim() === result.subject);
    if (kept) {
      setLayout((now) => ({ ...now, items: [...now.items, putBack(kept, now.items.filter(isTable), now.grid)] }));
      setSelectedKey(kept.key);
      setAnnouncement("");
    }
    return result;
  }

  function remove(item: Item) {
    setItems(items.filter((i) => i.key !== item.key));
    setSelectedKey(undefined);
    setAnnouncement(t("removed", { name: item.name }));
    map.current?.focus();
  }

  function onKeyDown(event: KeyboardEvent, item: Item) {
    const arrow = ARROWS[event.key];
    if (arrow) {
      event.preventDefault();
      const next = (event.shiftKey ? resize : move)(item, ...arrow, grid);
      setSelectedKey(item.key);
      replace(next);
      setAnnouncement(`${next.name} ${describe(next)}`);
    } else if (event.key === "Delete" || event.key === "Backspace") {
      event.preventDefault();
      remove(item);
    }
  }

  const min = smallest(items);
  const problem =
    crowded.size > 0
      ? t("overlap")
      : unnamed
        ? t("unnamed")
        : duplicate !== undefined
          ? t("duplicate", { name: duplicate })
          : undefined;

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
          action={save}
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

      {placed.length === 0 ? (
        <p className="text-muted-foreground">{t("noTables")}</p>
      ) : (
        <p role="status" className="text-sm text-muted-foreground">
          {t("onlineSeats", { online: seatsOf(online), total: seatsOf(placed) })}
          {online.length === 0 && <span className="ml-2 font-medium text-destructive">{t("allClosed")}</span>}
        </p>
      )}

      <section aria-label={t("add")} className="flex flex-wrap items-center gap-2">
        <h2 className="text-sm font-medium">{t("add")}</h2>
        <Button size="sm" aria-label={t("place", { name: t("table") })} onClick={addTable}>
          <Plus aria-hidden />
          {t("table")}
        </Button>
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
                {...draggable(item, "move")}
                className={cn(
                  isTable(item) ? cn(tableClass(item), "border-field bg-background") : fixtureClass,
                  "touch-none outline-none select-none not-disabled:cursor-grab focus-visible:ring-3 focus-visible:ring-ring active:cursor-grabbing",
                  active && "ring-2 ring-foreground",
                  isTable(item) && crowded.has(item) && "border-destructive bg-destructive/20",
                )}
              >
                <span className="text-sm font-medium">{item.name}</span>
                {isTable(item) && (
                  <span className="text-xs text-muted-foreground">
                    {t("seats", { count: item.capacity })}
                  </span>
                )}
                {isTable(item) && !item.onlineBookable && (
                  <span className="max-w-full truncate text-xs text-muted-foreground">{t("walkInOnly")}</span>
                )}
                <span className="sr-only">{describe(item)}</span>
              </button>
              {active && (
                <>
                  {/* 貼著上緣或右緣時往內收，才不會被座位圖的邊界切掉。 */}
                  <Button
                    size="icon-xs"
                    aria-label={t("remove", { name: item.name })}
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
                    {...draggable(item, "resize")}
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
          aria-label={t("selected", { name: selected.name })}
          className="flex flex-wrap items-end gap-4 rounded-lg border p-4"
        >
          <Field
            name="name"
            label={t(isTable(selected) ? "tableName" : "label")}
            value={selected.name}
            maxLength={isTable(selected) ? 50 : 20}
            autoComplete="off"
            onChange={(event) => replace({ ...selected, name: event.target.value })}
          />
          {isTable(selected) && (
            <>
              <Stepper
                label={t("capacity")}
                value={selected.capacity}
                min={1}
                max={50}
                onChange={(capacity) => replace({ ...selected, capacity })}
              />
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
          {isTable(selected) && (
            <div className="flex basis-full flex-col gap-1.5">
              <Label>
                <Checkbox
                  checked={selected.onlineBookable}
                  onCheckedChange={(onlineBookable) => replace({ ...selected, onlineBookable })}
                />
                {t("onlineBookable")}
              </Label>
              <p className="text-xs text-muted-foreground">{t("onlineBookableHint")}</p>
            </div>
          )}
        </section>
      )}
    </div>
  );
}
