import { useFormatter, useTranslations } from "next-intl";

import { Badge } from "@/components/ui/badge";
import type { components } from "@/lib/api/schema";
import { twd } from "@/lib/money";

// 訂單品項的內容與進度，顧客與門市看到的一樣。
export function OrderItemText({ item }: { item: components["schemas"]["OrderItem"] }) {
  const t = useTranslations("Orders");
  const format = useFormatter();
  const ordered = item.quantity - item.cancelledQuantity;
  return (
    <>
      <div className="mr-auto min-w-0">
        <p className={ordered === 0 ? "text-muted-foreground line-through" : "font-medium"}>
          {item.name} × {ordered || item.quantity}
        </p>
        <p className="text-sm text-muted-foreground">
          {[...item.options.map((o) => o.name), item.note].filter(Boolean).join("、")}
        </p>
      </div>
      {item.cancelledQuantity > 0 && (
        <Badge variant="destructive">{t("cancelled", { count: item.cancelledQuantity })}</Badge>
      )}
      {ordered > 0 && (
        <Badge variant={item.servedQuantity === ordered ? "secondary" : "default"}>
          {t("served", { served: item.servedQuantity, ordered })}
        </Badge>
      )}
      <span className="text-sm tabular-nums">{format.number(item.unitPrice * ordered, twd)}</span>
    </>
  );
}
