import { cn } from "cn";
import { getTranslations } from "next-intl/server";
import type { ReactNode } from "react";

import { CategoryNav, categoryAnchor } from "@/components/category-nav";
import { MenuImage } from "@/components/menu-image";
import { load } from "@/lib/api/load";
import { apiVia, loginPath, type Via } from "@/lib/auth/via";

import { setAvailability } from "./actions";
import { AvailabilityPicker } from "./picker";

// action 放在標題旁邊。
type Props = { via: Via; brand: string; location: string; action?: ReactNode };

export async function AvailabilityView({ via, brand, location, action }: Props) {
  const api = await apiVia(via);
  const [{ categories }, availability, t] = await Promise.all([
    load(api.GET("/brands/{brand}/menu", { params: { path: { brand } } }), loginPath(via)),
    load(
      api.GET("/brands/{brand}/locations/{location}/availability", {
        params: { path: { brand, location } },
      }),
      loginPath(via),
    ),
    getTranslations("Availability"),
  ]);
  const filled = categories.filter((c) => c.items.length > 0);
  const current = new Map(availability.map((a) => [a.itemId, a.availability]));

  return (
    <div className="flex flex-col gap-8 pos:gap-2">
      <div className="flex flex-col gap-1 pos:flex-row pos:flex-wrap pos:items-center pos:gap-x-4">
        <h1 className="text-2xl font-semibold tracking-tight pos:font-bold">{t("title")}</h1>
        <p className="text-muted-foreground pos:text-lg">{t("hint")}</p>
        {action && <div className="ml-auto">{action}</div>}
      </div>
      {filled.length === 0 && <p className="text-muted-foreground pos:text-lg">{t("empty")}</p>}
      <CategoryNav categories={filled} />
      {filled.map((c) => (
        <section key={c.id} {...categoryAnchor(c)}>
          <h2 className="text-lg font-semibold">{c.name}</h2>
          <ul className="divide-y rounded-lg border pos:grid pos:grid-cols-[repeat(auto-fill,minmax(min(100%,22rem),1fr))] pos:gap-1.5 pos:divide-y-0 pos:border-0">
            {c.items.map((item) => (
              <li key={item.id} className="flex items-center gap-3 p-3 pos:gap-2 pos:rounded-lg pos:border pos:py-1 pos:pr-1">
                <MenuImage src={item.imageUrl} className={cn("size-10", !item.imageUrl && "pos:hidden")} />
                <span className="mr-auto min-w-0 pos:text-xl/6 pos:font-semibold pos:text-pretty">{item.name}</span>
                <AvailabilityPicker
                  label={t("of", { name: item.name })}
                  value={current.get(item.id) ?? "available"}
                  save={setAvailability.bind(null, via, brand, location, item.id)}
                />
              </li>
            ))}
          </ul>
        </section>
      ))}
    </div>
  );
}
