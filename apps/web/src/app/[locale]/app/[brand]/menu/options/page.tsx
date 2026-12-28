import { ArrowLeftIcon, PlusIcon } from "lucide-react";
import { getFormatter, getTranslations } from "next-intl/server";
import { notFound } from "next/navigation";

import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { FormDialog } from "@/components/forms/form-dialog";
import { Link } from "@/components/link";
import { Badge } from "@/components/ui/badge";
import { getBrand } from "@/lib/brand";
import { twd } from "@/lib/money";
import { titled } from "@/lib/page-title";

import { createPreset, deletePreset, savePreset } from "../actions";
import { getPresets } from "../presets";
import { PresetFields } from "./preset-fields";

export const generateMetadata = titled("OptionPresets.title");

export default async function OptionPresetsPage({ params }: PageProps<"/[locale]/app/[brand]/menu/options">) {
  const { brand: slug } = await params;
  const brand = await getBrand(slug);
  if (brand.role !== "admin") {
    notFound();
  }
  const [{ presets, examples }, t, format] = await Promise.all([
    getPresets(slug),
    getTranslations(),
    getFormatter(),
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
        <h1 className="text-2xl font-semibold tracking-tight">{t("OptionPresets.title")}</h1>
        <FormDialog
          trigger={t("OptionPresets.add")}
          title={t("OptionPresets.add")}
          submit={t("Common.save")}
          action={savePreset.bind(null, slug, null)}
          className="sm:max-w-lg"
        >
          <PresetFields />
        </FormDialog>
      </div>
      <p className="text-sm text-muted-foreground">{t("OptionPresets.hint")}</p>

      {presets.length === 0 ? (
        <p className="text-muted-foreground">{t("OptionPresets.empty")}</p>
      ) : (
        <ul className="divide-y rounded-lg border">
          {presets.map((preset) => (
            <li key={preset.id} className="flex items-start gap-1 p-3">
              <div className="mr-auto flex min-w-0 flex-col gap-2">
                <p className="font-medium">
                  {preset.name}{" "}
                  <span className="text-sm font-normal text-muted-foreground">
                    {preset.minSelect === 1 && preset.maxSelect === 1
                      ? t("Ordering.chooseOne")
                      : t("Ordering.chooseRange", { min: preset.minSelect, max: preset.maxSelect })}
                  </span>
                </p>
                <ul className="flex flex-wrap gap-1.5">
                  {preset.options.map((option, i) => (
                    <li key={i} className="max-w-full">
                      <Badge variant="secondary" className="max-w-full">
                        <span className="truncate">{option.name}</span>
                        {option.priceDelta > 0 && <span>+{format.number(option.priceDelta, twd)}</span>}
                      </Badge>
                    </li>
                  ))}
                </ul>
              </div>
              <FormDialog
                trigger={t("Common.edit")}
                triggerProps={{ variant: "ghost", size: "sm" }}
                title={t("OptionPresets.edit")}
                submit={t("Common.save")}
                subject={preset.name}
                action={savePreset.bind(null, slug, preset.id)}
                className="sm:max-w-lg"
              >
                <PresetFields initial={preset} />
              </FormDialog>
              <FormDialog
                trigger={t("Common.delete")}
                triggerProps={{ variant: "ghost", size: "sm" }}
                title={t("OptionPresets.delete")}
                submit={t("Common.delete")}
                submitProps={{ variant: "destructive" }}
                subject={preset.name}
                action={deletePreset.bind(null, slug, preset.id)}
              >
                <p className="text-sm">{t("Common.deleteConfirm", { name: preset.name })}</p>
              </FormDialog>
            </li>
          ))}
        </ul>
      )}

      {examples.length > 0 && (
        <section className="flex flex-col gap-2">
          <h2 className="font-medium">{t("OptionPresets.examples")}</h2>
          <p className="text-sm text-muted-foreground">{t("OptionPresets.examplesHint")}</p>
          <div className="flex flex-wrap gap-2">
            {examples.map((example) => (
              <ActionForm key={example.name} action={createPreset.bind(null, slug, example)}>
                <SubmitButton variant="outline" size="sm">
                  <PlusIcon aria-hidden />
                  {example.name}
                </SubmitButton>
              </ActionForm>
            ))}
          </div>
        </section>
      )}
    </div>
  );
}
