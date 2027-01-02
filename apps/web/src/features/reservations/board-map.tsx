import { cn } from "cn";
import { useTranslations } from "next-intl";

import { Fixtures, FloorMap, tableClass, tableNameClass, tableTextClass } from "@/components/floor-map";
import { position } from "@/lib/floor-plan";

import { type Day, holdOf, momentOf, type Period, type Reservation } from "./day";

// 填寫訂位時選桌子。
type Choice = {
  editing: Reservation | undefined;
  enabled: boolean;
  picked: string[];
  onChange: (tables: string[]) => void;
};

const looks = {
  reserved: "border-primary bg-primary text-primary-foreground",
  seated: "border-foreground bg-foreground/20",
  soon: "border-foreground bg-background",
  free: "border-dashed border-field bg-background",
  selected: "border-primary bg-primary text-primary-foreground",
  taken: "border-transparent bg-foreground/10 text-muted-foreground",
} as const;
type Look = keyof typeof looks;

// 某個時間的座位圖。平常點桌子看是誰的訂位、點空桌新增；填寫訂位時點桌子是選桌。
export function BoardMap({
  day,
  time,
  period,
  clock,
  selected,
  choice,
  summary,
  canCreate,
  onCreate,
  onOpen,
}: {
  day: Day;
  time: string;
  // 從 time 開始訂位會用到的時間。
  period: Period;
  clock: (iso: string) => string;
  // 正在看的訂位，標出它的桌子。
  selected: string | undefined;
  choice: Choice | undefined;
  summary: string;
  canCreate: boolean;
  onCreate: (table: string) => void;
  onOpen: (reservation: Reservation) => void;
}) {
  const t = useTranslations("Reservations");
  const legend: Look[] = choice ? ["selected", "free", "taken"] : ["reserved", "seated", "soon", "free"];

  return (
    <>
      <div className="flex flex-col gap-0.5 pos:flex-row pos:flex-wrap pos:items-baseline pos:gap-x-4">
        <p role="status" className="font-medium pos:text-xl pos:font-semibold">
          {summary}
        </p>
        <p className="text-sm text-muted-foreground pos:text-base">{t(choice ? "pickHint" : "viewHint")}</p>
      </div>
      <FloorMap grid={day.plan} role="group" aria-label={t("map", { time: clock(time) })}>
        <Fixtures plan={day.plan} />
        {day.tables.map((table) => {
          const hold = holdOf(day, table.id, period, choice?.editing);
          const reservation = day.reservations.find((r) => r.id === hold?.reservationId);
          const later = hold !== undefined && Date.parse(hold.startsAt) > momentOf(day, period);
          const picked = choice?.picked.includes(table.id) ?? false;
          const look: Look = picked
            ? "selected"
            : !hold
              ? "free"
              : choice
                ? "taken"
                : later
                  ? "soon"
                  : hold.visitId
                    ? "seated"
                    : "reserved";
          const onClick = choice
            ? () =>
                choice.onChange(picked ? choice.picked.filter((id) => id !== table.id) : [...choice.picked, table.id])
            : reservation
              ? () => onOpen(reservation)
              : () => onCreate(table.id);
          const disabled = choice ? !choice.enabled || hold !== undefined : hold ? !reservation : !canCreate;
          return (
            <div key={table.id} style={position(table.placement, day.plan)} className="absolute p-0.5">
              <button
                type="button"
                disabled={disabled}
                aria-pressed={choice && picked}
                onClick={onClick}
                className={cn(
                  tableClass(table.placement),
                  looks[look],
                  "px-0.5 outline-none focus-visible:ring-3 focus-visible:ring-ring disabled:cursor-not-allowed",
                  selected && hold?.reservationId === selected && "ring-2 ring-foreground ring-offset-2 ring-offset-background",
                )}
              >
                <span className={tableNameClass}>{table.name}</span>
                <span className="sr-only">{t(look)}</span>
                {hold ? (
                  <>
                    <span className={tableTextClass}>{reservation?.name ?? t("walkIn")}</span>
                    <span className={tableTextClass}>
                      {later ? clock(hold.startsAt) : t("people", { count: hold.partySize })}
                    </span>
                  </>
                ) : (
                  <span className={tableTextClass}>{t("capacity", { count: table.capacity })}</span>
                )}
                {choice && !hold && !table.onlineBookable && (
                  <span className={tableTextClass}>{t("walkInOnly")}</span>
                )}
              </button>
            </div>
          );
        })}
      </FloorMap>
      <ul aria-hidden className="flex flex-wrap gap-x-4 gap-y-1 text-sm text-muted-foreground pos:justify-center pos:text-base">
        {legend.map((look) => (
          <li key={look} className="flex items-center gap-1.5">
            <span className={cn("size-3 rounded-sm border pos:size-4", looks[look])} />
            {t(look)}
          </li>
        ))}
      </ul>
    </>
  );
}
