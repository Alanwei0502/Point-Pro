import { getTranslations } from "next-intl/server";
import { notFound } from "next/navigation";

import { getBrand } from "@/lib/brand";
import { titled } from "@/lib/page-title";

import { ExportForm } from "./export-form";

export const generateMetadata = titled("Export.title");

export default async function ExportPage({ params, searchParams }: PageProps<"/[locale]/app/[brand]/export">) {
  const [{ brand: slug }, { error }] = await Promise.all([params, searchParams]);
  const [brand, t] = await Promise.all([getBrand(slug), getTranslations("Export")]);
  if (brand.role !== "admin") {
    notFound();
  }
  return (
    <div className="flex flex-col gap-6">
      <div className="flex max-w-2xl flex-col gap-2">
        <h1 className="text-2xl font-semibold tracking-tight">{t("title")}</h1>
        <p className="text-sm">{t("hint")}</p>
        <p className="text-sm">{t("format")}</p>
        <p className="text-sm">{t("privacy")}</p>
        <p className="text-sm text-muted-foreground">{t("excluded")}</p>
      </div>
      <ExportForm action={`/${slug}/export/file`} error={typeof error === "string" ? error : undefined} />
    </div>
  );
}
