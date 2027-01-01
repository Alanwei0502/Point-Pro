import { useTranslations } from "next-intl";

import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { Field } from "@/components/forms/field";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import type { components } from "@/lib/api/schema";

import { saveKitchenPrinters } from "./actions";

type Props = {
  brand: string;
  location: string;
  printers: components["schemas"]["Printer"][];
  kitchen: components["schemas"]["KitchenPrinters"];
};

// 每個出餐區的廚房單由哪一台印。最後一欄是沒有分區的餐點；沒有出餐區時只有那一欄，代表全部。
export function KitchenPrinters({ brand, location, printers, kitchen }: Props) {
  const t = useTranslations("Printers");
  const common = useTranslations("Common");
  const { stations } = kitchen;
  const areas = [...stations, { id: "", name: t(stations.length > 0 ? "kitchenOther" : "kitchenAll") }];
  return (
    <section className="flex flex-col gap-4">
      <div>
        <h3 className="text-lg font-semibold">{t("kitchen")}</h3>
        <p className="text-sm text-muted-foreground">{t("kitchenHint")}</p>
      </div>
      <ActionForm
        action={saveKitchenPrinters.bind(null, brand, location)}
        successMessage={common("saved")}
        className="flex flex-col gap-4"
      >
        {areas.map((area) => {
          const name = `station-${area.id}`;
          return (
            <Field key={name} name={name} label={area.name}>
              <NativeSelect
                id={name}
                name={name}
                defaultValue={kitchen.printers.find((p) => (p.stationId ?? "") === area.id)?.printerId ?? ""}
              >
                <NativeSelectOption value="">{t("kitchenNone")}</NativeSelectOption>
                {printers.map((p) => (
                  <NativeSelectOption key={p.id} value={p.id}>
                    {p.name}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            </Field>
          );
        })}
        <SubmitButton className="self-start">{t("kitchenSave")}</SubmitButton>
      </ActionForm>
    </section>
  );
}
