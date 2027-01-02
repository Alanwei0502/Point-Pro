import { getTranslations } from "next-intl/server";

import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { Field, nameInput } from "@/components/forms/field";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { guestApi } from "@/lib/api/guest";
import { load } from "@/lib/api/load";
import { titled } from "@/lib/page-title";

import { joinWaitlist } from "./actions";

// 只放在門口的 QR code，不讓搜尋引擎收錄：在家裡先排隊的話，叫號時人不在。
export const generateMetadata = titled("GuestWaitlist.title", { robots: { index: false } });

export default async function JoinWaitlistPage({ params }: PageProps<"/[locale]/shop/[brand]/[location]/waitlist">) {
  const { brand, location } = await params;
  const api = await guestApi();
  const [shop, t] = await Promise.all([
    load(api.GET("/shops/{brand}/locations/{location}/waitlist", { params: { path: { brand, location } } })),
    getTranslations("GuestWaitlist"),
  ]);

  return (
    <main className="mx-auto flex w-full max-w-lg flex-1 flex-col gap-8 px-4 py-10">
      <header className="flex flex-col gap-1">
        <p className="text-muted-foreground">
          {shop.brandName} {shop.locationName}
        </p>
        <h1 className="text-3xl font-semibold tracking-tight">{t("title")}</h1>
        <p className="text-muted-foreground">{shop.open ? t("waiting", { count: shop.waiting }) : t("unavailable")}</p>
      </header>
      {shop.open && (
        <ActionForm action={joinWaitlist.bind(null, brand, location)} withRequestId className="flex flex-col gap-4">
          <Field name="partySize" label={t("partySize")} hint={t("largeParty", { count: shop.maxPartySize })}>
            <NativeSelect id="partySize" name="partySize" defaultValue={2} aria-describedby="partySize-hint">
              {Array.from({ length: shop.maxPartySize }, (_, i) => i + 1).map((n) => (
                <NativeSelectOption key={n} value={n}>
                  {t("people", { count: n })}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          </Field>
          <Field name="name" label={t("name")} autoComplete="name" {...nameInput} />
          <Field name="phone" label={t("phone")} type="tel" autoComplete="tel" pattern="[0-9+\(\) \-]{6,20}" required />
          <p className="text-xs text-muted-foreground">{t("privacy")}</p>
          <SubmitButton size="lg">{t("join")}</SubmitButton>
        </ActionForm>
      )}
    </main>
  );
}
