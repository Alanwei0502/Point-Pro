import { cn } from "cn";
import { useFormatter, useTranslations } from "next-intl";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import type { components } from "@/lib/api/schema";
import { clockFormat } from "@/lib/date";
import { twd } from "@/lib/money";
import type { Board, Party } from "@/lib/offline/board";

type Table = components["schemas"]["FloorTable"];
type Props = { board: Board; timeZone: string; onOpen: (id: string) => void; onSeat: (table: Table) => void; onTakeout: () => void };

// 每一桌與每一張外帶要付多少。用清單而不是座位圖：大小固定，手機與平板都好按。
export function BoardView({ board: { tables, parties }, timeZone, onOpen, onSeat, onTakeout }: Props) {
  const t = useTranslations("Offline");
  const format = useFormatter();
  const others = [...parties.values()].filter((p) => p.takeout || !tables.some((table) => table.visitId === p.id));
  return (
    <>
      <section className="flex flex-col gap-1.5">
        <h2 className="text-xl font-semibold">{t("tables")}</h2>
        <ul className="grid grid-cols-[repeat(auto-fill,minmax(9rem,1fr))] gap-2">
          {tables.map((table) => {
            const party = table.visitId === undefined ? undefined : parties.get(table.visitId);
            return (
              <li key={table.id}>
                <Tile name={table.name} active={party !== undefined} onClick={() => (party ? onOpen(party.id) : onSeat(table))}>
                  {party ? <Status party={party} /> : <span className="text-lg text-muted-foreground">{t("free")}</span>}
                  {!party && table.nextReservationAt && (
                    <span className="text-base">
                      {t("reserved", { at: format.dateTime(new Date(table.nextReservationAt), { ...clockFormat, timeZone }) })}
                    </span>
                  )}
                </Tile>
              </li>
            );
          })}
        </ul>
      </section>
      <section className="flex flex-col gap-1.5">
        <div className="flex items-center justify-between gap-2">
          <h2 className="text-xl font-semibold">{t("takeouts")}</h2>
          <Button size="lg" variant="outline" className="text-xl font-semibold" onClick={onTakeout}>
            {t("newTakeout")}
          </Button>
        </div>
        {others.length > 0 && (
          <ul className="grid grid-cols-[repeat(auto-fill,minmax(12rem,1fr))] gap-2">
            {others.map((party) => (
              <li key={party.id}>
                <Tile
                  name={party.number === undefined ? party.name || t("noTable") : t("takeout", { name: party.name, number: party.number })}
                  active
                  onClick={() => onOpen(party.id)}
                >
                  <Status party={party} />
                </Tile>
              </li>
            ))}
          </ul>
        )}
      </section>
    </>
  );
}

function Status({ party }: { party: Party }) {
  const t = useTranslations("Offline");
  const format = useFormatter();
  return (
    <>
      <span className="text-xl font-semibold tabular-nums">{format.number(party.charges.total, twd)}</span>
      {party.paid ? <Badge variant="secondary">{t("paid")}</Badge> : party.split && <Badge>{t("split")}</Badge>}
    </>
  );
}

function Tile({ name, active, onClick, children }: { name: string; active: boolean; onClick: () => void; children: React.ReactNode }) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={cn(
        "flex min-h-24 w-full flex-col items-start rounded-lg border px-3 py-2 text-left outline-none focus-visible:ring-3 focus-visible:ring-ring/50",
        active && "border-primary bg-muted",
      )}
    >
      <span className="text-2xl font-bold break-words">{name}</span>
      {children}
    </button>
  );
}
