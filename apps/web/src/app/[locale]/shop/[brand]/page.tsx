import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";

import { ButtonLink } from "@/components/button-link";
import { getShop } from "@/lib/shop";

type Props = PageProps<"/[locale]/shop/[brand]">;

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const shop = await getShop((await params).brand);
  return { title: shop.name };
}

export default async function ShopPage({ params }: Props) {
  const [shop, t] = await Promise.all([getShop((await params).brand), getTranslations("Shop")]);

  return (
    <main className="mx-auto flex w-full max-w-3xl flex-1 flex-col gap-6 px-4 py-10">
      <h1 className="text-3xl font-semibold tracking-tight">{shop.name}</h1>
      <h2 className="text-muted-foreground">{t("chooseLocation")}</h2>
      <ul className="flex flex-col divide-y rounded-lg border">
        {shop.locations.map((l) => (
          <li key={l.slug} className="flex items-center justify-between gap-4 p-4">
            <span className="font-medium">{l.name}</span>
            <span className="flex flex-wrap justify-end gap-2">
              <ButtonLink href={`/${l.slug}/menu`} variant="outline">
                {t("menu")}
              </ButtonLink>
              {l.takeout && (
                <ButtonLink href={`/${l.slug}/takeout`} variant="outline">
                  {t("takeout")}
                </ButtonLink>
              )}
              <ButtonLink href={`/${l.slug}/book`}>
                {t("book")}
              </ButtonLink>
            </span>
          </li>
        ))}
      </ul>
    </main>
  );
}
