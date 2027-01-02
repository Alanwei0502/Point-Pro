import { getFormatter, getTranslations } from "next-intl/server";
import type { ComponentProps } from "react";

import { Field } from "@/components/forms/field";
import { FormDialog } from "@/components/forms/form-dialog";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { countCash, saveNote } from "@/features/cash/actions";
import { CashCountList } from "@/features/cash/cash-count-list";
import { CashFields } from "@/features/cash/cash-fields";
import { DrawerButton } from "@/features/cash/drawer-button";
import { load } from "@/lib/api/load";
import { apiVia } from "@/lib/auth/via";
import { twd } from "@/lib/money";
import { titled } from "@/lib/page-title";
import { getTerminal, getUnconfirmed } from "@/lib/pos";

export const generateMetadata = titled("Cash.title");

// 打烊時清點錢櫃的現金。送出之後才看得到應有的金額。
export default async function CashPage() {
  const { brand, location, receiptPrinting } = await getTerminal();
  const api = await apiVia("operator");
  const [data, { missingRegister, records }, t, format] = await Promise.all([
    load(
      api.GET("/brands/{brand}/locations/{location}/cash-counts", {
        params: { path: { brand: brand.slug, location: location.slug } },
      }),
      "/pos",
    ),
    getUnconfirmed(),
    getTranslations(),
    getFormatter(),
  ]);
  // 已經付過又收的現金沒有帳單，錢櫃裡卻有。
  const unbilled = records.filter((r) => r.kind === "pay" && r.issue === "already_paid").reduce((sum, r) => sum + (r.total ?? 0), 0);
  const latest = data.counts.at(0)?.id;
  const countDialog = (label: string, replace: boolean, triggerProps: ComponentProps<typeof FormDialog>["triggerProps"]) => (
    <FormDialog
      trigger={label}
      triggerProps={triggerProps}
      title={label}
      submit={t("Cash.submit")}
      submitProps={{ size: "lg", className: "h-16 text-2xl font-semibold" }}
      action={countCash.bind(null, brand.slug, location.slug, { id: latest, replace })}
      className="pos:sm:max-w-2xl"
    >
      <CashFields />
    </FormDialog>
  );

  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold">{t("Cash.title")}</h1>
          <p className="text-lg/6 text-muted-foreground">{t("Cash.hint")}</p>
        </div>
        <div className="flex items-start gap-2">
          {receiptPrinting && <DrawerButton brand={brand.slug} location={location.slug} />}
          {countDialog(t("Cash.count"), false, { size: "lg", className: "px-6 text-2xl font-semibold" })}
        </div>
      </div>
      {(missingRegister !== undefined || unbilled > 0) && (
        <Alert variant="destructive">
          <AlertDescription>
            {missingRegister !== undefined && <p>{t("Cash.registerMissing", { name: missingRegister })}</p>}
            {unbilled > 0 && <p>{t("Cash.unbilled", { amount: format.number(unbilled, twd) })}</p>}
          </AlertDescription>
        </Alert>
      )}
      <CashCountList
        data={data}
        actions={(c) =>
          !c.replaced && (
            <div className="flex gap-2">
              <FormDialog
                trigger={t(c.note ? "Cash.editNote" : "Cash.addNote")}
                triggerProps={{ variant: "outline" }}
                title={t(c.note ? "Cash.editNote" : "Cash.addNote")}
                submit={t("Common.save")}
                action={saveNote.bind(null, brand.slug, location.slug, c.id)}
              >
                <Field name="note" label={t("Cash.note")} hint={t("Cash.noteHint")} maxLength={200} defaultValue={c.note} autoComplete="off" />
              </FormDialog>
              {c.id === latest && countDialog(t("Cash.recount"), true, { variant: "ghost" })}
            </div>
          )
        }
      />
    </div>
  );
}
