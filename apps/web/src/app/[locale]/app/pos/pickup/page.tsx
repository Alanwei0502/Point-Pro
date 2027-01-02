import { getTranslations } from "next-intl/server";
import { redirect } from "next/navigation";

import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { LiveUpdates } from "@/components/live-updates";
import { PickupBoard } from "@/features/pickup-board/board";
import { load } from "@/lib/api/load";
import { apiVia } from "@/lib/auth/via";
import { titled } from "@/lib/page-title";
import { callsOf } from "@/lib/pickup-board";
import { getTerminal } from "@/lib/pos";

import { endOperator } from "../actions";

export const generateMetadata = titled("PickupBoard.title");

// 面向客人的畫面，所以不在 (terminal) 裡：沒有頁首的操作，也不會因為沒有人碰而鎖定。
// 離開時結束操作，要輸入 PIN 才能做別的事。
export default async function PickupBoardPage() {
  const { brand, location, pickupBoard } = await getTerminal();
  if (!pickupBoard) {
    redirect("/pos/orders");
  }
  const [api, t] = await Promise.all([apiVia("operator"), getTranslations("PickupBoard")]);
  const { orders } = await load(
    api.GET("/brands/{brand}/locations/{location}/orders", {
      params: { path: { brand: brand.slug, location: location.slug } },
    }),
    "/pos",
  );
  return (
    <>
      <LiveUpdates url="/pos/live" className="w-full px-4 pt-4" />
      <PickupBoard
        calls={callsOf(orders)}
        serverNow={new Date().getTime()}
        leave={
          <ActionForm action={endOperator}>
            <SubmitButton variant="outline" size="lg">
              {t("leave")}
            </SubmitButton>
          </ActionForm>
        }
      />
    </>
  );
}
