import { KitchenBoard } from "@/features/kitchen/board";
import { load } from "@/lib/api/load";
import { apiVia } from "@/lib/auth/via";
import { titled } from "@/lib/page-title";
import { getTerminal } from "@/lib/pos";

export const generateMetadata = titled("Kitchen.title");

// 掛在廚房的畫面：只有要做的餐點，字大、一眼看得完。收錢和取消在「待出餐」與「現場」。
export default async function KitchenPage() {
  const { brand, location } = await getTerminal();
  const api = await apiVia("operator");
  const { timeZone, orders, stations } = await load(
    api.GET("/brands/{brand}/locations/{location}/orders", {
      params: { path: { brand: brand.slug, location: location.slug } },
    }),
    "/pos",
  );
  return (
    <KitchenBoard
      brand={brand.slug}
      location={location.slug}
      timeZone={timeZone}
      orders={orders}
      stations={stations}
      serverNow={new Date().getTime()}
    />
  );
}
