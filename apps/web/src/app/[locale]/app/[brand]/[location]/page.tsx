import { getTranslations } from "next-intl/server";
import { notFound } from "next/navigation";

import { getBrand } from "@/lib/brand";

export default async function LocationPage({ params }: PageProps<"/[locale]/app/[brand]/[location]">) {
  const { brand: brandSlug, location: locationSlug } = await params;
  const [brand, t] = await Promise.all([getBrand(brandSlug), getTranslations("LocationHome")]);
  const location = brand.locations.find((l) => l.slug === locationSlug);
  if (!location) {
    notFound();
  }

  return (
    <div className="flex flex-col gap-2">
      <h1 className="text-2xl font-semibold tracking-tight">{location.name}</h1>
      <p className="text-muted-foreground">{t("empty")}</p>
    </div>
  );
}
