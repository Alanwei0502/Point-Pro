import { getFormatter, getTranslations } from "next-intl/server";
import Link from "next/link";

import { Field, nameInput } from "@/components/forms/field";
import { FormDialog } from "@/components/forms/form-dialog";
import { Badge } from "@/components/ui/badge";
import { Button, buttonVariants } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { Textarea } from "@/components/ui/textarea";
import { load } from "@/lib/api/load";
import { apiVia, loginPath, type Via } from "@/lib/auth/via";
import { addDays, calendarDate, clockFormat, dayFormat, parseDate } from "@/lib/date";

import { cancelReservation, createReservation, markNoShow } from "./actions";

type Props = {
  via: Via;
  brand: string;
  location: string;
  // 網址上的日期，還沒檢查過。
  date: string | string[] | undefined;
  // 這個畫面的網址，切換日期時使用。
  href: string;
};

export async function ReservationsView({ via, brand, location, date, href }: Props) {
  const api = await apiVia(via);
  const [day, t, format] = await Promise.all([
    load(
      api.GET("/brands/{brand}/locations/{location}/reservations", {
        params: { path: { brand, location }, query: { date: parseDate(date) } },
      }),
      loginPath(via),
    ),
    getTranslations(),
    getFormatter(),
  ]);
  const clock = (iso: string) => format.dateTime(new Date(iso), { ...clockFormat, timeZone: day.timeZone });

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-2xl font-semibold tracking-tight">{t("Reservations.title")}</h1>
        {day.slots.length > 0 && (
          <FormDialog
            trigger={t("Reservations.add")}
            title={t("Reservations.add")}
            submit={t("Reservations.add")}
            action={createReservation.bind(null, via, brand, location)}
          >
            <p className="text-sm text-muted-foreground">{format.dateTime(calendarDate(day.date), dayFormat)}</p>
            <Field name="startsAt" label={t("Booking.time")}>
              <NativeSelect id="startsAt" name="startsAt">
                {day.slots.map((s) => (
                  <NativeSelectOption key={s} value={s}>
                    {clock(s)}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            </Field>
            <Field name="partySize" label={t("Booking.partySize")} type="number" min={1} max={50} defaultValue={2} required />
            <Field name="name" label={t("Booking.name")} {...nameInput} />
            <Field name="phone" label={t("Booking.phone")} type="tel" pattern="[0-9+\(\) \-]{6,20}" required />
            <Field name="email" label={t("Reservations.email")} hint={t("Reservations.emailHint")} type="email" maxLength={254} />
            <Field name="note" label={t("Booking.note")}>
              <Textarea id="note" name="note" maxLength={300} />
            </Field>
          </FormDialog>
        )}
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <Link href={`${href}?date=${addDays(day.date, -1)}`} className={buttonVariants({ variant: "outline" })}>
          {t("Reservations.previous")}
        </Link>
        <Link href={`${href}?date=${addDays(day.date, 1)}`} className={buttonVariants({ variant: "outline" })}>
          {t("Reservations.next")}
        </Link>
        <form className="flex gap-2">
          {/* key 讓換日期之後，輸入框跟著顯示新的日期。 */}
          <Input key={day.date} type="date" name="date" aria-label={t("Booking.date")} defaultValue={day.date} required />
          <Button type="submit" variant="outline">
            {t("Reservations.go")}
          </Button>
        </form>
      </div>

      <h2 className="text-lg font-semibold">{format.dateTime(calendarDate(day.date), dayFormat)}</h2>
      {day.slots.length === 0 && <p className="text-muted-foreground">{t("Reservations.closed")}</p>}
      {day.slots.length > 0 && day.reservations.length === 0 && (
        <p className="text-muted-foreground">{t("Reservations.empty")}</p>
      )}
      {day.reservations.length > 0 && (
        <ul className="divide-y rounded-lg border">
          {day.reservations.map((r) => (
            <li key={r.id} className="flex flex-wrap items-center gap-x-4 gap-y-2 p-4">
              <span className="font-mono text-lg">{clock(r.startsAt)}</span>
              <div className="mr-auto min-w-0">
                <p className="font-medium">
                  {t("Reservations.guest", { name: r.name, count: r.partySize })}{" "}
                  <Badge variant={r.status === "confirmed" ? "default" : "secondary"}>
                    {t(`ReservationStatus.${r.status}`)}
                  </Badge>
                </p>
                <p className="text-sm text-muted-foreground">
                  {[r.phone, r.email, r.tables.join("、")].filter(Boolean).join(" · ")}
                </p>
                {r.note && <p className="text-sm whitespace-pre-line">{r.note}</p>}
              </div>
              {r.status === "confirmed" && (
                <div className="flex gap-1">
                  {via === "operator" && (
                    <Link
                      href={`/pos/seat?reservation=${r.id}&party=${r.partySize}`}
                      className={buttonVariants({ size: "sm" })}
                    >
                      {t("Floor.seat")}
                    </Link>
                  )}
                  <FormDialog
                    trigger={t("Reservations.noShow")}
                    triggerProps={{ variant: "ghost", size: "sm" }}
                    title={t("Reservations.noShow")}
                    submit={t("Reservations.noShow")}
                    action={markNoShow.bind(null, via, brand, location, r.id)}
                  >
                    <p className="text-sm">{t("Reservations.noShowConfirm", { name: r.name })}</p>
                  </FormDialog>
                  <FormDialog
                    trigger={t("Booking.cancel")}
                    triggerProps={{ variant: "ghost", size: "sm" }}
                    title={t("Booking.cancel")}
                    submit={t("Booking.cancel")}
                    submitProps={{ variant: "destructive" }}
                    action={cancelReservation.bind(null, via, brand, location, r.id)}
                  >
                    <p className="text-sm">{t("Reservations.cancelConfirm", { name: r.name })}</p>
                  </FormDialog>
                </div>
              )}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
