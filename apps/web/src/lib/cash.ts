const NOTES = [100, 500, 1000];

// 客人最可能拿出來的金額：剛好，或湊到下一張 100、500、1000 元。
export function cashSuggestions(total: number): number[] {
  return [...new Set([total, ...NOTES.map((note) => Math.ceil(total / note) * note)])];
}
