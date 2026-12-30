"use client";

import { useTranslations } from "next-intl";
import { useState } from "react";

import { Field, nameInput } from "@/components/forms/field";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";

const kinds = { percent: 99, amount: 100_000 };
type Kind = keyof typeof kinds;

export function DiscountFields() {
  const t = useTranslations("Settings");
  const [kind, setKind] = useState<Kind>("percent");
  return (
    <>
      <Field name="name" label={t("discountName")} hint={t("discountNameHint")} autoComplete="off" {...nameInput} />
      <Field name="kind" label={t("discountKind")}>
        <NativeSelect id="kind" name="kind" value={kind} onChange={(event) => setKind(event.target.value as Kind)}>
          <NativeSelectOption value="percent">{t("discountPercent")}</NativeSelectOption>
          <NativeSelectOption value="amount">{t("discountAmount")}</NativeSelectOption>
        </NativeSelect>
      </Field>
      <Field
        name="value"
        label={t(kind === "percent" ? "discountPercentValue" : "discountAmountValue")}
        hint={kind === "percent" ? t("discountPercentHint") : undefined}
        type="number"
        inputMode="numeric"
        min={1}
        max={kinds[kind]}
        required
      />
    </>
  );
}
