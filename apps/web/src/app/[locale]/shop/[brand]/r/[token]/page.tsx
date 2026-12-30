import { getFormatter, getTranslations } from "next-intl/server";

import { FormDialog } from "@/components/forms/form-dialog";
import { Badge } from "@/components/ui/badge";
import { guestApi } from "@/lib/api/guest";
import { load } from "@/lib/api/load";
import { titled } from "@/lib/page-title";

import { cancelMyReservation } from "./actions";

// 網址本身就是憑證：不讓搜尋引擎收錄，也不把網址帶給外部網站。
export const generateMetadata = titled("Shop.book", { robots: { index: false }, referrer: "no-referrer" });

export default async function MyReservationPage({ params }: PageProps<"/[locale]/shop/[brand]/r/[token]">) {
  const { token } = await params;
  const api = await guestApi();
  const [r, t, format] = await Promise.all([
    load(api.POST("/reservations/lookup", { body: { token } })),
    getTranslations(),
    getFormatter(),
  ]);
  const when = format.dateTime(new Date(r.startsAt), {
    timeZone: r.timeZone,
    year: "numeric",
    month: "long",
    day: "numeric",
    weekday: "short",
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
  });

  return (
    <main className="mx-auto flex w-full max-w-lg flex-1 flex-col gap-8 px-4 py-10">
      <header className="flex flex-col gap-2">
        <Badge variant={r.status === "confirmed" ? "default" : "secondary"}>
          {t(`ReservationStatus.${r.status}`)}
        </Badge>
        <h1 className="text-3xl font-semibold tracking-tight">
          {r.brandName} {r.locationName}
        </h1>
      </header>
      <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2">
        <dt className="text-muted-foreground">{t("Booking.time")}</dt>
        <dd>{when}</dd>
        <dt className="text-muted-foreground">{t("Booking.partySize")}</dt>
        <dd>{t("Booking.people", { count: r.partySize })}</dd>
        <dt className="text-muted-foreground">{t("Booking.name")}</dt>
        <dd>{r.name}</dd>
      </dl>
      {r.cancellable && (
        <div className="flex flex-col items-start gap-3">
          <p className="text-sm text-muted-foreground">{t("Booking.saved")}</p>
          <FormDialog
            trigger={t("Booking.cancel")}
            triggerProps={{ variant: "outline" }}
            title={t("Booking.cancel")}
            submit={t("Booking.cancel")}
            submitProps={{ variant: "destructive" }}
            action={cancelMyReservation.bind(null, token)}
          >
            <p className="text-sm">{t("Booking.cancelConfirm")}</p>
          </FormDialog>
        </div>
      )}
    </main>
  );
}
