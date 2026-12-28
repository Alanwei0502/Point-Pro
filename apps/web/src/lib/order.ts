// 把第 index 個往前（-1）或往後（+1）移一格，回傳新的順序；已經在邊界時回傳 undefined。
export function moved<T>(list: readonly T[], index: number, delta: -1 | 1): T[] | undefined {
  const target = index + delta;
  if (target < 0 || target >= list.length) {
    return undefined;
  }
  const next = [...list];
  [next[index], next[target]] = [next[target], next[index]];
  return next;
}
