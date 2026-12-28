import { getTranslations } from "next-intl/server";

import { ButtonLink } from "@/components/button-link";
import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { Field, nameInput } from "@/components/forms/field";
import { FormDialog } from "@/components/forms/form-dialog";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { load } from "@/lib/api/load";
import { sessionApi } from "@/lib/auth/session";
import { titled } from "@/lib/page-title";

import { deleteTable, removeLinePay, saveLinePay, saveRules, saveTable } from "./actions";
import { HoursField } from "./hours-field";

export const generateMetadata = titled("LocationNav.settings");

export default async function SettingsPage({ params }: PageProps<"/[locale]/app/[brand]/[location]/settings">) {
  const { brand, location } = await params;
  const path = { params: { path: { brand, location } } };
  const api = await sessionApi();
  const [rules, tables, linePay, t] = await Promise.all([
    load(api.GET("/brands/{brand}/locations/{location}/booking-rules", path)),
    load(api.GET("/brands/{brand}/locations/{location}/tables", path)),
    load(api.GET("/brands/{brand}/locations/{location}/line-pay", path)),
    getTranslations(),
  ]);
  const tableFields = (table?: { name: string; capacity: number }) => (
    <>
      <Field name="name" label={t("Settings.tableName")} defaultValue={table?.name} {...nameInput} />
      <Field
        name="capacity"
        label={t("Settings.capacity")}
        type="number"
        min={1}
        max={50}
        defaultValue={table?.capacity ?? 4}
        required
      />
    </>
  );

  return (
    <div className="flex max-w-2xl flex-col gap-12">
      <section className="flex flex-col gap-4">
        <div className="flex items-center justify-between">
          <h1 className="text-2xl font-semibold tracking-tight">{t("Settings.tables")}</h1>
          <div className="flex gap-2">
            {tables.length > 0 && (
              <ButtonLink variant="outline" href={`/${brand}/${location}/floor-plan`}>
                {t("Settings.arrange")}
              </ButtonLink>
            )}
            <FormDialog
              trigger={t("Settings.addTable")}
              title={t("Settings.addTable")}
              submit={t("Common.save")}
              action={saveTable.bind(null, brand, location, null)}
            >
              {tableFields()}
            </FormDialog>
          </div>
        </div>
        {tables.length === 0 ? (
          <p className="text-muted-foreground">{t("Settings.noTables")}</p>
        ) : (
          <ul className="divide-y rounded-lg border">
            {tables.map((table) => (
              <li key={table.id} className="flex items-center gap-1 p-3">
                <span className="font-medium">{table.name}</span>
                <span className="mr-auto ml-2 text-sm text-muted-foreground">
                  {t("Settings.seats", { count: table.capacity })}
                </span>
                <FormDialog
                  trigger={t("Common.edit")}
                  triggerProps={{ variant: "ghost", size: "sm" }}
                  title={t("Settings.editTable")}
                  submit={t("Common.save")}
                  subject={table.name}
                  action={saveTable.bind(null, brand, location, table.id)}
                >
                  {tableFields(table)}
                </FormDialog>
                <FormDialog
                  trigger={t("Common.delete")}
                  triggerProps={{ variant: "ghost", size: "sm" }}
                  title={t("Settings.deleteTable")}
                  submit={t("Common.delete")}
                  submitProps={{ variant: "destructive" }}
                  subject={table.name}
                  action={deleteTable.bind(null, brand, location, table.id)}
                >
                  <p className="text-sm">{t("Common.deleteConfirm", { name: table.name })}</p>
                </FormDialog>
              </li>
            ))}
          </ul>
        )}
      </section>

      <section className="flex flex-col gap-4">
        <div>
          <h2 className="text-2xl font-semibold tracking-tight">{t("Settings.rules")}</h2>
          <p className="text-sm text-muted-foreground">{t("Settings.rulesHint", { zone: rules.timeZone })}</p>
        </div>
        <ActionForm
          action={saveRules.bind(null, brand, location)}
          successMessage={t("Common.saved")}
          className="flex flex-col gap-4"
        >
          <HoursField initial={rules.hours} />
          <Field name="slotMinutes" label={t("Settings.slotMinutes")}>
            <NativeSelect id="slotMinutes" name="slotMinutes" defaultValue={rules.slotMinutes}>
              {[15, 30, 60].map((n) => (
                <NativeSelectOption key={n} value={n}>
                  {t("Settings.minutes", { count: n })}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          </Field>
          <Field
            name="diningMinutes"
            label={t("Settings.diningMinutes")}
            hint={t("Settings.diningHint")}
            type="number"
            min={30}
            max={480}
            defaultValue={rules.diningMinutes}
            required
          />
          <Field
            name="bookingDays"
            label={t("Settings.bookingDays")}
            type="number"
            min={1}
            max={365}
            defaultValue={rules.bookingDays}
            required
          />
          <SubmitButton className="self-start">{t("Common.save")}</SubmitButton>
        </ActionForm>
      </section>

      <section className="flex flex-col gap-4">
        <div>
          <h2 className="text-2xl font-semibold tracking-tight">LINE Pay</h2>
          <p className="text-sm text-muted-foreground">
            {linePay.enabled ? t("Settings.linePayOn", { channel: linePay.channelId ?? "" }) : t("Settings.linePayOff")}
          </p>
        </div>
        <div className="flex gap-2">
          <FormDialog
            trigger={linePay.enabled ? t("Common.edit") : t("Settings.linePaySetUp")}
            title={t("Settings.linePaySetUp")}
            submit={t("Common.save")}
            action={saveLinePay.bind(null, brand, location)}
          >
            <Field
              name="channelId"
              label="Channel ID"
              inputMode="numeric"
              pattern="[0-9]{6,20}"
              defaultValue={linePay.channelId}
              autoComplete="off"
              required
            />
            <Field
              name="channelSecret"
              label="Channel Secret"
              hint={t("Settings.linePaySecretHint")}
              type="password"
              maxLength={200}
              autoComplete="off"
              required
            />
          </FormDialog>
          {linePay.enabled && (
            <FormDialog
              trigger={t("Settings.linePayRemove")}
              triggerProps={{ variant: "ghost" }}
              title={t("Settings.linePayRemove")}
              submit={t("Settings.linePayRemove")}
              submitProps={{ variant: "destructive" }}
              action={removeLinePay.bind(null, brand, location)}
            >
              <p className="text-sm">{t("Settings.linePayRemoveConfirm")}</p>
            </FormDialog>
          )}
        </div>
      </section>
    </div>
  );
}
