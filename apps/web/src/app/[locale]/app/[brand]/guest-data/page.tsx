import { getTranslations } from "next-intl/server";
import { notFound } from "next/navigation";

import { getBrand } from "@/lib/brand";
import { titled } from "@/lib/page-title";

import { GuestData } from "./guest-data";

export const generateMetadata = titled("GuestData.title");

// 顧客要求查詢或刪除自己的個資時使用。
export default async function GuestDataPage({ params }: PageProps<"/[locale]/app/[brand]/guest-data">) {
  const { brand: slug } = await params;
  const [brand, t] = await Promise.all([getBrand(slug), getTranslations("GuestData")]);
  if (brand.role !== "admin") {
    notFound();
  }
  return (
    <div className="flex flex-col gap-6">
      <div className="flex max-w-2xl flex-col gap-2">
        <h1 className="text-2xl font-semibold tracking-tight">{t("title")}</h1>
        <p className="text-sm">{t("hint")}</p>
        <p className="text-sm text-muted-foreground">{t("deadline")}</p>
        <p className="text-sm text-muted-foreground">{t("limits")}</p>
      </div>
      <GuestData brand={slug} />
    </div>
  );
}
