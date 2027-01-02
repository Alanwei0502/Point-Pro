import { cn } from "cn";
import { getFormatter, getTranslations } from "next-intl/server";

import { ButtonLink } from "@/components/button-link";
import { Fixtures, FloorMap, tableClass, visitColors } from "@/components/floor-map";
import { Link } from "@/components/link";
import { RefreshEvery } from "@/components/refresh-every";
import { Badge } from "@/components/ui/badge";
import { WaitingCalls } from "@/features/calls/waiting-calls";
import { waitingCalls } from "@/lib/calls";
import { clockFormat } from "@/lib/date";
import { visitState } from "@/lib/floor";
import { position } from "@/lib/floor-plan";
import { waitedMinutes } from "@/lib/kitchen";
import { twd } from "@/lib/money";
import { titled } from "@/lib/page-title";
import { getFloor, getTerminal, getWaitlist } from "@/lib/pos";

export const generateMetadata = titled("Pos.floor");

// 門市現場：哪些桌子有人、哪些來客還在等餐。
export default async function FloorPage() {
  const { brand, location } = await getTerminal();
  const [floor, waitlist, t, tCall, format] = await Promise.all([
    getFloor(),
    getWaitlist(),
    getTranslations("Floor"),
    getTranslations("StaffCall"),
    getFormatter(),
  ]);
  const clock = (iso: string) => format.dateTime(new Date(iso), { ...clockFormat, timeZone: floor.timeZone });
  const visits = floor.visits.map((v) => ({
    ...v,
    tables: floor.tables.filter((table) => table.visitId === v.id).map((table) => table.name),
  }));
  const now = new Date().getTime();
  const stateText = (v: (typeof floor.visits)[number]) => {
    const state = visitState(v);
    return state === "waiting" ? t("pending", { count: v.pendingQuantity }) : t(`state.${state}`);
  };
  const visitOf = new Map(floor.visits.map((v) => [v.id, v]));

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-10">
      {/* 坐了多久會自己改變，不是有人改了資料才更新。 */}
      <RefreshEvery seconds={60} />
      <section className="flex flex-col gap-3">
        <div className="flex items-center justify-between">
          <h1 className="text-2xl font-semibold tracking-tight">{t("visits")}</h1>
          <div className="flex gap-2">
            <ButtonLink href="/pos/waitlist" size="lg" variant="outline">
              {t("waitlist", { count: waitlist.entries.length })}
            </ButtonLink>
            <ButtonLink href="/pos/seat" size="lg" className="min-w-20">
              {t("seat")}
            </ButtonLink>
          </div>
        </div>
        <WaitingCalls brand={brand.slug} location={location.slug} calls={waitingCalls(floor)} now={now} />
        {floor.tables.length === 0 ? (
          <p className="text-muted-foreground">{t("noTables")}</p>
        ) : (
          <>
            <FloorMap grid={floor.plan} reserve="13rem" role="group" aria-label={t("map")}>
              <Fixtures plan={floor.plan} />
              {floor.tables.map((table) => {
                const visit = table.visitId ? visitOf.get(table.visitId) : undefined;
                const capacity = t("capacity", { count: table.capacity });
                const reserved = table.nextReservationAt && clock(table.nextReservationAt);
                return (
                  <div key={table.id} style={position(table.placement, floor.plan)} className="absolute p-0.5">
                    <Link
                      href={visit ? `/pos/visits/${visit.id}` : `/pos/seat?table=${table.id}`}
                      className={cn(
                        tableClass(table.placement),
                        "outline-none focus-visible:ring-3 focus-visible:ring-ring",
                        // 在座位圖上一眼就找得到是哪一桌在叫人。
                        visit && visit.calls.length > 0 && "ring-4 ring-destructive",
                        visit
                          ? visitColors[visitState(visit)]
                          : "border-dashed border-field bg-background hover:bg-muted",
                      )}
                    >
                      <span className="text-sm font-semibold">{table.name}</span>
                      <span className="sr-only">{t(visit ? "legendOccupied" : "legendFree")}</span>
                      {visit ? (
                        <>
                          <span className="text-xs font-medium">
                            {visit.calls.length > 0
                              ? visit.calls.map((c) => tCall(`kind.${c.kind}`)).join("、")
                              : stateText(visit)}
                          </span>
                          <span className="text-xs">
                            {t("peopleFor", {
                              count: visit.partySize,
                              minutes: waitedMinutes(visit.seatedAt, now),
                            })}
                          </span>
                        </>
                      ) : (
                        <>
                          <span className="text-xs">{capacity}</span>
                          {reserved && <span className="text-xs">{t("reservedShort", { at: reserved })}</span>}
                        </>
                      )}
                    </Link>
                  </div>
                );
              })}
            </FloorMap>
            <p aria-hidden className="flex flex-wrap gap-x-4 gap-y-1 text-sm text-muted-foreground">
              <span className="flex items-center gap-1.5">
                <span className="size-3 rounded-sm border border-dashed border-field bg-background" />
                {t("legendFree")}
              </span>
              {(["ordering", "waiting", "served", "partlyPaid", "paid"] as const).map((state) => (
                <span key={state} className="flex items-center gap-1.5">
                  <span className={cn("size-3 rounded-sm", visitColors[state])} />
                  {t(`state.${state}`)}
                </span>
              ))}
            </p>
          </>
        )}
        {visits.length === 0 && <p className="text-muted-foreground">{t("noVisits")}</p>}
        <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {visits.map((v) => (
            <li key={v.id}>
              <Link
                href={`/pos/visits/${v.id}`}
                className="flex h-full flex-col gap-1 rounded-lg border p-4 outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50"
              >
                <span className="flex items-center justify-between gap-2">
                  <span className="text-lg font-semibold">{v.tables.join("、")}</span>
                  <span className="flex gap-1">
                    <Badge className={visitColors[visitState(v)]}>{stateText(v)}</Badge>
                    {/* 先付款、餐還沒上完：桌上寫的是等餐，這裡補上已經付過。 */}
                    {v.pendingQuantity > 0 && (v.paid || v.partlyPaid) && (
                      <Badge variant="secondary">{t(v.paid ? "state.paid" : "state.partlyPaid")}</Badge>
                    )}
                  </span>
                </span>
                <span className="text-sm text-muted-foreground">
                  {[v.guestName, t("people", { count: v.partySize }), t("since", { at: clock(v.seatedAt) })]
                    .filter(Boolean)
                    .join(" · ")}
                </span>
                <span className="text-sm">{format.number(v.total, twd)}</span>
              </Link>
            </li>
          ))}
        </ul>
      </section>
    </div>
  );
}
