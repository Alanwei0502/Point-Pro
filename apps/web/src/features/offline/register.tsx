import { useFormatter, useTranslations } from "next-intl";
import { useState } from "react";

import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { Field, nameInput } from "@/components/forms/field";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Ordering } from "@/features/ordering/ordering";
import { PartySize } from "@/features/seating/party-size";
import type { ActionState } from "@/lib/action-state";
import type { components } from "@/lib/api/schema";
import type { CartLine } from "@/lib/cart";
import { clockFormat } from "@/lib/date";
import { boardOf } from "@/lib/offline/board";
import { lineOf } from "@/lib/offline/line";
import { recorder } from "@/lib/offline/record";
import type { OfflineData, OfflineStore, SavedRecord } from "@/lib/offline/store";
import { uuidv7 } from "@/lib/offline/uuid";
import { details } from "@/lib/order-item";

import { BoardView } from "./board";
import { PartyView } from "./party";

type Schemas = components["schemas"];
type Slip = { where: string; lines: Schemas["OfflineLine"][] };
type View =
  | { page: "board" }
  | { page: "party"; id: string }
  | { page: "order"; id: string }
  | { page: "takeout" }
  | { page: "slip"; id: string; slip: Slip };

// 離線收銀的操作。全部在這一頁裡切換，不換網址：斷網時沒有別的頁面可以開。
export function Register({ store, data, records }: { store: OfflineStore; data: OfflineData; records: SavedRecord[] }) {
  const t = useTranslations("Offline");
  const format = useFormatter();
  const [operator, setOperator] = useState<string>();
  const [view, setView] = useState<View>({ page: "board" });
  const [seating, setSeating] = useState<Schemas["FloorTable"]>();
  const board = boardOf(data, records);

  const record = recorder(store, operator ?? "");

  const party = "id" in view ? board.parties.get(view.id) : undefined;
  const nameOf = (p: { name: string }) => p.name || t("noTable");

  // 送出訂單。拿到 id 之後才知道要回到哪一組。
  const order = async (form: FormData, target: { visitId: string } | { customerName: string }, where: string): Promise<ActionState> => {
    const items = new Map(data.menu.categories.flatMap((c) => c.items).map((i) => [i.id, i]));
    const lines = (JSON.parse(String(form.get("items"))) as CartLine[]).map((l) => lineOf(l, items));
    const id = uuidv7();
    const result = await record({ id, order: { ...target, lines } }, where);
    if (!result.error) {
      setView({ page: "slip", id: "visitId" in target ? target.visitId : id, slip: { where, lines } });
    }
    return result;
  };

  return (
    <div className="flex flex-1 flex-col [--page-x:0.5rem]">
      <header className="flex flex-wrap items-center gap-2 px-2 pt-2">
        <h1 className="text-2xl font-bold">{t("title")}</h1>
        <p className="mr-auto text-lg text-muted-foreground">{[data.menu.locationName, operator].filter(Boolean).join(" · ")}</p>
        {operator !== undefined && (
          <>
            {view.page !== "board" && (
              <Button variant="outline" size="lg" onClick={() => setView({ page: "board" })}>
                {t("toBoard")}
              </Button>
            )}
            <Button variant="outline" size="lg" onClick={() => setOperator(undefined)}>
              {t("switch")}
            </Button>
          </>
        )}
      </header>
      <main className="flex flex-col gap-3 p-2">
        {operator === undefined ? (
          <section className="flex flex-col gap-2">
            <h2 className="text-xl font-semibold">{t("who")}</h2>
            <p className="text-lg/6 text-muted-foreground">{t("whoHint")}</p>
            <div className="grid grid-cols-[repeat(auto-fill,minmax(9rem,1fr))] gap-2">
              {(data.operators.length > 0 ? data.operators : [t("anyone")]).map((name) => (
                <Button key={name} variant="outline" className="h-20 text-2xl font-semibold" onClick={() => setOperator(name)}>
                  {name}
                </Button>
              ))}
            </div>
          </section>
        ) : view.page === "takeout" ? (
          <Ordering
            staff
            menu={data.menu}
            action={(_, form) => {
              const customerName = String(form.get("customerName")).trim();
              return order(form, { customerName }, customerName);
            }}
          >
            <Field name="customerName" label={t("customerName")} autoComplete="off" {...nameInput} />
          </Ordering>
        ) : view.page === "slip" ? (
          <section className="flex max-w-xl flex-col gap-2">
            <h2 className="text-2xl font-bold">{t("slipTitle")}</h2>
            <p className="text-lg/6">{t("slipHint")}</p>
            <div className="flex flex-col gap-1 rounded-lg border px-3 py-2">
              <p className="text-3xl font-bold">{view.slip.where}</p>
              <ul className="divide-y text-2xl">
                {view.slip.lines.map((line) => (
                  <li key={line.id} className="py-2">
                    {line.name} × {line.quantity}
                    <span className="block text-xl text-muted-foreground">{[...details(line), line.note].filter(Boolean).join("、")}</span>
                  </li>
                ))}
              </ul>
            </div>
            <Button size="lg" className="text-2xl font-semibold" onClick={() => setView({ page: "party", id: view.id })}>
              {t("slipDone")}
            </Button>
          </section>
        ) : party && view.page === "order" ? (
          <Ordering
            staff
            menu={data.menu}
            cartTitle={nameOf(party)}
            action={(_, form) => order(form, { visitId: party.id }, nameOf(party))}
          />
        ) : party ? (
          <PartyView
            party={party}
            name={nameOf(party)}
            record={record}
            onOrder={() => setView({ page: "order", id: party.id })}
            onClosed={() => setView({ page: "board" })}
          />
        ) : (
          <BoardView
            board={board}
            timeZone={data.timeZone}
            onOpen={(id) => setView({ page: "party", id })}
            onSeat={setSeating}
            onTakeout={() => setView({ page: "takeout" })}
          />
        )}
        <details>
          <summary className="min-h-11 cursor-pointer content-center text-lg text-muted-foreground">{t("limitsTitle")}</summary>
          <p className="max-w-prose text-lg">{t("limits")}</p>
        </details>
      </main>

      <Dialog open={seating !== undefined} onOpenChange={(open) => !open && setSeating(undefined)}>
        <DialogContent>
          {seating && (
            <>
              <DialogHeader>
                <DialogTitle>{t("seatAt", { table: seating.name })}</DialogTitle>
              </DialogHeader>
              {seating.nextReservationAt && (
                <p className="text-lg">
                  {t("reserved", { at: format.dateTime(new Date(seating.nextReservationAt), { ...clockFormat, timeZone: data.timeZone }) })}
                </p>
              )}
              <ActionForm
                className="flex flex-col gap-3"
                action={async (_, form) => {
                  const id = uuidv7();
                  const result = await record(
                    { id, seat: { tableIds: [seating.id], partySize: Number(form.get("partySize")), serviceChargePercent: data.serviceChargePercent } },
                    seating.name,
                  );
                  if (!result.error) {
                    setSeating(undefined);
                    setView({ page: "order", id });
                  }
                  return result;
                }}
              >
                <PartySize initial={2} />
                <SubmitButton size="lg" className="text-2xl font-semibold">{t("seat")}</SubmitButton>
              </ActionForm>
            </>
          )}
        </DialogContent>
      </Dialog>
    </div>
  );
}
