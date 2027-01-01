import { ArrowLeftIcon } from "lucide-react";
import { getTranslations } from "next-intl/server";
import { notFound } from "next/navigation";

import { Field, nameInput } from "@/components/forms/field";
import { FormDialog } from "@/components/forms/form-dialog";
import { Link } from "@/components/link";
import { load } from "@/lib/api/load";
import { sessionApi } from "@/lib/auth/session";
import { getBrand } from "@/lib/brand";
import { titled } from "@/lib/page-title";

import { deleteStation, saveStation } from "../actions";

export const generateMetadata = titled("Stations.title");

export default async function StationsPage({ params }: PageProps<"/[locale]/app/[brand]/menu/stations">) {
  const { brand: slug } = await params;
  const brand = await getBrand(slug);
  if (brand.role !== "admin") {
    notFound();
  }
  const api = await sessionApi();
  const path = { params: { path: { brand: slug } } };
  const [stations, { categories }, t] = await Promise.all([
    load(api.GET("/brands/{brand}/stations", path)),
    load(api.GET("/brands/{brand}/menu", path)),
    getTranslations(),
  ]);

  return (
    <div className="mx-auto flex max-w-3xl flex-col gap-6">
      <Link
        href={`/${slug}/menu`}
        className="flex items-center gap-1 self-start text-sm text-muted-foreground hover:text-foreground"
      >
        <ArrowLeftIcon aria-hidden className="size-4" />
        {t("Menu.title")}
      </Link>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-2xl font-semibold tracking-tight">{t("Stations.title")}</h1>
        <FormDialog
          trigger={t("Stations.add")}
          title={t("Stations.add")}
          submit={t("Common.save")}
          action={saveStation.bind(null, slug, null)}
        >
          <Field name="name" label={t("Stations.name")} hint={t("Stations.nameHint")} {...nameInput} />
        </FormDialog>
      </div>
      <p className="text-sm text-muted-foreground">{t("Stations.hint")}</p>
      {stations.length === 0 ? (
        <p className="text-muted-foreground">{t("Stations.empty")}</p>
      ) : (
        <ul className="divide-y rounded-lg border">
          {stations.map((station) => {
            const names = categories.filter((c) => c.stationId === station.id).map((c) => c.name);
            return (
              <li key={station.id} className="flex items-center gap-1 p-3">
                <div className="mr-auto min-w-0">
                  <p className="font-medium break-words">{station.name}</p>
                  <p className="text-sm text-muted-foreground">
                    {names.length > 0 ? names.join("、") : t("Stations.noCategories")}
                  </p>
                </div>
                <FormDialog
                  trigger={t("Common.edit")}
                  triggerProps={{ variant: "ghost", size: "sm" }}
                  title={t("Stations.edit")}
                  submit={t("Common.save")}
                  subject={station.name}
                  action={saveStation.bind(null, slug, station.id)}
                >
                  <Field name="name" label={t("Stations.name")} defaultValue={station.name} {...nameInput} />
                </FormDialog>
                <FormDialog
                  trigger={t("Common.delete")}
                  triggerProps={{ variant: "ghost", size: "sm" }}
                  title={t("Stations.delete")}
                  submit={t("Common.delete")}
                  submitProps={{ variant: "destructive" }}
                  subject={station.name}
                  action={deleteStation.bind(null, slug, station.id)}
                >
                  <p className="text-sm">{t("Stations.deleteConfirm", { name: station.name })}</p>
                </FormDialog>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
