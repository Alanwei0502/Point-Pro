import { cn } from "cn";
import { useFormatter, useTranslations } from "next-intl";
import { useState } from "react";

import { Badge } from "@/components/ui/badge";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Charges } from "@/features/checkout/charges";
import { OrderItemText } from "@/features/orders/order-item-text";
import type { components } from "@/lib/api/schema";
import { clockFormat } from "@/lib/date";
import { twd } from "@/lib/money";
import { charge } from "@/lib/offline/charge";
import type { OfflineData } from "@/lib/offline/store";

type Party = {
  id: string;
  name: string;
  items: components["schemas"]["OrderItem"][];
  charges: components["schemas"]["Charges"];
  paid: boolean;
  split: boolean;
  partySize?: number;
};

// 每一桌與每一張外帶點了什麼、要付多少。用清單而不是座位圖：大小固定，手機與平板都好按。
export function Board({ data }: { data: OfflineData }) {
  const t = useTranslations("Offline");
  const format = useFormatter();
  const [openId, setOpenId] = useState<string>();

  const visits = new Map(
    data.visits.map((v): [string, Party] => [
      v.id,
      {
        id: v.id,
        name: data.tables.filter((table) => table.visitId === v.id).map((table) => table.name).join("、"),
        items: v.items,
        charges: charge(v.items, v.discount, v.serviceChargePercent),
        paid: v.paid,
        split: v.split,
        partySize: v.partySize,
      },
    ]),
  );
  const takeouts = data.takeouts.map(
    (o): Party => ({
      id: o.id,
      name: t("takeout", { name: o.customerName, number: o.number }),
      items: o.items,
      charges: charge(o.items, o.discount, 0),
      paid: false,
      split: false,
    }),
  );
  const open = openId === undefined ? undefined : (visits.get(openId) ?? takeouts.find((o) => o.id === openId));
  const money = (amount: number) => format.number(amount, twd);

  return (
    <>
      <section className="flex flex-col gap-3">
        <h2 className="text-lg font-semibold">{t("tables")}</h2>
        <ul className="grid grid-cols-[repeat(auto-fill,minmax(9rem,1fr))] gap-2">
          {data.tables.map((table) => {
            const party = table.visitId === undefined ? undefined : visits.get(table.visitId);
            return (
              <li key={table.id}>
                <Tile name={table.name} active={party !== undefined} onOpen={party && (() => setOpenId(party.id))}>
                  {party ? <Status party={party} money={money} /> : <span className="text-muted-foreground">{t("free")}</span>}
                  {!party && table.nextReservationAt && (
                    <span className="text-sm">
                      {t("reserved", { at: format.dateTime(new Date(table.nextReservationAt), { ...clockFormat, timeZone: data.timeZone }) })}
                    </span>
                  )}
                </Tile>
              </li>
            );
          })}
        </ul>
      </section>
      {takeouts.length > 0 && (
        <section className="flex flex-col gap-3">
          <h2 className="text-lg font-semibold">{t("takeouts")}</h2>
          <ul className="grid grid-cols-[repeat(auto-fill,minmax(12rem,1fr))] gap-2">
            {takeouts.map((party) => (
              <li key={party.id}>
                <Tile name={party.name} active onOpen={() => setOpenId(party.id)}>
                  <Status party={party} money={money} />
                </Tile>
              </li>
            ))}
          </ul>
        </section>
      )}
      <Dialog open={open !== undefined} onOpenChange={(next) => !next && setOpenId(undefined)}>
        <DialogContent className="max-h-[90dvh] overflow-y-auto">
          {open && (
            <>
              <DialogHeader>
                <DialogTitle>{open.name}</DialogTitle>
              </DialogHeader>
              {open.partySize !== undefined && <p className="text-muted-foreground">{t("guests", { count: open.partySize })}</p>}
              {open.items.length === 0 && <p>{t("noItems")}</p>}
              <ul className="divide-y">
                {open.items.map((item) => (
                  <li key={item.id} className="flex flex-wrap items-center gap-2 py-2">
                    <OrderItemText item={item} />
                  </li>
                ))}
              </ul>
              <Charges charges={open.charges}>{open.paid && <Badge variant="secondary">{t("paid")}</Badge>}</Charges>
            </>
          )}
        </DialogContent>
      </Dialog>
    </>
  );
}

function Status({ party, money }: { party: Party; money: (amount: number) => string }) {
  const t = useTranslations("Offline");
  return (
    <>
      <span className="text-lg font-semibold tabular-nums">{money(party.charges.total)}</span>
      {party.paid ? <Badge variant="secondary">{t("paid")}</Badge> : party.split && <Badge>{t("split")}</Badge>}
    </>
  );
}

function Tile({ name, active, onOpen, children }: { name: string; active: boolean; onOpen?: () => void; children: React.ReactNode }) {
  return (
    <button
      type="button"
      disabled={!onOpen}
      onClick={onOpen}
      className={cn(
        "flex min-h-24 w-full flex-col items-start gap-1 rounded-lg border p-3 text-left outline-none focus-visible:ring-3 focus-visible:ring-ring/50",
        active && "border-primary bg-muted",
      )}
    >
      <span className="text-xl font-semibold">{name}</span>
      {children}
    </button>
  );
}
