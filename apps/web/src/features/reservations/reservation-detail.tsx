import { useTranslations } from "next-intl";

import { ButtonLink } from "@/components/button-link";
import { FormDialog } from "@/components/forms/form-dialog";
import { Button } from "@/components/ui/button";

import { cancelReservation, markNoShow } from "./actions";
import type { Target } from "./board";
import { lateness, type Reservation } from "./day";
import { Badges } from "./reservation-list";

// 一筆訂位的內容與可以做的事。
export function ReservationDetail({
  target: { via, brand, location },
  reservation: r,
  tableIds,
  now,
  clock,
  onEdit,
  onBack,
}: {
  target: Target;
  reservation: Reservation;
  tableIds: string[];
  now: string;
  clock: (iso: string) => string;
  onEdit: () => void;
  onBack: () => void;
}) {
  const t = useTranslations();
  const subject = `${clock(r.startsAt)} ${r.name}`;
  // 入座時先勾好原本保留的桌子。
  const seat = new URLSearchParams([
    ["reservation", r.id],
    ["party", String(r.partySize)],
    ...tableIds.map((id) => ["table", id]),
  ]);

  return (
    <>
      <Badges reservation={r} now={now} />
      <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2 text-sm pos:gap-y-1 pos:text-xl/7 [&_dt]:text-muted-foreground">
        <dt>{t("Reservations.time")}</dt>
        <dd className="tabular-nums">
          {clock(r.startsAt)}–{clock(r.endsAt)}
        </dd>
        {r.tables.length > 0 && (
          <>
            <dt>{t("Reservations.tables")}</dt>
            <dd>{r.tables.join("、")}</dd>
          </>
        )}
        {r.phone && (
          <>
            <dt>{t("Reservations.phone")}</dt>
            <dd>
              <a href={`tel:${r.phone.replace(/[^0-9+]/g, "")}`} className="underline underline-offset-4">
                {r.phone}
              </a>
            </dd>
          </>
        )}
        {r.email && (
          <>
            <dt>{t("Booking.email")}</dt>
            <dd className="break-all">{r.email}</dd>
          </>
        )}
        {r.pastVisits > 0 && (
          <>
            <dt>{t("Reservations.history")}</dt>
            <dd>{t("Reservations.pastVisits", { count: r.pastVisits })}</dd>
          </>
        )}
        {r.note && (
          <>
            <dt>{t("Booking.note")}</dt>
            <dd className="break-words whitespace-pre-line">{r.note}</dd>
          </>
        )}
      </dl>
      {r.status === "confirmed" && (
        <div className="flex flex-wrap gap-2">
          {via === "operator" && <ButtonLink href={`/pos/seat?${seat}`} size="lg" className="w-full text-2xl font-semibold">{t("Floor.seat")}</ButtonLink>}
          <Button variant={via === "operator" ? "outline" : "default"} onClick={onEdit}>
            {t("Reservations.edit")}
          </Button>
          {/* 時間還沒到不能說客人沒來。 */}
          {lateness(r, now) !== undefined && (
            <FormDialog
              trigger={t("Reservations.noShow")}
              triggerProps={{ variant: "outline" }}
              title={t("Reservations.noShow")}
              submit={t("Reservations.noShow")}
              subject={subject}
              action={markNoShow.bind(null, via, brand, location, r.id)}
            >
              <p className="text-sm pos:text-lg">{t("Reservations.noShowConfirm", { name: r.name })}</p>
            </FormDialog>
          )}
          <FormDialog
            trigger={t("Booking.cancel")}
            triggerProps={{ variant: "ghost" }}
            title={t("Booking.cancel")}
            submit={t("Booking.cancel")}
            submitProps={{ variant: "destructive" }}
            subject={subject}
            action={cancelReservation.bind(null, via, brand, location, r.id)}
          >
            <p className="text-sm pos:text-lg">{t("Reservations.cancelConfirm", { name: r.name })}</p>
          </FormDialog>
        </div>
      )}
      <Button variant="outline" onClick={onBack}>
        {t("Reservations.back")}
      </Button>
    </>
  );
}
