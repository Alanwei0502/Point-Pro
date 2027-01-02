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
  // 門市自訂的付款方式，例如街口支付。
  customMethods: components["schemas"]["CustomPaymentMethod"][];
  // 門市有印明細的出單機，可以選要不要印。
  receipt?: boolean;
  // 同一個畫面有好幾個結帳按鈕時，說明是哪一個。
  labelled?: boolean;
  action: ComponentProps<typeof ActionForm>["action"];
  triggerProps?: ComponentProps<typeof Button>;
};

// 店員當面收款：現金、刷卡或門市自訂的付款方式。
// 除了現金，都是店員用別的方式收款成功後才按確認，這裡只留下紀錄。
// 折到 0 元的不用收錢，仍然要結帳，帳單才查得到折了多少。
export function CheckoutDialog({ where, total, customMethods, receipt, labelled, action, triggerProps }: Props) {
  const t = useTranslations("Checkout");
  const name = useTranslations("PaymentMethod");
  const format = useFormatter();
  const methods = [
    { value: "cash", name: name("cash") },
    { value: "card", name: name("card") },
    ...customMethods.map((m) => ({ value: m.id, name: m.name })),
  ];
  const [method, setMethod] = useState("cash");
  const title = method === "cash" || method === "card" ? t(method) : t("checkout");
  // 收到的現金只用來算找零，不會存起來。
  const [received, setReceived] = useState("");
  const change = Number(received) - total;
  const showChange = useShowChange();
  const [backdating, setBackdating] = useState(false);

  return (
    <FormDialog
      trigger={t("checkout")}
      triggerProps={triggerProps}
      subject={labelled ? where : undefined}
      submitProps={{ size: "lg", className: "h-16 text-2xl font-semibold" }}
      title={total === 0 ? t("checkout") : title}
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
      <p className="text-5xl font-bold tabular-nums">{format.number(total, twd)}</p>
      <input type="hidden" name="total" value={total} />
      {total === 0 ? (
        <>
          <input type="hidden" name="method" value="cash" />
          <p className="text-lg">{t("free")}</p>
        </>
      ) : (
        <>
          <fieldset>
            <legend className="mb-1 text-lg font-medium">{t("method")}</legend>
            <div className="grid grid-cols-2 gap-2">
              {methods.map((m) => (
                <label
                  key={m.value}
                  className="flex min-h-14 min-w-0 items-center justify-center rounded-lg border px-2 text-center text-xl font-semibold break-words has-checked:border-primary has-checked:bg-primary has-checked:text-primary-foreground has-focus-visible:ring-3 has-focus-visible:ring-ring/50"
                >
                  <input
                    type="radio"
                    name="method"
                    value={m.value}
                    checked={method === m.value}
                    onChange={() => setMethod(m.value)}
                    className="sr-only"
                  />
                  {m.name}
                </label>
              ))}
            </div>
          </fieldset>
          {method !== "cash" ? (
            <p className="text-lg">{t(method === "card" ? "cardHint" : "otherHint", { total: format.number(total, twd) })}</p>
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
                    className="text-xl font-semibold tabular-nums aria-pressed:border-primary aria-pressed:bg-muted"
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
                <p className="text-4xl font-bold text-emerald-700 tabular-nums dark:text-emerald-400">{t("change", { change: format.number(change, twd) })}</p>
              )}
            </>
          )}
        </>
      )}
      <div className="flex flex-wrap gap-x-6">
        {receipt && (
          <label className="flex min-h-11 items-center gap-2 text-lg">
            <input type="checkbox" name="printReceipt" className="size-6 accent-primary" />
            {t("printReceipt")}
          </label>
        )}
        <label className="flex min-h-11 items-center gap-2 text-lg">
          <input
            type="checkbox"
            checked={backdating}
            onChange={(event) => setBackdating(event.target.checked)}
            className="size-6 accent-primary"
          />
          {t("backdate")}
        </label>
      </div>
      {backdating && (
        <Field name="receivedAt" label={t("receivedAt")} hint={t("receivedAtHint")} type="datetime-local" required />
      )}
    </FormDialog>
  );
}
