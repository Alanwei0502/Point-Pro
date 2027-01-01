"use client";

import { useFormatter, useTranslations } from "next-intl";
import { type ComponentProps, useState } from "react";

import type { ActionForm } from "@/components/forms/action-form";
import { Field } from "@/components/forms/field";
import { FormDialog } from "@/components/forms/form-dialog";
import { Button } from "@/components/ui/button";
import type { components } from "@/lib/api/schema";
import { cashSuggestions } from "@/lib/cash";
import { twd } from "@/lib/money";

import { useShowChange } from "./change-notice";

type Props = {
  where: string; // 哪一桌或哪位外帶的客人
  total: number;
  action: ComponentProps<typeof ActionForm>["action"];
  triggerProps?: ComponentProps<typeof Button>;
};

const methods: components["schemas"]["CheckoutInput"]["method"][] = ["cash", "card"];

// 店員當面收款：現金或刷卡。
// 刷卡機沒有連線，店員在刷卡機上收款成功後才按確認，這裡只留下紀錄。
// 折到 0 元的不用收錢，仍然要結帳，帳單才查得到折了多少。
export function CheckoutDialog({ where, total, action, triggerProps }: Props) {
  const t = useTranslations("Checkout");
  const name = useTranslations("PaymentMethod");
  const format = useFormatter();
  const [method, setMethod] = useState(methods[0]);
  // 收到的現金只用來算找零，不會存起來。
  const [received, setReceived] = useState("");
  const change = Number(received) - total;
  const showChange = useShowChange();
  const [backdating, setBackdating] = useState(false);

  return (
    <FormDialog
      trigger={t("checkout")}
      triggerProps={triggerProps}
      submitProps={{ size: "lg", className: "text-base" }}
      title={total === 0 ? t("checkout") : t(method)}
      submit={total === 0 ? t("confirmFree") : t("confirm", { total: format.number(total, twd) })}
      action={async (previous, form) => {
        const result = await action(previous, form);
        // 不能等表單的 onSuccess：頁面更新後這個對話框就不在了。
        if (!result.error && method === "cash" && change > 0) {
          showChange({ where, received: Number(received), change });
        }
        return result;
      }}
    >
      <p className="text-3xl font-semibold tabular-nums">{format.number(total, twd)}</p>
      <input type="hidden" name="total" value={total} />
      {total === 0 ? (
        <>
          <input type="hidden" name="method" value="cash" />
          <p className="text-sm">{t("free")}</p>
        </>
      ) : (
        <>
          <fieldset>
            <legend className="mb-1.5 text-sm font-medium">{t("method")}</legend>
            <div className="grid grid-cols-2 gap-2">
              {methods.map((m) => (
                <label
                  key={m}
                  className="flex min-h-11 items-center justify-center rounded-lg border text-sm has-checked:border-primary has-checked:bg-primary has-checked:text-primary-foreground has-focus-visible:ring-3 has-focus-visible:ring-ring/50"
                >
                  <input
                    type="radio"
                    name="method"
                    value={m}
                    checked={method === m}
                    onChange={() => setMethod(m)}
                    className="sr-only"
                  />
                  {name(m)}
                </label>
              ))}
            </div>
          </fieldset>
          {method === "card" ? (
            <p className="text-sm">{t("cardHint", { total: format.number(total, twd) })}</p>
          ) : (
            <>
              <div className="grid grid-cols-2 gap-2">
                {cashSuggestions(total).map((amount) => (
                  <Button
                    key={amount}
                    type="button"
                    variant="outline"
                    size="lg"
                    aria-pressed={Number(received) === amount}
                    className="text-base tabular-nums aria-pressed:border-primary aria-pressed:bg-muted"
                    onClick={() => setReceived(String(amount))}
                  >
                    {format.number(amount, twd)}
                  </Button>
                ))}
              </div>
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
                <p className="text-2xl font-semibold tabular-nums">{t("change", { change: format.number(change, twd) })}</p>
              )}
            </>
          )}
        </>
      )}
      <label className="flex min-h-11 items-center gap-2 text-sm">
        <input
          type="checkbox"
          checked={backdating}
          onChange={(event) => setBackdating(event.target.checked)}
          className="size-5 accent-primary"
        />
        {t("backdate")}
      </label>
      {backdating && (
        <Field name="receivedAt" label={t("receivedAt")} hint={t("receivedAtHint")} type="datetime-local" required />
      )}
    </FormDialog>
  );
}
