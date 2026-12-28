import { getFormatter, getTranslations } from "next-intl/server";

import { ButtonLink } from "@/components/button-link";
import { Link } from "@/components/link";
import { Badge } from "@/components/ui/badge";
import { load } from "@/lib/api/load";
import { apiVia } from "@/lib/auth/via";
import { clockFormat } from "@/lib/date";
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
  const free = floor.tables.filter((table) => !table.visitId);

  return (
    <div className="flex flex-col gap-10">
      <section className="flex flex-col gap-4">
        <div className="flex items-center justify-between">
          <h1 className="text-2xl font-semibold tracking-tight">{t("visits")}</h1>
          <ButtonLink href="/pos/seat">
            {t("seat")}
          </ButtonLink>
        </div>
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

      <section className="flex flex-col gap-4">
        <h2 className="text-lg font-semibold">{t("free")}</h2>
        {floor.tables.length === 0 && <p className="text-muted-foreground">{t("noTables")}</p>}
        <ul className="grid grid-cols-2 gap-3 sm:grid-cols-4">
          {free.map((table) => (
            <li key={table.id} className="rounded-lg border border-dashed p-3">
              <p className="font-medium">{table.name}</p>
              <p className="text-sm text-muted-foreground">
                {t("capacity", { count: table.capacity })}
                {table.nextReservationAt && ` · ${t("reservedAt", { at: clock(table.nextReservationAt) })}`}
              </p>
            </li>
          ))}
        </ul>
      </section>
    </div>
  );
}
