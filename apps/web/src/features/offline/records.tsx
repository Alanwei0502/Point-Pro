import { useFormatter, useTranslations } from "next-intl";

import { FormDialog } from "@/components/forms/form-dialog";
import { Alert, AlertDescription } from "@/components/ui/alert";
import type { ActionState } from "@/lib/action-state";
import { twd } from "@/lib/money";
import type { OfflineStore, SavedRecord, Snapshot } from "@/lib/offline/store";
import { details } from "@/lib/order-item";

// 傳不上去的紀錄，寫出完整的內容，才能照著補登。正常的會自己上傳，不用列出來。
export function Records({ store, snapshot }: { store: OfflineStore; snapshot?: Snapshot }) {
  const t = useTranslations("Offline");
  const halt = snapshot?.halt;
  const records = snapshot?.records.filter((r) => r.status === "refused" || (halt && r.status === "waiting")) ?? [];
  if (records.length === 0) {
    return null;
  }
  return (
    <section className="flex w-full flex-col gap-2">
      <Alert variant="destructive">
        <AlertDescription>{halt ? t(`halt.${halt}`) : t("refused")}</AlertDescription>
      </Alert>
      <ul className="divide-y rounded-lg border">
        {records.map((record) => (
          <li key={record.seq} className="flex flex-wrap items-center gap-2 py-1.5 pr-1.5 pl-3">
            <p className="mr-auto min-w-0 text-lg/6 break-words">
              <RecordText record={record} />
            </p>
            <FormDialog
              trigger={t("handled")}
              triggerProps={{ variant: "outline" }}
              title={t("handled")}
              submit={t("handled")}
              action={async (): Promise<ActionState> => {
                await store.remove(record.seq);
                return { succeededAt: Date.now() };
              }}
            >
              <p className="text-lg">{t("handledConfirm")}</p>
            </FormDialog>
          </li>
        ))}
      </ul>
    </section>
  );
}

function RecordText({ record }: { record: SavedRecord }) {
  const t = useTranslations("Offline");
  const format = useFormatter();
  const { at, operator, where, seat, order, cancel, pay } = record;
  const lines = (order?.lines ?? []).map((l) => {
    const extra = [...details(l), l.note].filter(Boolean).join("、");
    return `${l.name}${extra && `（${extra}）`} × ${l.quantity}`;
  });
  const what = seat
    ? t("did.seat", { count: seat.partySize })
    : order
      ? t("did.order", { items: lines.join("、") })
      : cancel
        ? t("did.cancel", { count: cancel.quantity })
        : pay
          ? t("did.pay", { total: format.number(pay.total, twd) })
          : t("did.close");
  const time = format.dateTime(new Date(at), { month: "numeric", day: "numeric", hour: "2-digit", minute: "2-digit", hourCycle: "h23" });
  return [time, where, what, operator].join(" · ");
}
