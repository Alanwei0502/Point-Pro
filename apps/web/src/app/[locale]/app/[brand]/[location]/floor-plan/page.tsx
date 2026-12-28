import { getTranslations } from "next-intl/server";

import { ButtonLink } from "@/components/button-link";
import { load } from "@/lib/api/load";
import { sessionApi } from "@/lib/auth/session";
import { titled } from "@/lib/page-title";

import { Editor } from "./editor";

export const generateMetadata = titled("FloorPlan.title");

export default async function FloorPlanPage({ params }: PageProps<"/[locale]/app/[brand]/[location]/floor-plan">) {
  const { brand, location } = await params;
  const path = { params: { path: { brand, location } } };
  const api = await sessionApi();
  const [plan, tables, t] = await Promise.all([
    load(api.GET("/brands/{brand}/locations/{location}/floor-plan", path)),
    load(api.GET("/brands/{brand}/locations/{location}/tables", path)),
    getTranslations("FloorPlan"),
  ]);

  return (
    <div className="flex flex-col gap-4">
      <div>
        <h1 className="text-2xl font-semibold tracking-tight">{t("title")}</h1>
        <p className="text-sm text-muted-foreground">{t("hint")}</p>
      </div>
      {tables.length === 0 ? (
        <div className="flex flex-col items-start gap-3">
          <p className="text-muted-foreground">{t("noTables")}</p>
          <ButtonLink href={`/${brand}/${location}/settings`}>{t("goToSettings")}</ButtonLink>
        </div>
      ) : (
        <Editor brand={brand} location={location} plan={plan} tables={tables} />
      )}
    </div>
  );
}
