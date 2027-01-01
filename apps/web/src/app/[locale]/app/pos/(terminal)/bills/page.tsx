import { getFormatter, getTranslations } from "next-intl/server";

import { ButtonLink } from "@/components/button-link";
import { DateNav } from "@/components/date-nav";
import { FormDialog } from "@/components/forms/form-dialog";
import { Link } from "@/components/link";
import { Badge } from "@/components/ui/badge";
import { voidBill } from "@/features/checkout/actions";
import { ApprovalFields } from "@/features/checkout/approval-fields";
import { load } from "@/lib/api/load";
import { apiVia } from "@/lib/auth/via";
import { calendarDate, dayFormat, parseDate, stampFormat } from "@/lib/date";
import { twd } from "@/lib/money";
import { titled } from "@/lib/page-title";
import { getTerminal } from "@/lib/pos";

export const generateMetadata = titled("Bills.title");

// 一天的帳單與實收金額，打烊時用來對帳：現金對錢櫃，信用卡對刷卡機的結帳單。
export default async function BillsPage({ searchParams }: PageProps<"/[locale]/app/pos/bills">) {
  const [{ brand, location }, { date }] = await Promise.all([getTerminal(), searchParams]);
  const api = await apiVia("operator");
  const [day, t, format] = await Promise.all([
    load(
      api.GET("/brands/{brand}/locations/{location}/bills", {
        params: { path: { brand: brand.slug, location: location.slug }, query: { date: parseDate(date) } },
      }),
      "/pos",
    ),
    getTranslations(),
    getFormatter(),
  ]);

  const stamp = (at: string) => format.dateTime(new Date(at), stampFormat(at, day.date, day.timeZone));

  // 順序固定，每天對帳時看同一個位置。
  const subtotals = (["cash", "card", "line_pay"] as const)
    .map((method) => ({
      method,
      total: day.bills.reduce((sum, b) => (b.method === method && !b.voidedAt ? sum + b.total : sum), 0),
    }))
    .filter((s) => s.total > 0);

  return (
    <div className="mx-auto flex w-full max-w-4xl flex-col gap-6">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-semibold tracking-tight">{t("Bills.title")}</h1>
        <ButtonLink href="/pos/cash" variant="outline">
          {t("Cash.title")}
        </ButtonLink>
      </div>
      <DateNav href="/pos/bills" date={day.date} />
      <div className="flex items-baseline justify-between">
        <h2 className="text-lg font-semibold">{format.dateTime(calendarDate(day.date), dayFormat)}</h2>
        <div className="text-right">
          <p className="text-lg font-semibold">{t("Bills.total", { total: format.number(day.total, twd) })}</p>
          {subtotals.length > 0 && (
            <p className="text-sm text-muted-foreground">
              {subtotals.map((s) => `${t(`PaymentMethod.${s.method}`)} ${format.number(s.total, twd)}`).join(" · ")}
            </p>
          )}
        </div>
      </div>
      {day.bills.length === 0 && <p className="text-muted-foreground">{t("Bills.empty")}</p>}
      {day.bills.length > 0 && (
        <ul className="divide-y rounded-lg border">
          {day.bills.map((b) => {
            // 滿 12 個月的稱呼會清成空字串，仍然是外帶。
            const subject = b.customerName !== undefined
              ? `#${b.orderNumber} ${t("Orders.takeout", { name: b.customerName })}`
              : b.tables.join("、");
            return (
              <li key={b.id} className="flex flex-wrap items-center gap-3 p-4">
                <div className="mr-auto">
                  <p className="font-medium">
                    {b.visitId ? (
                      <Link href={`/pos/visits/${b.visitId}`} className="underline underline-offset-4">
                        {subject}
                      </Link>
                    ) : (
                      subject
                    )}
                  </p>
                  <p className="text-sm text-muted-foreground">
                    {[
                      stamp(b.receivedAt ?? b.paidAt),
                      b.receivedAt && t("Bills.backdated", { time: stamp(b.paidAt) }),
                      t(`PaymentMethod.${b.method}`),
                      b.cashier,
                      b.discount && `${b.discount.name} ${format.number(-b.discount.amount, twd)}`,
                      b.serviceCharge > 0 && t("Bills.serviceCharge", { amount: format.number(b.serviceCharge, twd) }),
                    ]
                      .filter(Boolean)
                      .join(" · ")}
                  </p>
                </div>
                <span className={b.voidedAt ? "text-muted-foreground line-through" : "font-medium"}>
                  {format.number(b.total, twd)}
                </span>
                {b.voidedAt ? (
                  <Badge variant="secondary">{t(b.refunding ? "Bills.refunding" : "Bills.voided")}</Badge>
                ) : (
                  <FormDialog
                    trigger={t("Bills.void")}
                    triggerProps={{ variant: "ghost", size: "sm" }}
                    title={t("Bills.void")}
                    submit={t("Bills.void")}
                    submitProps={{ variant: "destructive" }}
                    subject={subject}
                    action={voidBill.bind(null, brand.slug, location.slug, b.id)}
                  >
                    <p className="text-sm">
                      {t("Bills.voidConfirm", { subject, total: format.number(b.total, twd) })}{" "}
                      {t(`Bills.refund.${b.method}`)}
                    </p>
                    <ApprovalFields />
                  </FormDialog>
                )}
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
