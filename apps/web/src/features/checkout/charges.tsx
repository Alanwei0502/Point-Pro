import { cn } from "cn";
import { useFormatter, useTranslations } from "next-intl";
import type { ReactNode } from "react";

import type { components } from "@/lib/api/schema";
import { twd } from "@/lib/money";

type Props = {
  charges: components["schemas"]["Charges"];
  large?: boolean; // 這一頁最重要的數字
  children?: ReactNode; // 接在合計後面，例如「已結帳」
};

// 應付金額。有折扣或服務費時先列出小計，店員與顧客都看得出合計怎麼來的。
export function Charges({ charges, large, children }: Props) {
  const t = useTranslations("Charges");
  const format = useFormatter();
  const { subtotal, discount, serviceCharge, serviceChargePercent, total } = charges;
  const adjustments = [
    ...(discount ? [{ label: discount.name, amount: -discount.amount }] : []),
    ...(serviceCharge > 0 ? [{ label: t("serviceCharge", { percent: serviceChargePercent }), amount: serviceCharge }] : []),
  ];
  return (
    <div className="flex flex-col items-end gap-1">
      {adjustments.length > 0 && (
        <dl className="grid grid-cols-[auto_auto] gap-x-4 text-right text-muted-foreground tabular-nums pos:text-lg/6">
          {[{ label: t("subtotal"), amount: subtotal }, ...adjustments].map((r, i) => (
            <div key={i} className="col-span-2 grid grid-cols-subgrid">
              <dt className="min-w-0 break-words">{r.label}</dt>
              <dd>{format.number(r.amount, twd)}</dd>
            </div>
          ))}
        </dl>
      )}
      <p className={cn("text-lg font-semibold", large ? "text-3xl font-bold" : "pos:text-xl")}>
        {t("total", { total: format.number(total, twd) })} {children}
      </p>
    </div>
  );
}
