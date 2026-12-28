import { getTranslations } from "next-intl/server";
import { notFound } from "next/navigation";

import { LiveUpdates } from "@/components/live-updates";
import { NavLink } from "@/components/nav-link";
import { getBrand } from "@/lib/brand";

export default async function LocationLayout({
  children,
  params,
}: LayoutProps<"/[locale]/app/[brand]/[location]">) {
  const { brand: brandSlug, location: locationSlug } = await params;
  const [brand, t] = await Promise.all([getBrand(brandSlug), getTranslations("LocationNav")]);
  // 沒有權限的門市不會出現在 brand.locations，和不存在一樣顯示 404。
  const location = brand.locations.find((l) => l.slug === locationSlug);
  if (!location) {
    notFound();
  }
  const base = `/${brandSlug}/${locationSlug}`;

  return (
    <div className="flex flex-col gap-6">
      <LiveUpdates url={`${base}/live`} />
      <div className="flex flex-wrap items-center gap-x-6 gap-y-2">
        <p className="text-lg font-semibold">{location.name}</p>
        <nav aria-label={t("label", { name: location.name })} className="flex gap-1 overflow-x-auto">
          <NavLink href={base} segment={null}>
            {t("overview")}
          </NavLink>
          <NavLink href={`${base}/reservations`} segment="reservations">
            {t("reservations")}
          </NavLink>
          <NavLink href={`${base}/menu`} segment="menu">
            {t("menu")}
          </NavLink>
          <NavLink href={`${base}/floor-plan`} segment="floor-plan">
            {t("floorPlan")}
          </NavLink>
          <NavLink href={`${base}/team`} segment="team">
            {t("team")}
          </NavLink>
          <NavLink href={`${base}/settings`} segment="settings">
            {t("settings")}
          </NavLink>
        </nav>
      </div>
      {children}
    </div>
  );
}
