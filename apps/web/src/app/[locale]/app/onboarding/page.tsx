import { getTranslations } from "next-intl/server";

import { AccountMenu } from "@/components/account-menu";
import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { Field, nameInput, slugInput } from "@/components/forms/field";
import { env } from "@/lib/env";
import { getMe } from "@/lib/brand";
import { titled } from "@/lib/page-title";

import { createBrand } from "./actions";

export const generateMetadata = titled("Onboarding.title");

export default async function OnboardingPage() {
  const [t] = await Promise.all([getTranslations("Onboarding"), getMe()]);

  return (
    <main className="mx-auto flex w-full max-w-lg flex-1 flex-col gap-8 px-4 py-12">
      <div className="self-end">
        <AccountMenu />
      </div>
      <div className="flex flex-col gap-2">
        <h1 className="text-2xl font-semibold tracking-tight">{t("title")}</h1>
        <p className="text-muted-foreground">{t("subtitle")}</p>
      </div>
      <ActionForm action={createBrand} className="flex flex-col gap-8">
        <fieldset className="flex flex-col gap-4">
          <legend className="mb-3 font-medium">{t("brand")}</legend>
          <Field name="name" label={t("brandName")} {...nameInput} />
          <Field
            name="slug"
            label={t("slug")}
            hint={t("brandSlugHint", { domain: env.rootDomain })}
            {...slugInput}
          />
        </fieldset>
        <fieldset className="flex flex-col gap-4">
          <legend className="mb-3 font-medium">{t("location")}</legend>
          <Field name="locationName" label={t("locationName")} {...nameInput} />
          <Field name="locationSlug" label={t("slug")} hint={t("locationSlugHint")} {...slugInput} />
        </fieldset>
        <fieldset className="flex flex-col gap-4">
          <legend className="mb-3 font-medium">{t("you")}</legend>
          <Field name="displayName" label={t("displayName")} hint={t("displayNameHint")} {...nameInput} />
        </fieldset>
        <SubmitButton size="lg">{t("submit")}</SubmitButton>
      </ActionForm>
    </main>
  );
}
