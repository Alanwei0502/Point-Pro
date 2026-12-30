import { useFormatter, useTranslations } from "next-intl";
import type { ReactNode } from "react";

import type { components } from "@/lib/api/schema";
import { twd } from "@/lib/money";

type Props = {
  charges: Pick<components["schemas"]["Visit"], "subtotal" | "serviceChargePercent" | "serviceCharge" | "total">;
  children?: ReactNode; // 接在合計後面，例如「已結帳」
};

// 應付金額。有服務費時先列出小計，店員與顧客都看得出合計怎麼來的。
export function Charges({ charges, children }: Props) {
  const t = useTranslations("Charges");
  const format = useFormatter();
  const rows =
    charges.serviceCharge > 0
      ? [
          { label: t("subtotal"), amount: charges.subtotal },
          { label: t("serviceCharge", { percent: charges.serviceChargePercent }), amount: charges.serviceCharge },
        ]
      : [];
  return (
    <div className="flex flex-col items-end gap-1">
      {rows.length > 0 && (
        <dl className="grid grid-cols-[auto_auto] gap-x-4 text-right text-muted-foreground tabular-nums">
          {rows.map((r) => (
            <div key={r.label} className="col-span-2 grid grid-cols-subgrid">
              <dt>{r.label}</dt>
              <dd>{format.number(r.amount, twd)}</dd>
            </div>
          ))}
        </dl>
      )}
      <p className="text-lg font-semibold">
        {t("total", { total: format.number(charges.total, twd) })} {children}
      </p>
    </div>
  );
}
