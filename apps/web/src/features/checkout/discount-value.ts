import type { useFormatter } from "next-intl";

import type { components } from "@/lib/api/schema";
import { twd } from "@/lib/money";

// 折扣的內容：-10% 或 -$100。
export const discountValue = (
  format: ReturnType<typeof useFormatter>,
  { percent, amount }: components["schemas"]["Discount"],
) => (percent === undefined ? format.number(-(amount ?? 0), twd) : format.number(-percent / 100, { style: "percent" }));
