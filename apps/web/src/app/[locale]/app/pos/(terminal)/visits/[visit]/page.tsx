import { getFormatter, getTranslations } from "next-intl/server";
import Link from "next/link";

import { FormDialog } from "@/components/forms/form-dialog";
import { buttonVariants } from "@/components/ui/button";
import { OrderCard } from "@/features/orders/order-card";
import { load } from "@/lib/api/load";
import { apiVia } from "@/lib/auth/via";
import { clockFormat } from "@/lib/date";
import { twd } from "@/lib/money";
import { getTerminal } from "@/lib/pos";

import { createOrderLink, endVisit } from "../../actions";
import { QrDialog } from "./qr-dialog";

export default async function VisitPage({ params }: PageProps<"/[locale]/app/pos/visits/[visit]">) {
  const [{ brand, location }, { visit: id }] = await Promise.all([getTerminal(), params]);
  const api = await apiVia("operator");
  const [visit, t, format] = await Promise.all([
    load(
      api.GET("/brands/{brand}/locations/{location}/visits/{visit}", {
        params: { path: { brand: brand.slug, location: location.slug, visit: id } },
      }),
      "/pos",
    ),
    getTranslations(),
    getFormatter(),
  ]);
  const seatedAt = format.dateTime(new Date(visit.seatedAt), { ...clockFormat, timeZone: visit.timeZone });

  return (
    <div className="flex max-w-3xl flex-col gap-8">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <header>
          <h1 className="text-2xl font-semibold tracking-tight">{visit.tables.join("、")}</h1>
          <p className="text-muted-foreground">
            {[visit.guestName, t("Floor.people", { count: visit.partySize }), t("Floor.since", { at: seatedAt })]
              .filter(Boolean)
              .join(" · ")}
          </p>
        </header>
        {visit.leftAt ? (
          <p>{t("Visit.left")}</p>
        ) : (
          <div className="flex flex-wrap gap-2">
            <QrDialog action={createOrderLink.bind(null, brand.slug, location.slug, id)} />
            <Link href={`/pos/visits/${id}/order`} className={buttonVariants()}>
              {t("Visit.order")}
            </Link>
            <FormDialog
              trigger={t("Visit.end")}
              triggerProps={{ variant: "outline" }}
              title={t("Visit.end")}
              submit={t("Visit.end")}
              action={endVisit.bind(null, brand.slug, location.slug, id)}
            >
              <p className="text-sm">{t("Visit.endConfirm")}</p>
            </FormDialog>
          </div>
        )}
      </div>

      {visit.orders.length === 0 && <p className="text-muted-foreground">{t("Visit.noOrders")}</p>}
      {visit.orders.map((o) => (
        <OrderCard key={o.id} brand={brand.slug} location={location.slug} timeZone={visit.timeZone} order={o} />
      ))}
      {visit.orders.length > 0 && (
        <p className="text-right text-lg font-semibold">
          {t("GuestOrder.total", { total: format.number(visit.total, twd) })}
        </p>
      )}
    </div>
  );
}
