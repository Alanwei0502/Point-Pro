// 後台總覽的營業額：可以選的期間，以及畫圖要用的計算。

export const periods = [1, 7, 30] as const;
export type Period = (typeof periods)[number];

// 網址上的期間是使用者可以亂改的值，不認得的都當成最近 7 天。
export const parsePeriod = (value: string | string[] | undefined): Period =>
  periods.find((days) => String(days) === value) ?? 7;

// 前一段期間沒有營業額時沒辦法比較，回傳 undefined。
export const changePercent = (total: number, previous: number) =>
  previous > 0 ? Math.round(((total - previous) / previous) * 100) : undefined;

// 圖表刻度的最大值：第一個不小於資料的 1、2、4、6、8、10 × 10ⁿ，而且一半也要是整數。
export function axisTop(max: number): number {
  if (max <= 0) {
    return 100;
  }
  const unit = 10 ** Math.floor(Math.log10(max));
  return [1, 2, 4, 6, 8, 10].map((n) => n * unit).find((top) => top >= max && top % 2 === 0)!;
}
