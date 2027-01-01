import { useFormatter, useTranslations } from "next-intl";

import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { Field, nameInput } from "@/components/forms/field";
import { FormDialog } from "@/components/forms/form-dialog";
import { OneTimeLinkDialog } from "@/components/forms/one-time-link-dialog";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import type { components } from "@/lib/api/schema";

import { addPrinter, printTestPage, removePrinter, updatePrinter } from "./actions";

type Printer = components["schemas"]["Printer"];

// 門市設定裡的出單機。
export function PrinterSettings({ brand, location, printers }: { brand: string; location: string; printers: Printer[] }) {
  const t = useTranslations("Printers");
  const common = useTranslations("Common");
  const format = useFormatter();
  const nameOf = (id?: string) => printers.find((p) => p.id === id)?.name ?? "";
  // 代印只有一層：正在幫別台代印的不能再交出去，已經交出去的也不能幫別台。
  const helping = (p: Printer) => printers.some((other) => other.substituteId === p.id);

  return (
    <section className="flex flex-col gap-4">
      <div>
        <h2 className="text-2xl font-semibold tracking-tight">{t("title")}</h2>
        <p className="text-sm text-muted-foreground">{t("hint")}</p>
      </div>
      {printers.length > 0 && (
        <ul aria-label={t("title")} className="divide-y rounded-lg border">
          {printers.map((p) => {
            const substitutes = helping(p) ? [] : printers.filter((other) => other.id !== p.id && !other.substituteId);
            return (
              <li key={p.id} className="flex flex-wrap items-center gap-x-1 gap-y-2 p-3">
                <div className="mr-auto min-w-0">
                  <p className="font-medium break-words">{p.name}</p>
                  <p className="text-sm text-muted-foreground">
                    {p.substituteId
                      ? t("substituted", { name: nameOf(p.substituteId) })
                      : p.lastSeenAt
                        ? t(`status.${p.status}`, {
                            at: format.dateTime(new Date(p.lastSeenAt), { dateStyle: "medium", timeStyle: "short" }),
                          })
                        : t("neverSeen")}
                  </p>
                </div>
                <ActionForm action={printTestPage.bind(null, brand, location, p.id)} successMessage={t("testSent")}>
                  <SubmitButton variant="ghost" size="sm" aria-label={t("testOf", { name: p.name })}>
                    {t("test")}
                  </SubmitButton>
                </ActionForm>
                <FormDialog
                  trigger={common("edit")}
                  triggerProps={{ variant: "ghost", size: "sm" }}
                  title={t("edit")}
                  submit={common("save")}
                  subject={p.name}
                  action={updatePrinter.bind(null, brand, location, p.id)}
                >
                  <Field name="name" label={t("name")} defaultValue={p.name} autoComplete="off" {...nameInput} />
                  {substitutes.length > 0 && (
                    <Field name="substituteId" label={t("substitute")} hint={t("substituteHint")}>
                      <NativeSelect id="substituteId" name="substituteId" defaultValue={p.substituteId ?? ""}>
                        <NativeSelectOption value="">{t("substituteNone")}</NativeSelectOption>
                        {substitutes.map((other) => (
                          <NativeSelectOption key={other.id} value={other.id}>
                            {other.name}
                          </NativeSelectOption>
                        ))}
                      </NativeSelect>
                    </Field>
                  )}
                </FormDialog>
                <FormDialog
                  trigger={t("remove")}
                  triggerProps={{ variant: "ghost", size: "sm" }}
                  title={t("remove")}
                  submit={t("remove")}
                  submitProps={{ variant: "destructive" }}
                  subject={p.name}
                  action={removePrinter.bind(null, brand, location, p.id)}
                >
                  <p className="text-sm">{t("removeConfirm", { name: p.name })}</p>
                </FormDialog>
              </li>
            );
          })}
        </ul>
      )}
      <div>
        <OneTimeLinkDialog
          trigger={t("add")}
          submit={t("add")}
          linkTitle={t("addressTitle")}
          linkHint={t("addressHint")}
          action={addPrinter.bind(null, brand, location)}
        >
          <Field name="name" label={t("name")} hint={t("nameHint")} autoComplete="off" {...nameInput} />
        </OneTimeLinkDialog>
      </div>
    </section>
  );
}
