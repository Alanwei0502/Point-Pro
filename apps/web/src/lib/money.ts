// 金額一律是新台幣整數元。搭配 next-intl 的 format.number(price, twd) 使用。
export const twd = { style: "currency", currency: "TWD", maximumFractionDigits: 0 } as const;
