import { useTranslations } from "next-intl";

import { Field } from "@/components/forms/field";

// 主管授權：在場的店長以上輸入自己的員工編號與 PIN。
export function ApprovalFields() {
  const t = useTranslations();
  return (
    <fieldset className="flex flex-col gap-4">
      <legend className="mb-3 text-sm text-muted-foreground">{t("Checkout.approval")}</legend>
      <Field
        name="employeeNumber"
        label={t("Pos.employeeNumber")}
        inputMode="numeric"
        pattern="[0-9]{1,6}"
        autoComplete="off"
        required
      />
      <Field
        name="pin"
        label={t("Pos.pin")}
        type="password"
        inputMode="numeric"
        pattern="[0-9]{6}"
        maxLength={6}
        autoComplete="off"
        required
      />
    </fieldset>
  );
}
