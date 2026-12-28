import { getFormatter, getTranslations } from "next-intl/server";

import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { Field } from "@/components/forms/field";
import { load } from "@/lib/api/load";
import { apiVia } from "@/lib/auth/via";
import { clockFormat } from "@/lib/date";
import { titled } from "@/lib/page-title";
import { getTerminal } from "@/lib/pos";

import { seat } from "../actions";

export const generateMetadata = titled("Floor.seat");

// 入座。從訂位過來時，網址帶著訂位的 ID 與人數。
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

  return (
    <div className="flex max-w-lg flex-col gap-6">
      <h1 className="text-2xl font-semibold tracking-tight">{t(reservation ? "seatReservation" : "seat")}</h1>
      <ActionForm action={seat.bind(null, brand.slug, location.slug, reservation)} className="flex flex-col gap-6">
        <Field
          name="partySize"
          label={t("partySize")}
          type="number"
          min={1}
          max={50}
          defaultValue={Number(search.party) || 2}
          required
        />
        <fieldset>
          <legend className="mb-2 text-sm font-medium">{t("chooseTables")}</legend>
          <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
            {floor.tables.map((table) => (
              <label
                key={table.id}
                className="flex cursor-pointer flex-col rounded-lg border p-3 has-checked:border-primary has-checked:bg-primary has-checked:text-primary-foreground has-focus-visible:ring-3 has-focus-visible:ring-ring/50 has-disabled:cursor-not-allowed has-disabled:opacity-50"
              >
                <input
                  type="checkbox"
                  name="table"
                  value={table.id}
                  disabled={table.visitId !== undefined}
                  className="sr-only"
                />
                <span className="font-medium">{table.name}</span>
                <span className="text-sm opacity-80">
                  {table.visitId ? t("occupied") : t("capacity", { count: table.capacity })}
                </span>
                {table.nextReservationAt && (
                  <span className="text-sm opacity-80">
                    {t("reservedAt", {
                      at: format.dateTime(new Date(table.nextReservationAt), { ...clockFormat, timeZone: floor.timeZone }),
                    })}
                  </span>
                )}
              </label>
            ))}
          </div>
        </fieldset>
        <SubmitButton size="lg">{t("seat")}</SubmitButton>
      </ActionForm>
    </div>
  );
}
