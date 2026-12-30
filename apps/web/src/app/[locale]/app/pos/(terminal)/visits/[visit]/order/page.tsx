import { ArrowLeft } from "lucide-react";
import { getTranslations } from "next-intl/server";

import { ButtonLink } from "@/components/button-link";
import { Ordering } from "@/features/ordering/ordering";
import { load } from "@/lib/api/load";
import { apiVia } from "@/lib/auth/via";
import { titled } from "@/lib/page-title";
import { getTerminal } from "@/lib/pos";
import { getShopMenu } from "@/lib/shop";

import { placeVisitOrder } from "../../../actions";

export const generateMetadata = titled("Visit.order");

export default async function VisitOrderPage({ params }: PageProps<"/[locale]/app/pos/visits/[visit]/order">) {
  const [{ brand, location }, { visit: id }, t] = await Promise.all([getTerminal(), params, getTranslations("Visit")]);
  const api = await apiVia("operator");
  const [menu, visit] = await Promise.all([
    getShopMenu(brand.slug, location.slug),
    load(
      api.GET("/brands/{brand}/locations/{location}/visits/{visit}", {
        params: { path: { brand: brand.slug, location: location.slug, visit: id } },
      }),
      "/pos",
    ),
  ]);
  const tables = visit.tables.join("、");

  return (
    <div className="flex flex-col gap-3">
      <div className="flex items-center gap-2">
        <ButtonLink href={`/pos/visits/${id}`} variant="ghost" size="icon" aria-label={t("backTo", { tables })}>
          <ArrowLeft aria-hidden />
        </ButtonLink>
        <h1 className="text-xl font-semibold tracking-tight">{t("orderFor", { tables })}</h1>
      </div>
      <Ordering
        staff
        cartTitle={tables}
        menu={menu}
        action={placeVisitOrder.bind(null, brand.slug, location.slug, id)}
      />
    </div>
  );
}
