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

// 櫃台的出單機：結帳明細（錢櫃也接在這一台）與點餐 QR code 各由哪一台印。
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
          <PrinterSelect name="receiptPrinterId" printers={printers} selected={counter.receiptPrinterId} />
        </Field>
        <Field name="qrPrinterId" label={t("qr")} hint={t("qrHint")}>
          <PrinterSelect name="qrPrinterId" printers={printers} selected={counter.qrPrinterId} />
        </Field>
        <label className="flex min-h-11 items-center gap-2 text-sm">
          <input
            type="checkbox"
            name="printQrOnSeating"
            defaultChecked={counter.printQrOnSeating}
            className="size-5 accent-primary"
          />
          {t("qrOnSeating")}
        </label>
        <SubmitButton className="self-start">{t("counterSave")}</SubmitButton>
      </ActionForm>
    </section>
  );
}

function PrinterSelect({ name, printers, selected }: { name: string; printers: Props["printers"]; selected?: string }) {
  const t = useTranslations("Printers");
  return (
    <NativeSelect id={name} name={name} defaultValue={selected ?? ""}>
      <NativeSelectOption value="">{t("kitchenNone")}</NativeSelectOption>
      {printers.map((p) => (
        <NativeSelectOption key={p.id} value={p.id}>
          {p.name}
        </NativeSelectOption>
      ))}
    </NativeSelect>
  );
}
