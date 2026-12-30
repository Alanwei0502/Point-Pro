import { cn } from "cn";
import { getFormatter, getTranslations } from "next-intl/server";

import { ButtonLink } from "@/components/button-link";
import { Fixtures, FloorMap, tableClass } from "@/components/floor-map";
import { Link } from "@/components/link";
import { Badge } from "@/components/ui/badge";
import { load } from "@/lib/api/load";
import { apiVia } from "@/lib/auth/via";
import { clockFormat } from "@/lib/date";
import { position } from "@/lib/floor-plan";
import { twd } from "@/lib/money";
import { titled } from "@/lib/page-title";
import { getTerminal } from "@/lib/pos";

export const generateMetadata = titled("Pos.floor");

// 門市現場：哪些桌子有人、哪些來客還在等餐。
export default async function FloorPage() {
  const { brand, location } = await getTerminal();
  const api = await apiVia("operator");
  const [floor, t, format] = await Promise.all([
    load(
      api.GET("/brands/{brand}/locations/{location}/floor", {
        params: { path: { brand: brand.slug, location: location.slug } },
      }),
      "/pos",
    ),
    getTranslations("Floor"),
    getFormatter(),
  ]);
  const clock = (iso: string) => format.dateTime(new Date(iso), { ...clockFormat, timeZone: floor.timeZone });
  const visits = floor.visits.map((v) => ({
    ...v,
    tables: floor.tables.filter((table) => table.visitId === v.id).map((table) => table.name),
  }));
  const visitOf = new Map(floor.visits.map((v) => [v.id, v]));

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-10">
      <section className="flex flex-col gap-4">
        <div className="flex items-center justify-between">
          <h1 className="text-2xl font-semibold tracking-tight">{t("visits")}</h1>
          <ButtonLink href="/pos/seat">
            {t("seat")}
          </ButtonLink>
        </div>
        {floor.tables.length === 0 ? (
          <p className="text-muted-foreground">{t("noTables")}</p>
        ) : (
          <>
            <FloorMap grid={floor.plan} role="group" aria-label={t("map")}>
              <Fixtures plan={floor.plan} />
              {floor.tables.map((table) => {
                const visit = table.visitId ? visitOf.get(table.visitId) : undefined;
                const people = visit && t("people", { count: visit.partySize });
                const capacity = t("capacity", { count: table.capacity });
                const reserved = table.nextReservationAt && clock(table.nextReservationAt);
                const pending = visit && visit.pendingQuantity > 0 && t("pending", { count: visit.pendingQuantity });
                return (
                  <div key={table.id} style={position(table.placement, floor.plan)} className="absolute p-0.5">
                    <Link
                      href={visit ? `/pos/visits/${visit.id}` : `/pos/seat?table=${table.id}`}
                      className={cn(
                        tableClass(table.placement),
                        "outline-none focus-visible:ring-3 focus-visible:ring-ring",
                        visit
                          ? "border-primary bg-primary text-primary-foreground hover:bg-primary/90"
                          : "border-dashed border-field bg-background hover:bg-muted",
                      )}
                    >
                      <span className="text-sm font-semibold">{table.name}</span>
                      <span className="sr-only">{t(visit ? "legendOccupied" : "legendFree")}</span>
                      <span className="text-xs">{people ?? capacity}</span>
                      {(pending || (!visit && reserved)) && (
                        <span className="text-xs">{pending || t("reservedShort", { at: reserved ?? "" })}</span>
                      )}
                    </Link>
                  </div>
                );
              })}
            </FloorMap>
            <p aria-hidden className="flex gap-4 text-sm text-muted-foreground">
              <span className="flex items-center gap-1.5">
                <span className="size-3 rounded-sm bg-primary" />
                {t("legendOccupied")}
              </span>
              <span className="flex items-center gap-1.5">
                <span className="size-3 rounded-sm border border-dashed border-field bg-background" />
                {t("legendFree")}
              </span>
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
                    {v.pendingQuantity > 0 && <Badge>{t("pending", { count: v.pendingQuantity })}</Badge>}
                    {v.paid && <Badge variant="secondary">{t("paid")}</Badge>}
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
