const NOTES = [100, 500, 1000];

// 客人最可能拿出來的金額：剛好，或湊到下一張 100、500、1000 元。
export function cashSuggestions(total: number): number[] {
  return [...new Set([total, ...NOTES.map((note) => Math.ceil(total / note) * note)])];
}

// 清點時一種一種數的面額。少見的 200 與 2,000 元鈔填在「其他」。
export const DENOMINATIONS = [1000, 500, 100, 50, 10, 5, 1] as const;

// 各面額的張數加起來多少錢。還沒填或填錯的當成 0，邊輸入邊顯示時才不會變成 NaN。
export const countedTotal = (quantities: Partial<Record<number, string>>, other = ""): number =>
  DENOMINATIONS.reduce((sum, d) => sum + d * pieces(quantities[d]), pieces(other));

const pieces = (value = "") => (/^\d+$/.test(value) ? Number(value) : 0);
