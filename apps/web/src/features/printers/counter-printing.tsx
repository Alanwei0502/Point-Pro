import { useTranslations } from "next-intl";

import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { Field } from "@/components/forms/field";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import type { components } from "@/lib/api/schema";

import { saveCounterPrinting } from "./actions";

type Props = {
  brand: string;
  location: string;
  printers: components["schemas"]["Printer"][];
  counter: components["schemas"]["CounterPrinting"];
};

// 櫃台的出單機：結帳明細由哪一台印，錢櫃也接在這一台。
export function CounterPrinting({ brand, location, printers, counter }: Props) {
  const t = useTranslations("Printers");
  const common = useTranslations("Common");
  return (
    <section className="flex flex-col gap-4">
      <div>
        <h3 className="text-lg font-semibold">{t("counter")}</h3>
        <p className="text-sm text-muted-foreground">{t("counterHint")}</p>
      </div>
      <ActionForm
        action={saveCounterPrinting.bind(null, brand, location)}
        successMessage={common("saved")}
        className="flex flex-col gap-4"
      >
        <Field name="receiptPrinterId" label={t("receipt")} hint={t("receiptHint")}>
          <NativeSelect id="receiptPrinterId" name="receiptPrinterId" defaultValue={counter.receiptPrinterId ?? ""}>
            <NativeSelectOption value="">{t("kitchenNone")}</NativeSelectOption>
            {printers.map((p) => (
              <NativeSelectOption key={p.id} value={p.id}>
                {p.name}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        </Field>
        <SubmitButton className="self-start">{t("counterSave")}</SubmitButton>
      </ActionForm>
    </section>
  );
}
