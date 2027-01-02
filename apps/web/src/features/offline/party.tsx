import { useFormatter, useTranslations } from "next-intl";
import { useState } from "react";

import { Field } from "@/components/forms/field";
import { FormDialog } from "@/components/forms/form-dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { useShowChange } from "@/features/checkout/change-notice";
import { Charges } from "@/features/checkout/charges";
import { cashSuggestions } from "@/lib/cash";
import { twd } from "@/lib/money";
import { canClose, type Item, type Party } from "@/lib/offline/board";
import type { Record } from "@/lib/offline/record";
import { details } from "@/lib/order-item";

type Props = { party: Party; name: string; record: Record; onOrder: () => void; onClosed: () => void };

// 一桌或一張外帶：點了什麼、要收多少，以及現在能做的事。
export function PartyView({ party, name, record, onOrder, onClosed }: Props) {
  const t = useTranslations("Offline");
  const format = useFormatter();
  const subject = party.takeout ? { orderId: party.id } : { visitId: party.id };
  const open = !party.paid && !party.split;
  return (
    <section className="flex max-w-3xl flex-col gap-2">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
        <h2 className="text-3xl font-bold">{name}</h2>
        {party.partySize !== undefined && <p className="text-lg text-muted-foreground">{t("guests", { count: party.partySize })}</p>}
        <div className="ml-auto flex flex-wrap gap-2">
          {open && !party.takeout && (
            <Button size="lg" variant="outline" className="text-2xl font-semibold" onClick={onOrder}>
              {t("order")}
            </Button>
          )}
          {open && party.charges.subtotal > 0 && <CashDialog party={party} name={name} record={record} />}
          {canClose(party) && (
            <FormDialog
              trigger={t(party.takeout ? "pickedUp" : "leave")}
              triggerProps={{ size: "lg", variant: party.paid ? "default" : "outline", className: "text-2xl font-semibold" }}
              title={t(party.takeout ? "pickedUp" : "leave")}
              submit={t(party.takeout ? "pickedUp" : "leave")}
              action={async () => {
                const result = await record({ close: subject }, name);
                if (!result.error) {
                  onClosed();
                }
                return result;
              }}
            >
              <p className="text-lg">{t(party.takeout ? "pickedUpConfirm" : "leaveConfirm", { name })}</p>
            </FormDialog>
          )}
        </div>
      </div>
      {party.split && !party.paid && <p className="text-lg font-semibold">{t("splitHint")}</p>}
      {party.items.length === 0 && <p className="text-xl text-muted-foreground">{t("noItems")}</p>}
      <ul className="divide-y">
        {party.items.map((item) => (
          <li key={item.id} className="flex min-h-13 flex-wrap items-center gap-2 py-1">
            <ItemText item={item} />
            <span className="text-lg tabular-nums">{format.number(item.unitPrice * (item.quantity - item.cancelledQuantity), twd)}</span>
            {open && item.offline && item.quantity > item.cancelledQuantity && (
              <FormDialog
                trigger={t("cancel")}
                triggerProps={{ variant: "outline" }}
                subject={item.name}
                title={t("cancelTitle", { name: item.name })}
                submit={t("cancel")}
                action={(_, form) => record({ cancel: { lineId: item.id, quantity: Number(form.get("quantity")) } }, name)}
              >
                <Field
                  name="quantity"
                  label={t("cancelQuantity")}
                  type="number"
                  inputMode="numeric"
                  min={1}
                  max={item.quantity - item.cancelledQuantity}
                  defaultValue={item.quantity - item.cancelledQuantity}
                  required
                />
              </FormDialog>
            )}
          </li>
        ))}
      </ul>
      <Charges charges={party.charges} large>{party.paid && <Badge variant="secondary">{t("paid")}</Badge>}</Charges>
    </section>
  );
}

// 斷網前點的寫出當時上了幾份，離線點的廚房沒有回報，只標示是離線時點的。
function ItemText({ item }: { item: Item }) {
  const t = useTranslations("Offline");
  const orders = useTranslations("Orders");
  const ordered = item.quantity - item.cancelledQuantity;
  return (
    <>
      <div className="mr-auto min-w-0">
        <p className={ordered === 0 ? "text-xl/7 text-muted-foreground line-through" : "text-xl/7 font-semibold"}>
          {item.name} × {ordered || item.quantity}
        </p>
        <p className="text-lg/6 text-muted-foreground">{[...details(item), item.note].filter(Boolean).join("、")}</p>
      </div>
      {item.cancelledQuantity > 0 && <Badge variant="destructive">{orders("cancelled", { count: item.cancelledQuantity })}</Badge>}
      {ordered > 0 && (
        <Badge variant="secondary">
          {item.offline ? t("offlineItem") : orders("served", { served: item.servedQuantity, ordered })}
        </Badge>
      )}
    </>
  );
}

function CashDialog({ party, name, record }: Pick<Props, "party" | "name" | "record">) {
  const t = useTranslations("Checkout");
  const offline = useTranslations("Offline");
  const format = useFormatter();
  const showChange = useShowChange();
  const [received, setReceived] = useState("");
  const { total, serviceCharge, discount } = party.charges;
  const change = Number(received) - total;
  return (
    <FormDialog
      trigger={offline("takeCash")}
      triggerProps={{ size: "lg", className: "px-6 text-2xl font-semibold" }}
      title={offline("takeCash")}
      submit={total === 0 ? t("confirmFree") : t("confirm", { total: format.number(total, twd) })}
      submitProps={{ size: "lg", className: "h-16 text-2xl font-semibold" }}
      action={async () => {
        const subject = party.takeout ? { orderId: party.id } : { visitId: party.id };
        const result = await record({ pay: { ...subject, total, serviceCharge, discount } }, name);
        if (!result.error && change > 0) {
          showChange({ where: name, received: Number(received), change });
        }
        return result;
      }}
    >
      <p className="text-5xl font-bold tabular-nums">{format.number(total, twd)}</p>
      {total === 0 ? (
        <p className="text-lg">{t("free")}</p>
      ) : (
        <>
          <p className="text-lg/6">{offline("cashHint")}</p>
          <div className="grid grid-cols-2 gap-2">
            {cashSuggestions(total).map((amount) => (
              <Button
                key={amount}
                type="button"
                variant="outline"
                size="lg"
                aria-pressed={Number(received) === amount}
                className="text-2xl font-semibold tabular-nums aria-pressed:border-primary aria-pressed:bg-muted"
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
    </FormDialog>
  );
}
