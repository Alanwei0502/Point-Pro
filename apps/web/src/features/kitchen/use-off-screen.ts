import { type RefObject, useEffect, useState } from "react";

// 左右滑動的清單裡，有一整欄看不到的有幾個（長的訂單會跨好幾欄）：before 在左邊（比較早的），after 在右邊（比較晚的）。
// items 改變時重新計算。
export function useOffScreen(list: RefObject<HTMLElement | null>, items: unknown) {
  const [hidden, setHidden] = useState({ before: 0, after: 0 });
  useEffect(() => {
    const el = list.current;
    if (!el) {
      return;
    }
    const measure = () => {
      const { left, right } = el.getBoundingClientRect();
      const pieces = [...el.children].map((child) => [...child.getClientRects()]).filter((p) => p.length > 0);
      // 差不到 1px 的是四捨五入。
      const before = pieces.filter((p) => p[0].right <= left + 1).length;
      const after = pieces.filter((p) => p[p.length - 1].left >= right - 1).length;
      setHidden((was) => (was.before === before && was.after === after ? was : { before, after }));
    };
    const resize = new ResizeObserver(measure); // 開始觀察時就會先算一次
    resize.observe(el);
    [...el.children].forEach((child) => resize.observe(child));
    el.addEventListener("scroll", measure, { passive: true });
    return () => {
      resize.disconnect();
      el.removeEventListener("scroll", measure);
    };
  }, [list, items]);

  const turn = (direction: -1 | 1) =>
    list.current?.scrollBy({ left: direction * list.current.clientWidth, behavior: "smooth" });
  return { ...hidden, turn };
}
