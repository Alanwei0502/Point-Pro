import { getTranslations } from "next-intl/server";

import { Field, nameInput } from "@/components/forms/field";
import { Ordering } from "@/features/ordering/ordering";
import { titled } from "@/lib/page-title";
import { getTerminal } from "@/lib/pos";
import { getShopMenu } from "@/lib/shop";

import { placeTakeoutOrder } from "../actions";

export const generateMetadata = titled("Orders.newTakeout");

export default async function TakeoutPage() {
  const [{ brand, location }, t] = await Promise.all([getTerminal(), getTranslations("Orders")]);
  return (
    <Ordering
      staff
      heading={<h1 className="min-w-0 truncate text-2xl font-bold">{t("newTakeout")}</h1>}
      cartTitle={t("newTakeout")}
      menu={await getShopMenu(brand.slug, location.slug)}
      action={placeTakeoutOrder.bind(null, brand.slug, location.slug)}
    >
      <Field name="customerName" label={t("customerName")} autoComplete="off" {...nameInput} />
    </Ordering>
  );
}
