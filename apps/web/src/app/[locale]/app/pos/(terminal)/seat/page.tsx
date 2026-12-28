import { cn } from "cn";
import { getFormatter, getTranslations } from "next-intl/server";
import type { ReactNode } from "react";

import { Fixtures, FloorMap, tableClass } from "@/components/floor-map";
import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { Field } from "@/components/forms/field";
import { load } from "@/lib/api/load";
import type { components } from "@/lib/api/schema";
import { apiVia } from "@/lib/auth/via";
import { clockFormat } from "@/lib/date";
import { position } from "@/lib/floor-plan";
import { titled } from "@/lib/page-title";
import { getTerminal } from "@/lib/pos";

import { seat } from "../actions";

type FloorTable = components["schemas"]["FloorTable"];

export const generateMetadata = titled("Floor.seat");

// 入座。從訂位過來時，網址帶著訂位的 ID 與人數；從座位圖過來時帶著桌位。
export default async function SeatPage({ searchParams }: PageProps<"/[locale]/app/pos/seat">) {
  const [{ brand, location }, search] = await Promise.all([getTerminal(), searchParams]);
  const reservation = typeof search.reservation === "string" ? search.reservation : undefined;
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
  const seats = (table: FloorTable) => (table.visitId ? t("occupied") : t("capacity", { count: table.capacity }));
  const placed = floor.tables.filter((table) => table.placement);
  const listed = floor.tables.filter((table) => !table.placement);

  return (
    <div className={cn("flex flex-col gap-6", placed.length === 0 && "max-w-lg")}>
      <h1 className="text-2xl font-semibold tracking-tight">{t(reservation ? "seatReservation" : "seat")}</h1>
      <ActionForm action={seat.bind(null, brand.slug, location.slug, reservation)} className="flex flex-col gap-6">
        <div className="max-w-lg">
          <Field
            name="partySize"
            label={t("partySize")}
            type="number"
            min={1}
            max={50}
            defaultValue={Number(search.party) || 2}
            required
          />
        </div>
        <fieldset>
          <legend className="mb-2 text-sm font-medium">{t("chooseTables")}</legend>
          {placed.length > 0 && (
            <FloorMap grid={floor.plan}>
              <Fixtures plan={floor.plan} />
              {placed.map((table) => (
                <div key={table.id} style={position(table.placement!, floor.plan)} className="absolute p-0.5">
                  <TableOption
                    table={table}
                    checked={table.id === search.table}
                    className={cn(tableClass(table.placement!), "border-field bg-background")}
                  >
                    <span className="text-sm font-semibold">{table.name}</span>
                    <span className="text-xs">{seats(table)}</span>
                    {table.nextReservationAt && !table.visitId && (
                      <span className="text-xs">{t("reservedShort", { at: clock(table.nextReservationAt) })}</span>
                    )}
                  </TableOption>
                </div>
              ))}
            </FloorMap>
          )}
          {listed.length > 0 && (
            <div className={cn("grid grid-cols-2 gap-2 sm:grid-cols-3", placed.length > 0 && "mt-4")}>
              {listed.map((table) => (
                <TableOption
                  key={table.id}
                  table={table}
                  checked={table.id === search.table}
                  className="flex flex-col rounded-lg border p-3"
                >
                  <span className="font-medium">{table.name}</span>
                  <span className="text-sm opacity-80">{seats(table)}</span>
                  {table.nextReservationAt && (
                    <span className="text-sm opacity-80">
                      {t("reservedAt", { at: clock(table.nextReservationAt) })}
                    </span>
                  )}
                </TableOption>
              ))}
            </div>
          )}
        </fieldset>
        <SubmitButton size="lg">{t("seat")}</SubmitButton>
      </ActionForm>
    </div>
  );
}

// 可以選的桌子：外觀是桌子，實際上是勾選框，所以鍵盤與螢幕閱讀器都能用。
function TableOption({
  table,
  checked,
  className,
  children,
}: {
  table: FloorTable;
  checked: boolean;
  className: string;
  children: ReactNode;
}) {
  return (
    <label
      className={cn(
        className,
        "cursor-pointer has-checked:border-primary has-checked:bg-primary has-checked:text-primary-foreground has-focus-visible:ring-3 has-focus-visible:ring-ring/50 has-disabled:cursor-not-allowed has-disabled:opacity-50",
      )}
    >
      <input
        type="checkbox"
        name="table"
        value={table.id}
        defaultChecked={checked && !table.visitId}
        disabled={table.visitId !== undefined}
        className="sr-only"
      />
      {children}
    </label>
  );
}
