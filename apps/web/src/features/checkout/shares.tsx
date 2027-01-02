import { useFormatter, useTranslations } from "next-intl";

import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { Badge } from "@/components/ui/badge";
import type { components } from "@/lib/api/schema";
import { twd } from "@/lib/money";
import type { SplitLine } from "@/lib/split";

import { cancelSplit, checkoutShare } from "./actions";
import { CheckoutDialog } from "./checkout-dialog";

type Schemas = components["schemas"];

type Props = {
  brand: string;
  location: string;
  visit: Pick<Schemas["Visit"], "id" | "shares" | "canCheckout">;
  where: string; // 哪一桌
  lines: SplitLine[];
  customMethods: Schemas["CustomPaymentMethod"][];
  receipt?: boolean;
};

// 拆帳的每一份，一份一份結帳。
export function Shares({ brand, location, visit, where, lines, customMethods, receipt }: Props) {
  const t = useTranslations("Split");
  const format = useFormatter();
  const { shares } = visit;
  const untouched = shares.every((s) => !s.paid);
  const next = shares.find((s) => !s.paid);
  const nameOf = new Map(lines.map((l) => [l.id, l.name]));
  return (
    <section aria-labelledby="shares" className="flex flex-col gap-1">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 id="shares" className="text-2xl font-bold">
          {t("heading", { paid: shares.filter((s) => s.paid).length, count: shares.length })}
        </h2>
        {untouched && visit.canCheckout && (
          <ActionForm action={cancelSplit.bind(null, brand, location, visit.id)}>
            <SubmitButton variant="ghost">{t("cancel")}</SubmitButton>
          </ActionForm>
        )}
      </div>
      <ul className="divide-y rounded-xl border-2">
        {shares.map((s) => (
          <li key={s.id} className="flex flex-wrap items-center gap-3 py-2 pr-2 pl-3">
            <div className="mr-auto min-w-0">
              <p className="text-xl font-semibold">{t("share", { number: s.number })}</p>
              {s.items.length > 0 && (
                <p className="text-lg/6 break-words text-muted-foreground">
                  {s.items.map((i) => `${nameOf.get(i.itemId)} × ${i.quantity}`).join("、")}
                </p>
              )}
            </div>
            <span className="text-2xl font-bold tabular-nums">{format.number(s.total, twd)}</span>
            {s.paid ? (
              <Badge variant="secondary">{t("paid")}</Badge>
            ) : (
              visit.canCheckout && (
                <CheckoutDialog
                  where={t("shareOf", { where, number: s.number, count: shares.length })}
                  labelled
                  total={s.total}
                  customMethods={customMethods}
                  receipt={receipt}
                  triggerProps={{ size: "lg", variant: s === next ? "default" : "outline", className: "min-w-24 text-xl font-semibold" }}
                  action={checkoutShare.bind(null, brand, location, visit.id, s.id)}
                />
              )
            )}
          </li>
        ))}
      </ul>
    </section>
  );
}
