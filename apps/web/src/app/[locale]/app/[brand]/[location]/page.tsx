import { getTranslations } from "next-intl/server";

import { ButtonLink } from "@/components/button-link";
import { ExportForm } from "@/features/sales/export-form";
import { Sales } from "@/features/sales/sales";
import { SetupChecklist } from "@/features/setup/checklist";
import { load } from "@/lib/api/load";
import { sessionApi } from "@/lib/auth/session";
import { titled } from "@/lib/page-title";
import { parsePeriod } from "@/lib/sales";
import { shopUrl } from "@/lib/shop-url";

export const generateMetadata = titled("LocationNav.overview");

export default async function LocationPage({ params, searchParams }: PageProps<"/[locale]/app/[brand]/[location]">) {
  const [{ brand, location }, { days, from, until, exportError }, t] = await Promise.all([params, searchParams, getTranslations("LocationHome")]);
  const period = parsePeriod(days);
  const api = await sessionApi();
  const [sales, setup] = await Promise.all([
    load(
      api.GET("/brands/{brand}/locations/{location}/sales", {
        params: { path: { brand, location }, query: { days: period } },
      }),
    ),
    load(api.GET("/brands/{brand}/locations/{location}/setup", { params: { path: { brand, location } } })),
  ]);
  const links = [
    { label: t("guestMenu"), url: shopUrl(brand, `/${location}/menu`) },
    { label: t("guestBooking"), url: shopUrl(brand, `/${location}/book`) },
  ];

  return (
    <div className="flex flex-col gap-6">
      <h1 className="text-2xl font-semibold tracking-tight">{t("title")}</h1>
      <SetupChecklist brand={brand} location={location} missing={setup.missing} />
      <Sales sales={sales} period={period} href={`/${brand}/${location}`} />
      <ExportForm
        action={`/${brand}/${location}/sales/export`}
        today={sales.days[sales.days.length - 1].date}
        from={single(from)}
        until={single(until)}
        error={single(exportError)}
      />
      <ButtonLink href={`/${brand}/${location}/cash`} variant="outline" className="self-start">
        {t("cash")}
      </ButtonLink>
      <div className="flex flex-col gap-2 border-t pt-6">
        {links.map(({ label, url }) => (
          <p key={url} className="text-muted-foreground">
            {label}{" "}
            <a href={url} target="_blank" rel="noreferrer" className="break-all text-foreground underline underline-offset-4">
              {url}
            </a>
          </p>
        ))}
      </div>
    </div>
  );
}

const single = (value: string | string[] | undefined) => (typeof value === "string" ? value : undefined);
