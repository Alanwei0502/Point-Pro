import type { Metadata } from "next";
import { getFormatter, getLocale, getTranslations } from "next-intl/server";

import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { Field, nameInput } from "@/components/forms/field";
import { Button } from "@/components/ui/button";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { Textarea } from "@/components/ui/textarea";
import { guestApi } from "@/lib/api/guest";
import { load } from "@/lib/api/load";
import { calendarDate, clockFormat, dayFormat, parseDate } from "@/lib/date";

import { book } from "./actions";

type Props = PageProps<"/[locale]/shop/[brand]/[location]/book">;

const MAX_PARTY = 12;

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations("Booking");
  return { title: t("title") };
}

export default async function BookPage({ params, searchParams }: Props) {
  const [{ brand, location }, search] = await Promise.all([params, searchParams]);
  const asked = Number(search.party);
  const partySize = Number.isInteger(asked) && asked >= 1 && asked <= MAX_PARTY ? asked : 2;
  const api = await guestApi();
  const [day, t, format, locale] = await Promise.all([
    load(
      api.GET("/shops/{brand}/locations/{location}/booking", {
        params: { path: { brand, location }, query: { partySize, date: parseDate(search.date) } },
      }),
    ),
    getTranslations("Booking"),
    getFormatter(),
    getLocale(),
  ]);
  const open = day.slots.some((s) => s.available);

  return (
    <main className="mx-auto flex w-full max-w-3xl flex-1 flex-col gap-8 px-4 py-10">
      <header>
        <p className="text-muted-foreground">
          {day.brandName} {day.locationName}
        </p>
        <h1 className="text-3xl font-semibold tracking-tight">{t("title")}</h1>
      </header>

      {/* 條件放在網址上：可以分享，重新整理也不會不見。 */}
      <form className="flex flex-wrap items-end gap-3">
        <Field name="party" label={t("partySize")}>
          <NativeSelect id="party" name="party" key={partySize} defaultValue={partySize}>
            {Array.from({ length: day.maxPartySize }, (_, i) => i + 1).map((n) => (
              <NativeSelectOption key={n} value={n}>
                {t("people", { count: n })}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        </Field>
        <Field
          key={day.date}
          name="date"
          label={t("date")}
          type="date"
          min={day.firstDate}
          max={day.lastDate}
          defaultValue={day.date}
          required
        />
        <Button type="submit" variant="outline">
          {t("search")}
        </Button>
      </form>
      <p className="-mt-4 text-sm text-muted-foreground">{t("largeParty", { count: day.maxPartySize })}</p>

      <section className="flex flex-col gap-4">
        <h2 className="text-xl font-semibold">{format.dateTime(calendarDate(day.date), dayFormat)}</h2>
        {!open ? (
          <p className="text-muted-foreground">{t("noSlots")}</p>
        ) : (
          <ActionForm
            key={`${day.date}/${partySize}`}
            action={book.bind(null, { brand, location, partySize, locale })}
            withRequestId
            className="flex flex-col gap-4"
          >
            <fieldset>
              <legend className="mb-1.5 text-sm font-medium">{t("time")}</legend>
              <div className="grid grid-cols-3 gap-2 sm:grid-cols-6">
                {day.slots.map((s) => (
                  <label
                    key={s.startsAt}
                    className="flex cursor-pointer items-center justify-center rounded-lg border py-2 text-sm has-checked:border-primary has-checked:bg-primary has-checked:text-primary-foreground has-focus-visible:ring-3 has-focus-visible:ring-ring/50 has-disabled:cursor-not-allowed has-disabled:text-muted-foreground has-disabled:line-through has-disabled:opacity-50"
                  >
                    <input
                      type="radio"
                      name="startsAt"
                      value={s.startsAt}
                      disabled={!s.available}
                      required
                      className="sr-only"
                    />
                    {format.dateTime(new Date(s.startsAt), { ...clockFormat, timeZone: day.timeZone })}
                  </label>
                ))}
              </div>
              {!day.slots.every((s) => s.available) && (
                <p className="mt-1.5 text-sm text-muted-foreground">{t("unavailableSlots")}</p>
              )}
            </fieldset>
            <Field name="name" label={t("name")} autoComplete="name" {...nameInput} />
            <Field name="phone" label={t("phone")} type="tel" autoComplete="tel" pattern="[0-9+\(\) \-]{6,20}" required />
            <Field
              name="email"
              label={t("email")}
              hint={t("emailHint")}
              type="email"
              autoComplete="email"
              maxLength={254}
              required
            />
            <Field name="note" label={t("note")}>
              <Textarea id="note" name="note" maxLength={300} />
            </Field>
            <p className="text-xs text-muted-foreground">{t("privacy")}</p>
            <SubmitButton size="lg">{t("submit")}</SubmitButton>
          </ActionForm>
        )}
      </section>
    </main>
  );
}
