import { getTranslations } from "next-intl/server";
import { redirect } from "next/navigation";

import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { Field } from "@/components/forms/field";
import { LocaleSwitcher } from "@/components/locale-switcher";
import { ThemeToggle } from "@/components/theme-toggle";
import { titled } from "@/lib/page-title";
import { getDevice, getOperator } from "@/lib/pos";

import { enterPin } from "./actions";

export const generateMetadata = titled("Pos.title");

// 門市裝置的入口。不需要帳號登入：先由店長綁定裝置，成員再用員工編號與 PIN 操作。
export default async function PosPage() {
  const [device, operator, t] = await Promise.all([getDevice(), getOperator(), getTranslations("Pos")]);
  if (device && operator) {
    redirect("/pos/floor");
  }

  return (
    <main className="mx-auto flex w-full max-w-sm flex-1 flex-col gap-8 px-4 py-12">
      <div className="flex gap-2 self-end">
        <LocaleSwitcher />
        <ThemeToggle />
      </div>
      {!device ? (
        <div className="flex flex-col gap-2">
          <h1 className="text-2xl font-semibold tracking-tight">{t("unboundTitle")}</h1>
          <p className="text-muted-foreground">{t("unboundHint")}</p>
        </div>
      ) : (
        <>
          <header>
            <p className="text-muted-foreground">{device.brand.name}</p>
            <h1 className="text-3xl font-semibold tracking-tight">{device.location.name}</h1>
          </header>
          <ActionForm action={enterPin} className="flex flex-col gap-4">
            <Field
              name="employeeNumber"
              label={t("employeeNumber")}
              inputMode="numeric"
              pattern="[0-9]{1,6}"
              autoComplete="off"
              autoFocus
              required
            />
            <Field
              name="pin"
              label={t("pin")}
              type="password"
              inputMode="numeric"
              pattern="[0-9]{6}"
              maxLength={6}
              // 多人共用的裝置，不要讓瀏覽器記住。
              autoComplete="off"
              required
            />
            <SubmitButton size="lg">{t("enter")}</SubmitButton>
          </ActionForm>
        </>
      )}
    </main>
  );
}
