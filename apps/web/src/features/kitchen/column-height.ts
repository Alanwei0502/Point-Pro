import { createContext, type RefObject, useLayoutEffect, useState } from "react";

export const ColumnHeight = createContext<number | undefined>(undefined);

export function useColumnHeight(board: RefObject<HTMLElement | null>) {
  const [height, setHeight] = useState<number>();
  useLayoutEffect(() => {
    const el = board.current;
    if (!el) {
      return;
    }
    const measure = () => setHeight(getComputedStyle(el).columnWidth === "auto" ? undefined : el.clientHeight);
    measure();
    const resize = new ResizeObserver(measure);
    resize.observe(el);
    return () => resize.disconnect();
  }, [board]);
  return height;
}
