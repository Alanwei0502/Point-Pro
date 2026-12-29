import type { Metadata } from "next";
import { getFormatter, getTranslations } from "next-intl/server";

import { CategoryNav, categoryAnchor } from "@/components/category-nav";
import { MenuImage } from "@/components/menu-image";
import { Badge } from "@/components/ui/badge";
import { twd } from "@/lib/money";
import { getPublicMenu, UNKNOWN } from "@/lib/shop";

type Props = PageProps<"/[locale]/shop/[brand]/[location]/menu">;

// 整頁都快取（ISR）：第一位顧客打開之後，其他人直接拿到產生好的頁面。
export function generateStaticParams() {
  return [{ brand: UNKNOWN, location: UNKNOWN }];
}

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const { brand, location } = await params;
  const menu = await getPublicMenu(brand, location);
  return { title: `${menu.brandName} ${menu.locationName}` };
}

export default async function ShopMenuPage({ params }: Props) {
  const { brand, location } = await params;
  const [menu, t, format] = await Promise.all([
    getPublicMenu(brand, location),
    getTranslations("Shop"),
    getFormatter(),
  ]);
  const soldOut = new Set(menu.soldOutItemIds);

  return (
    <main className="mx-auto flex w-full max-w-3xl flex-1 flex-col gap-8 px-4 py-10">
      <header>
        <p className="text-muted-foreground">{menu.brandName}</p>
        <h1 className="text-3xl font-semibold tracking-tight">{menu.locationName}</h1>
      </header>
      {menu.categories.length === 0 && <p className="text-muted-foreground">{t("emptyMenu")}</p>}
      <CategoryNav categories={menu.categories} />
      {menu.categories.map((c) => (
        <section key={c.id} {...categoryAnchor(c)}>
          <h2 className="text-xl font-semibold">{c.name}</h2>
          <ul className="grid gap-3 sm:grid-cols-2">
            {c.items.map((item) => (
              <li key={item.id} className="flex gap-3 rounded-lg border p-3">
                <MenuImage src={item.imageUrl} className="size-20" />
                <div className="flex min-w-0 flex-col gap-1">
                  <p className="font-medium">
                    {item.name} {soldOut.has(item.id) && <Badge variant="secondary">{t("soldOut")}</Badge>}
                  </p>
                  {item.description && (
                    <p className="text-sm whitespace-pre-line text-muted-foreground">{item.description}</p>
                  )}
                  <p className="mt-auto text-sm">{format.number(item.price, twd)}</p>
                </div>
              </li>
            ))}
          </ul>
        </section>
      ))}
    </main>
  );
}
