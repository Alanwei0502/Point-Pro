import type { components } from "./api/schema";

// 一個選項群組的內容，不含 ID。常用選項群組與餐點上的選項群組共用。
export type OptionGroupContent = components["schemas"]["OptionGroupPresetInput"];

// 編輯中的群組。key 只給 React 辨識每一列，不會送出；id 是資料庫原有的 ID，新增的沒有。
export type OptionDraft = { key: string; id?: string; name: string; priceDelta: number };
export type GroupDraft = {
  key: string;
  id?: string;
  name: string;
  minSelect: number;
  maxSelect: number;
  options: OptionDraft[];
};

export const newOption = (): OptionDraft => ({ key: crypto.randomUUID(), name: "", priceDelta: 0 });

export const newGroup = (): GroupDraft => ({
  key: crypto.randomUUID(),
  name: "",
  minSelect: 1,
  maxSelect: 1,
  options: [newOption()],
});

// 編輯餐點原有的群組：保留 ID，顧客購物車裡已經選的選項才會繼續有效。
export function editGroup(group: components["schemas"]["MenuOptionGroup"]): GroupDraft {
  return { ...group, key: group.id, options: group.options.map((o) => ({ ...o, key: o.id })) };
}

// 複製成全新的群組，不帶原本的 ID。
export function copyGroup({ name, minSelect, maxSelect, options }: OptionGroupContent): GroupDraft {
  return {
    key: crypto.randomUUID(),
    name,
    minSelect,
    maxSelect,
    options: options.map((o) => ({ key: crypto.randomUUID(), name: o.name, priceDelta: o.priceDelta })),
  };
}

// 要送出的內容。
export function groupContent({ id, name, minSelect, maxSelect, options }: GroupDraft) {
  return {
    id,
    name: name.trim(),
    minSelect,
    maxSelect,
    options: options.map((o) => ({ id: o.id, name: o.name.trim(), priceDelta: o.priceDelta })),
  };
}

// 去掉和 taken 同名的群組。
export function withoutNames<T extends { name: string }>(groups: T[], taken: { name: string }[]): T[] {
  return groups.filter((g) => !taken.some((x) => x.name === g.name));
}
