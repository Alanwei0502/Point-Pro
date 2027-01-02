import { useTranslations } from "next-intl";

import { FormDialog } from "@/components/forms/form-dialog";

import { pauseOrdering } from "./actions";

const MINUTES = [15, 30, 60];

// 廚房忙不過來時，暫停顧客自己送單。一定要選多久：時間到自動恢復，不怕忘記打開。
export function PauseDialog({ brand, location }: { brand: string; location: string }) {
  const t = useTranslations("Pause");
  return (
    <FormDialog
      trigger={t("pause")}
      triggerProps={{ variant: "outline" }}
      title={t("pause")}
      submit={t("confirm")}
      submitProps={{ size: "lg", className: "h-16 text-2xl font-semibold" }}
      action={pauseOrdering.bind(null, brand, location)}
    >
      <p className="text-lg">{t("hint")}</p>
      <fieldset className="grid grid-cols-3 gap-2">
        <legend className="sr-only">{t("howLong")}</legend>
        {MINUTES.map((minutes) => (
          <label
            key={minutes}
            className="flex min-h-14 items-center justify-center rounded-lg border px-3 text-xl font-semibold has-checked:border-primary has-checked:bg-primary has-checked:text-primary-foreground has-focus-visible:ring-3 has-focus-visible:ring-ring/50"
          >
            <input type="radio" name="minutes" value={minutes} defaultChecked={minutes === 15} className="sr-only" />
            {t("minutes", { count: minutes })}
          </label>
        ))}
      </fieldset>
    </FormDialog>
  );
}
