import { getTranslations } from "next-intl/server";

import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { PartySize } from "@/features/seating/party-size";
import { TablePicker } from "@/features/seating/table-picker";
import { load } from "@/lib/api/load";
import { apiVia } from "@/lib/auth/via";
import { titled } from "@/lib/page-title";
import { getTerminal } from "@/lib/pos";

import { seat } from "../actions";

export const generateMetadata = titled("Floor.seat");

// 入座。從訂位過來時，網址帶著訂位的 ID、人數與保留的桌位；從候位過來時帶著候位的 ID 與人數；從座位圖過來時帶著桌位。
export default async function SeatPage({ searchParams }: PageProps<"/[locale]/app/pos/seat">) {
  const [{ brand, location }, search] = await Promise.all([getTerminal(), searchParams]);
  const one = (value: string | string[] | undefined) => (typeof value === "string" ? value : undefined);
  const from = { reservationId: one(search.reservation), waitlistId: one(search.waitlist) };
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
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-3">
      <h1 className="text-2xl font-semibold tracking-tight">{t(from.reservationId ? "seatReservation" : from.waitlistId ? "seatWaiting" : "seat")}</h1>
      <ActionForm action={seat.bind(null, brand.slug, location.slug, from)} className="flex flex-col gap-3">
        <PartySize initial={Number(search.party) || 2} />
        <TablePicker floor={floor} chosen={chosen} />
        {/* 座位圖比畫面高時（例如直拿的手機），按鈕仍然看得到。 */}
        <div className="sticky bottom-0 -mx-4 bg-background px-4 py-3">
          <SubmitButton size="lg" className="w-full text-base">
            {t("seat")}
          </SubmitButton>
        </div>
      </ActionForm>
    </div>
  );
}
