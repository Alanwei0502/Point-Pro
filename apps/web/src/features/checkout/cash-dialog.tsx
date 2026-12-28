"use client";

import { useFormatter, useTranslations } from "next-intl";
import { type ComponentProps, useState } from "react";

import type { ActionForm } from "@/components/forms/action-form";
import { Field } from "@/components/forms/field";
import { FormDialog } from "@/components/forms/form-dialog";
import type { Button } from "@/components/ui/button";
import { twd } from "@/lib/money";

type Props = {
  total: number;
  action: ComponentProps<typeof ActionForm>["action"];
  triggerProps?: ComponentProps<typeof Button>;
};

// 現金結帳。收到的金額只用來算找零，不會存起來。
export function CashDialog({ total, action, triggerProps }: Props) {
  const t = useTranslations("Checkout");
  const format = useFormatter();
  const [received, setReceived] = useState("");
  const change = Number(received) - total;

  return (
    <FormDialog
      trigger={t("checkout")}
      triggerProps={triggerProps}
      title={t("cash")}
      submit={t("confirm", { total: format.number(total, twd) })}
      action={action}
    >
      <p className="text-3xl font-semibold tabular-nums">{format.number(total, twd)}</p>
      <input type="hidden" name="total" value={total} />
      <Field
        name="received"
        label={t("received")}
        hint={t("receivedHint")}
        type="number"
        inputMode="numeric"
        min={total}
        value={received}
        onChange={(event) => setReceived(event.target.value)}
      />
      {received !== "" && change >= 0 && (
        <p className="text-lg">{t("change", { change: format.number(change, twd) })}</p>
      )}
    </FormDialog>
  );
}
