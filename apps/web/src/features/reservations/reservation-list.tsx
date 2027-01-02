import { cn } from "cn";
import { useTranslations } from "next-intl";

import { Badge } from "@/components/ui/badge";

import { type Day, lateness, type Reservation } from "./day";

// 一天的訂位，依時間排列。取消與未到的收起來，不和還要接待的混在一起。
export function ReservationList({
  day,
  clock,
  onOpen,
}: {
  day: Day;
  clock: (iso: string) => string;
  onOpen: (reservation: Reservation) => void;
}) {
  const t = useTranslations("Reservations");
  const isActive = (r: Reservation) => r.status === "confirmed" || r.status === "seated";
  const active = day.reservations.filter(isActive);
  const inactive = day.reservations.filter((r) => !isActive(r));
  const rows = (list: Reservation[]) => (
    <ul className="-mx-2 divide-y">
      {list.map((r) => (
        <ReservationRow key={r.id} reservation={r} now={day.now} when={clock(r.startsAt)} onOpen={() => onOpen(r)} />
      ))}
    </ul>
  );

  return (
    <>
      <p className="-mt-3 text-sm text-muted-foreground pos:text-lg">
        {active.length === 0
          ? t("empty")
          : t("dayTotal", { groups: active.length, people: active.reduce((sum, r) => sum + r.partySize, 0) })}
      </p>
      {active.length > 0 && <div className="lg:max-h-128 lg:overflow-y-auto lg:in-fill:max-h-none lg:in-fill:overflow-visible lg:px-2 lg:-mx-2">{rows(active)}</div>}
      {inactive.length > 0 && (
        <details>
          <summary className="text-sm text-muted-foreground pos:py-2 pos:text-lg">{t("inactive", { count: inactive.length })}</summary>
          {rows(inactive)}
        </details>
      )}
    </>
  );
}

export function ReservationRow({
  reservation: r,
  when,
  now,
  stacked,
  onOpen,
}: {
  reservation: Reservation;
  when: string;
  now: string;
  // 時間包含日期時比較長，自己佔一行。
  stacked?: boolean;
  onOpen: () => void;
}) {
  const t = useTranslations("Reservations");
  return (
    <li>
      <button
        type="button"
        onClick={onOpen}
        className={cn(
          "flex w-full items-start gap-x-3 gap-y-1 rounded-md px-2 py-2.5 text-left text-sm outline-none pos:py-1.5 pos:text-xl/7 hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50",
          stacked && "flex-wrap",
        )}
      >
        <span className={cn("font-medium whitespace-nowrap tabular-nums pos:font-bold", stacked && "basis-full")}>{when}</span>
        <span className="flex min-w-0 flex-1 flex-col gap-1">
          <span className="break-words pos:font-semibold">{t("guest", { name: r.name, count: r.partySize })}</span>
          <Badges reservation={r} now={now} />
          {r.note && <span className="line-clamp-2 text-xs text-muted-foreground pos:text-base/5">{r.note}</span>}
        </span>
        <span className="max-w-20 text-right text-muted-foreground pos:font-semibold">{r.tables.join("、")}</span>
      </button>
    </li>
  );
}

// 需要注意的事。一切正常的訂位不顯示任何標記，有標記的才會明顯。
export function Badges({ reservation: r, now }: { reservation: Reservation; now: string }) {
  const t = useTranslations();
  const late = lateness(r, now);
  const badges = [
    r.status !== "confirmed" && (
      <Badge key="status" variant="secondary">
        {t(`ReservationStatus.${r.status}`)}
      </Badge>
    ),
    late === "ended" && (
      <Badge key="late" variant="destructive">
        {t("Reservations.unhandled")}
      </Badge>
    ),
    typeof late === "number" && late > 0 && (
      <Badge key="late" variant="destructive">
        {t("Reservations.late", { minutes: late })}
      </Badge>
    ),
    r.pastNoShows > 0 && (
      <Badge key="no-show" variant="outline">
        {t("Reservations.pastNoShows", { count: r.pastNoShows })}
      </Badge>
    ),
  ].filter(Boolean);
  return badges.length > 0 && <span className="flex flex-wrap gap-1">{badges}</span>;
}
