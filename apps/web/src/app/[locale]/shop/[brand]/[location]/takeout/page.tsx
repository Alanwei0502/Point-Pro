import { getFormatter, getTranslations } from "next-intl/server";

import { Field, nameInput } from "@/components/forms/field";
import { RefreshEvery } from "@/components/refresh-every";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { Ordering } from "@/features/ordering/ordering";
import { takeoutCart } from "@/features/ordering/takeout-cart";
import { guestApi } from "@/lib/api/guest";
import { load } from "@/lib/api/load";
import { clockFormat } from "@/lib/date";
import { titled } from "@/lib/page-title";
import { getShopMenu } from "@/lib/shop";

import { placeTakeout } from "./actions";

export const generateMetadata = titled("Takeout.title");

// 顧客在網站上點外帶：選餐點與今天的取餐時間，再用 LINE Pay 付款。
export default async function TakeoutPage({ params }: PageProps<"/[locale]/shop/[brand]/[location]/takeout">) {
  const { brand, location } = await params;
  const api = await guestApi();
  const [{ brandName, locationName, timeZone, times, orderingPause }, t, format] = await Promise.all([
    load(api.GET("/shops/{brand}/locations/{location}/takeout", { params: { path: { brand, location } } })),
    getTranslations("Takeout"),
    getFormatter(),
  ]);

  return (
    <main className="mx-auto flex w-full max-w-5xl flex-1 flex-col gap-8 px-4 py-10">
      <header>
        <p className="text-muted-foreground">
          {brandName} {locationName}
        </p>
        <h1 className="text-3xl font-semibold tracking-tight">{t("title")}</h1>
        {times.length > 0 && <p className="text-sm text-muted-foreground">{t("hint")}</p>}
      </header>
      {times.length === 0 ? (
        <p className="text-muted-foreground">{t("closedToday")}</p>
      ) : (
        <>
          {orderingPause && (
            <Alert>
              <AlertDescription>{t("paused", { time: orderingPause.localTime })}</AlertDescription>
            </Alert>
          )}
          <Ordering
            prepay
            menu={await getShopMenu(brand, location)}
            action={placeTakeout.bind(null, brand, location)}
            storageKey={takeoutCart(location)}
          >
            <Field name="pickupAt" label={t("pickupAt")}>
              <NativeSelect id="pickupAt" name="pickupAt" defaultValue="" required>
                {/* 選到的時間過了而消失時，瀏覽器會退回第一項。要退回這一項，不能默默換成別的時間。 */}
                <NativeSelectOption value="">{t("choosePickup")}</NativeSelectOption>
                {times.map(({ at, available }) => {
                  const time = format.dateTime(new Date(at), { ...clockFormat, timeZone });
                  return (
                    <NativeSelectOption key={at} value={at} disabled={!available}>
                      {available ? time : t("full", { time })}
                    </NativeSelectOption>
                  );
                })}
              </NativeSelect>
            </Field>
            <Field name="name" label={t("name")} autoComplete="name" {...nameInput} />
            <Field name="phone" label={t("phone")} type="tel" autoComplete="tel" pattern="[0-9+\(\) \-]{6,20}" required />
            <p className="text-xs text-muted-foreground">{t("privacy")}</p>
          </Ordering>
          <RefreshEvery seconds={60} />
        </>
      )}
    </main>
  );
}
