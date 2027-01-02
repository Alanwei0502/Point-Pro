import { getFormatter, getTranslations } from "next-intl/server";

import { ButtonLink } from "@/components/button-link";
import { FormDialog } from "@/components/forms/form-dialog";
import { ApprovalFields } from "@/features/checkout/approval-fields";
import { dateIn, stampFormat } from "@/lib/date";
import { twd } from "@/lib/money";
import { titled } from "@/lib/page-title";
import { getTerminal, getUnconfirmed } from "@/lib/pos";

import { resolveRecord } from "./actions";

export const generateMetadata = titled("Unconfirmed.title");

// 補傳時對不上的離線紀錄：寫出哪裡不對、該怎麼處理，主管確認後才移除。
export default async function UnconfirmedPage() {
  const [{ brand, location }, { records, timeZone }, t, format] = await Promise.all([
    getTerminal(),
    getUnconfirmed(),
    getTranslations(),
    getFormatter(),
  ]);
  const today = dateIn(new Date().toISOString(), timeZone);
  const money = (amount = 0) => format.number(amount, twd);

  return (
    <div className="flex flex-col gap-2">
      <div>
        <h1 className="text-2xl font-bold">{t("Unconfirmed.title")}</h1>
        <p className="text-lg/6 text-muted-foreground">{t("Unconfirmed.hint")}</p>
      </div>
      {records.length === 0 && <p className="py-8 text-center text-2xl text-muted-foreground">{t("Unconfirmed.empty")}</p>}
      {records.length > 0 && (
        <ul className="divide-y rounded-lg border">
          {records.map((r) => {
            const where =
              r.orderNumber === undefined
                ? r.tables.join("、") || t("Offline.noTable")
                : `#${r.orderNumber} ${t("Orders.takeout", { name: r.customerName ?? "" })}`;
            // 哪一種紀錄對不上什麼，只有這幾種組合（internal/offline/record.go）。
            const reason = `${r.kind}_${r.issue}` as "pay_already_paid";
            return (
              <li key={r.id} className="flex flex-wrap items-center gap-2 py-1.5 pr-1.5 pl-3">
                <div className="min-w-0 flex-1 basis-72">
                  <p className="text-xl font-semibold">{where}</p>
                  <p className="text-lg/6">{t(`Unconfirmed.reason.${reason}`, { total: money(r.total), due: money(r.due) })}</p>
                  <p className="text-base/5 text-muted-foreground">
                    {format.dateTime(new Date(r.at), stampFormat(r.at, today, timeZone))} · {r.operator}
                  </p>
                </div>
                {r.seated && (
                  <ButtonLink href={`/pos/visits/${r.visitId}`} variant="outline" size="lg" className="text-xl font-semibold">
                    {t("Unconfirmed.open")}
                  </ButtonLink>
                )}
                <FormDialog
                  trigger={t("Unconfirmed.resolve")}
                  triggerProps={{ size: "lg", className: "text-xl font-semibold" }}
                  title={t("Unconfirmed.resolve")}
                  subject={where}
                  submit={t("Unconfirmed.resolve")}
                  action={resolveRecord.bind(null, brand.slug, location.slug, r.id)}
                >
                  <p className="text-lg">{t("Unconfirmed.resolveConfirm")}</p>
                  <ApprovalFields />
                </FormDialog>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
