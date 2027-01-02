import { cn } from "cn";
import { getFormatter, getTranslations } from "next-intl/server";

import { ButtonLink } from "@/components/button-link";
import { DateNav } from "@/components/date-nav";
import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { FormDialog } from "@/components/forms/form-dialog";
import { Link } from "@/components/link";
import { Badge } from "@/components/ui/badge";
import { printReceipt, voidBill } from "@/features/checkout/actions";
import { DrawerButton } from "@/features/cash/drawer-button";
import { ApprovalFields } from "@/features/checkout/approval-fields";
import { load } from "@/lib/api/load";
import { apiVia } from "@/lib/auth/via";
import { methodSubtotals } from "@/lib/bills";
import { calendarDate, dayFormat, parseDate, stampFormat } from "@/lib/date";
import { twd } from "@/lib/money";
import { titled } from "@/lib/page-title";
import { getTerminal } from "@/lib/pos";

export const generateMetadata = titled("Bills.title");

// 一天的帳單與實收金額，打烊時用來對帳：現金對錢櫃，信用卡對刷卡機的結帳單。
export default async function BillsPage({ searchParams }: PageProps<"/[locale]/app/pos/bills">) {
  const [{ brand, location, receiptPrinting }, { date }] = await Promise.all([getTerminal(), searchParams]);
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

  const subtotals = methodSubtotals(day.bills);

  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center gap-2">
        <h1 className="mr-2 text-2xl font-bold">{t("Bills.title")}</h1>
        <DateNav href="/pos/bills" date={day.date} />
        <div className="ml-auto flex items-start gap-2">
          {receiptPrinting && <DrawerButton brand={brand.slug} location={location.slug} />}
          <ButtonLink href="/pos/cash" variant="outline">
            {t("Cash.title")}
          </ButtonLink>
        </div>
      </div>
      {/* 打烊對帳就是看這幾個數字。 */}
      <div className="flex flex-wrap items-baseline gap-x-6 rounded-xl bg-muted px-3 py-2">
        <h2 className="text-xl font-semibold">{format.dateTime(calendarDate(day.date), dayFormat)}</h2>
        {subtotals.length > 0 && (
          <p className="text-xl tabular-nums">
            {subtotals.map((s) => `${s.methodName ?? t(`PaymentMethod.${s.method}`)} ${format.number(s.total, twd)}`).join(" · ")}
          </p>
        )}
        <p className="ml-auto text-3xl font-bold tabular-nums">{t("Bills.total", { total: format.number(day.total, twd) })}</p>
      </div>
      {day.bills.length === 0 && <p className="py-8 text-center text-2xl text-muted-foreground">{t("Bills.empty")}</p>}
      {day.bills.length > 0 && (
        <ul className="grid gap-1.5 lg:grid-cols-2">
          {day.bills.map((b) => {
            // 滿 12 個月的稱呼會清成空字串，仍然是外帶。
            const tables = b.tables.join("、");
            const subject = b.customerName !== undefined
              ? `#${b.orderNumber} ${t("Orders.takeout", { name: b.customerName })}`
              : b.share
                ? t("Split.shareOf", { where: tables, number: b.share.number, count: b.share.parts })
                : tables;
            return (
              <li key={b.id} className="flex items-center gap-x-1 rounded-lg border max-sm:flex-wrap py-1 pr-1 pl-3">
                <div className="min-w-0 flex-1">
                  <p className="text-xl font-semibold">
                    {b.visitId ? (
                      <Link href={`/pos/visits/${b.visitId}`} className="underline underline-offset-4">
                        {subject}
                      </Link>
                    ) : (
                      subject
                    )}
                  </p>
                  <p className="text-base/5 text-muted-foreground">
                    {[
                      stamp(b.receivedAt ?? b.paidAt),
                      b.receivedAt && t(b.offline ? "Bills.uploaded" : "Bills.backdated", { time: stamp(b.paidAt) }),
                      b.methodName ?? t(`PaymentMethod.${b.method}`),
                      b.cashier,
                      b.offline && t("Bills.offline"),
                      b.discount && `${b.discount.name} ${format.number(-b.discount.amount, twd)}`,
                      b.serviceCharge > 0 && t("Bills.serviceCharge", { amount: format.number(b.serviceCharge, twd) }),
                    ]
                      .filter(Boolean)
                      .join(" · ")}
                  </p>
                </div>
                <span className={cn("px-1 text-2xl font-bold tabular-nums", b.voidedAt && "font-normal text-muted-foreground line-through")}>
                  {format.number(b.total, twd)}
                </span>
                <div className="ml-auto flex items-center">
                  {receiptPrinting && !b.voidedAt && (
                    <ActionForm action={printReceipt.bind(null, brand.slug, location.slug, b.id)} successMessage={t("Bills.receiptSent")}>
                      <SubmitButton variant="ghost" size="sm" aria-label={t("Bills.receiptOf", { subject })}>
                        {t("Bills.receipt")}
                      </SubmitButton>
                    </ActionForm>
                  )}
                  {b.voidedAt ? (
                    <Badge variant="secondary" className="mr-2">{t(b.refunding ? "Bills.refunding" : "Bills.voided")}</Badge>
                  ) : (
                    <FormDialog
                      trigger={t("Bills.void")}
                      triggerProps={{ variant: "ghost", size: "sm" }}
                      title={t("Bills.void")}
                      submit={t("Bills.void")}
                      submitProps={{ size: "lg", variant: "destructive" }}
                      subject={subject}
                      action={voidBill.bind(null, brand.slug, location.slug, b.id)}
                    >
                      <p className="text-lg">
                        {t("Bills.voidConfirm", { subject, total: format.number(b.total, twd) })}{" "}
                        {t(`Bills.refund.${b.method}`, { method: b.methodName ?? "" })}
                      </p>
                      <ApprovalFields />
                    </FormDialog>
                  )}
                </div>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
