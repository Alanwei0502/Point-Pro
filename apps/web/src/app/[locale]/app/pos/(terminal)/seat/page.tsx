import { getTranslations } from "next-intl/server";

import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { Field } from "@/components/forms/field";
import { TablePicker } from "@/features/seating/table-picker";
import { load } from "@/lib/api/load";
import { apiVia } from "@/lib/auth/via";
import { titled } from "@/lib/page-title";
import { getTerminal } from "@/lib/pos";

import { seat } from "../actions";

export const generateMetadata = titled("Floor.seat");

// 入座。從訂位過來時，網址帶著訂位的 ID、人數與保留的桌位；從座位圖過來時帶著桌位。
export default async function SeatPage({ searchParams }: PageProps<"/[locale]/app/pos/seat">) {
  const [{ brand, location }, search] = await Promise.all([getTerminal(), searchParams]);
  const reservation = typeof search.reservation === "string" ? search.reservation : undefined;
  const chosen = [search.table ?? []].flat();
  const api = await apiVia("operator");
  const [floor, t] = await Promise.all([
    load(
      api.GET("/brands/{brand}/locations/{location}/floor", {
        params: { path: { brand: brand.slug, location: location.slug } },
      }),
      "/pos",
    ),
    getTranslations("Floor"),
  ]);

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-6">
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
        <TablePicker floor={floor} chosen={chosen} />
        <SubmitButton size="lg">{t("seat")}</SubmitButton>
      </ActionForm>
    </div>
  );
}
