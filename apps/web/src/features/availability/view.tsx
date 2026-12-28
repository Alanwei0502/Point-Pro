import { getTranslations } from "next-intl/server";

import { CategoryNav, categoryAnchor } from "@/components/category-nav";
import { MenuImage } from "@/components/menu-image";
import { load } from "@/lib/api/load";
import { apiVia, loginPath, type Via } from "@/lib/auth/via";

import { setAvailability } from "./actions";
import { AvailabilitySelect } from "./select";

type Props = { via: Via; brand: string; location: string };

export async function AvailabilityView({ via, brand, location }: Props) {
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
    <div className="flex flex-col gap-8">
      <div className="flex flex-col gap-1">
        <h1 className="text-2xl font-semibold tracking-tight">{t("title")}</h1>
        <p className="text-muted-foreground">{t("hint")}</p>
      </div>
      {filled.length === 0 && <p className="text-muted-foreground">{t("empty")}</p>}
      <CategoryNav categories={filled} />
      {filled.map((c) => (
        <section key={c.id} {...categoryAnchor(c)}>
          <h2 className="text-lg font-semibold">{c.name}</h2>
          <ul className="divide-y rounded-lg border">
            {c.items.map((item) => (
              <li key={item.id} className="flex items-center gap-3 p-3">
                <MenuImage src={item.imageUrl} className="size-10" />
                <span className="mr-auto">{item.name}</span>
                <AvailabilitySelect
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
