import type { components } from "./api/schema";

type Schemas = components["schemas"];

// 編輯中的套餐分組。key 只給 React 辨識每一列，不會送出；id 是資料庫原有的 ID，新增的沒有。
export type SetChoiceDraft = { key: string; id?: string; itemId: string; priceDelta: number };
export type SetGroupDraft = { key: string; id?: string; name: string; count: number; choices: SetChoiceDraft[] };

export const newSetChoice = (): SetChoiceDraft => ({ key: crypto.randomUUID(), itemId: "", priceDelta: 0 });

export const newSetGroup = (): SetGroupDraft => ({ key: crypto.randomUUID(), name: "", count: 1, choices: [newSetChoice()] });

// 保留 ID，顧客購物車裡已經選好的套餐才會繼續有效。
export const editSetGroup = (group: Schemas["MenuSetGroup"]): SetGroupDraft => ({
  ...group,
  key: group.id,
  choices: group.choices.map((c) => ({ ...c, key: c.id })),
});

// 要送出的內容。
export const setGroupContent = ({ id, name, count, choices }: SetGroupDraft): Schemas["MenuSetGroupInput"] => ({
  id,
  name: name.trim(),
  count,
  choices: choices.map(({ id, itemId, priceDelta }) => ({ id, itemId, priceDelta })),
});
