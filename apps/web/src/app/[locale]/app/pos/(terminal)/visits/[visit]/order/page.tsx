import { getTranslations } from "next-intl/server";

import { Ordering } from "@/features/ordering/ordering";
import { titled } from "@/lib/page-title";
import { getTerminal } from "@/lib/pos";
import { getShopMenu } from "@/lib/shop";

import { placeVisitOrder } from "../../../actions";

export const generateMetadata = titled("Visit.order");

export default async function VisitOrderPage({ params }: PageProps<"/[locale]/app/pos/visits/[visit]/order">) {
  const [{ brand, location }, { visit }, t] = await Promise.all([getTerminal(), params, getTranslations("Visit")]);
  return (
    <div className="flex max-w-3xl flex-col gap-6">
      <h1 className="text-2xl font-semibold tracking-tight">{t("order")}</h1>
      <Ordering
        menu={await getShopMenu(brand.slug, location.slug)}
        action={placeVisitOrder.bind(null, brand.slug, location.slug, visit)}
      />
    </div>
  );
}
