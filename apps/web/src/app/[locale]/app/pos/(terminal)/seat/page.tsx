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
    <div data-fill="lg" className="flex flex-1 flex-col lg:min-h-0">
      <ActionForm action={seat.bind(null, brand.slug, location.slug, from)} className="flex flex-1 flex-col gap-2 lg:min-h-0">
        {/* 手機上座位圖比畫面高，按鈕固定在下方；平板以上和人數排在同一列。 */}
        <div className="contents md:flex md:items-center md:gap-6">
          <h1 className="text-2xl font-bold">{t(from.reservationId ? "seatReservation" : from.waitlistId ? "seatWaiting" : "seat")}</h1>
          <PartySize initial={Number(search.party) || 2} />
          <div className="sticky bottom-0 order-last -mx-2 bg-background p-2 md:static md:order-none md:m-0 md:ml-auto md:p-0">
            <SubmitButton size="lg" className="w-full text-2xl font-semibold md:w-56">
              {t("seat")}
            </SubmitButton>
          </div>
        </div>
        <TablePicker floor={floor} chosen={chosen} />
      </ActionForm>
    </div>
  );
}
