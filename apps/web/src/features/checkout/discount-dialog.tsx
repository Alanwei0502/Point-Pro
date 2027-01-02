import { useFormatter, useTranslations } from "next-intl";
import type { ComponentProps } from "react";

import type { ActionForm } from "@/components/forms/action-form";
import { FormDialog } from "@/components/forms/form-dialog";
import type { components } from "@/lib/api/schema";

import { discountValue } from "./discount-value";

type Props = {
  discounts: components["schemas"]["Discount"][];
  applied?: components["schemas"]["AppliedDiscount"];
  where: string; // 哪一桌或哪位外帶的客人
  action: ComponentProps<typeof ActionForm>["action"];
};

// 店員替客人選折扣。只能選店長設定好的，不能自己輸入金額。
export function DiscountDialog({ discounts, applied, where, action }: Props) {
  const t = useTranslations("Discount");
  const format = useFormatter();
  if (discounts.length === 0 && !applied) {
    return null;
  }
  const choices = [
    ...discounts.map((d) => ({ id: d.id, name: d.name, value: discountValue(format, d) })),
    // 送出空字串就是取消。
    ...(applied ? [{ id: "", name: t("none"), value: "" }] : []),
  ];
  return (
    <FormDialog
      trigger={applied ? t("change") : t("apply")}
      triggerProps={{ variant: "outline" }}
      subject={where}
      title={t("title")}
      submit={t("confirm")}
      submitProps={{ size: "lg", className: "h-16 text-2xl font-semibold" }}
      action={action}
    >
      <fieldset className="flex flex-col gap-2">
        <legend className="sr-only">{t("title")}</legend>
        {choices.map((c) => (
          <label
            key={c.id}
            className="flex min-h-14 items-center justify-between gap-3 rounded-lg border px-3 text-xl font-semibold has-checked:border-primary has-checked:bg-primary has-checked:text-primary-foreground has-focus-visible:ring-3 has-focus-visible:ring-ring/50"
          >
            <input type="radio" name="discountId" value={c.id} required className="sr-only" />
            <span className="min-w-0 break-words">{c.name}</span>
            <span className="tabular-nums">{c.value}</span>
          </label>
        ))}
      </fieldset>
    </FormDialog>
  );
}
