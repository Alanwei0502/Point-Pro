import { type PointerEvent, type RefObject, useRef } from "react";

import { type Grid, move, type Rect, resize } from "@/lib/floor-plan";

import type { Item } from "./plan-layout";

type Mode = "move" | "resize";

// 用滑鼠或手指拖曳來移動、改變大小。map 是整張座位圖，用來把移動的像素換算成格數。
// 只有位置真的變了才呼叫 onChange。
export function useDrag({
  map,
  grid,
  onStart,
  onChange,
}: {
  map: RefObject<HTMLElement | null>;
  grid: Grid;
  onStart: (item: Item) => void;
  onChange: (key: string, rect: Rect) => void;
}) {
  const drag = useRef<{ item: Item; mode: Mode; x: number; y: number; last: Rect }>(undefined);

  function onPointerMove(event: PointerEvent) {
    if (!drag.current || !map.current) {
      return;
    }
    const { item, mode, x, y, last } = drag.current;
    const box = map.current.getBoundingClientRect();
    const dx = Math.round(((event.clientX - x) / box.width) * grid.columns);
    const dy = Math.round(((event.clientY - y) / box.height) * grid.rows);
    // 從按下去的位置算起，不是從上一次移動算起，才不會越拖越偏。
    const next = (mode === "move" ? move : resize)(item, dx, dy, grid);
    if (last.x !== next.x || last.y !== next.y || last.width !== next.width || last.height !== next.height) {
      drag.current.last = next;
      onChange(item.key, { x: next.x, y: next.y, width: next.width, height: next.height });
    }
  }

  const end = () => {
    drag.current = undefined;
  };

  // 要放在可以拖的元素上的事件。
  return (item: Item, mode: Mode) => ({
    onPointerDown(event: PointerEvent) {
      if (event.button !== 0) {
        return;
      }
      event.currentTarget.setPointerCapture(event.pointerId);
      drag.current = { item, mode, x: event.clientX, y: event.clientY, last: item };
      onStart(item);
    },
    onPointerMove,
    onPointerUp: end,
    onPointerCancel: end,
  });
}
