import { getFormatter, getTranslations } from "next-intl/server";

import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { Field, nameInput } from "@/components/forms/field";
import { FormDialog } from "@/components/forms/form-dialog";
import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import { discountValue } from "@/features/checkout/discount-value";
import { CounterPrinting } from "@/features/printers/counter-printing";
import { KitchenPrinters } from "@/features/printers/kitchen-printers";
import { PrinterSettings } from "@/features/printers/printer-settings";
import { load } from "@/lib/api/load";
import { sessionApi } from "@/lib/auth/session";
import { titled } from "@/lib/page-title";

import {
  addDiscount,
  addPaymentMethod,
  removeDiscount,
  removePaymentMethod,
  removeLinePay,
  saveCashFloat,
  saveLinePay,
  savePickupBoard,
  saveRules,
  saveServiceCharge,
  saveStaffCalls,
  saveTakeout,
} from "./actions";
import { DiscountFields } from "./discount-fields";
import { HoursField } from "./hours-field";

export const generateMetadata = titled("LocationNav.settings");

export default async function SettingsPage({ params }: PageProps<"/[locale]/app/[brand]/[location]/settings">) {
  const { brand, location } = await params;
  const path = { params: { path: { brand, location } } };
  const api = await sessionApi();
  const [rules, staffCalls, takeout, pickupBoard, serviceCharge, discounts, paymentMethods, cash, linePay, printers, kitchen, counter, t, format] = await Promise.all([
    load(api.GET("/brands/{brand}/locations/{location}/booking-rules", path)),
    load(api.GET("/brands/{brand}/locations/{location}/staff-calls", path)),
    load(api.GET("/brands/{brand}/locations/{location}/takeout", path)),
    load(api.GET("/brands/{brand}/locations/{location}/pickup-board", path)),
    load(api.GET("/brands/{brand}/locations/{location}/service-charge", path)),
    load(api.GET("/brands/{brand}/locations/{location}/discounts", path)),
    load(api.GET("/brands/{brand}/locations/{location}/payment-methods", path)),
    load(api.GET("/brands/{brand}/locations/{location}/cash-counts", path)),
    load(api.GET("/brands/{brand}/locations/{location}/line-pay", path)),
    load(api.GET("/brands/{brand}/locations/{location}/printers", path)),
    load(api.GET("/brands/{brand}/locations/{location}/kitchen-printers", path)),
    load(api.GET("/brands/{brand}/locations/{location}/counter-printing", path)),
    getTranslations(),
    getFormatter(),
  ]);

  return (
    <div className="flex max-w-2xl flex-col gap-12">
      <section className="flex flex-col gap-4">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">{t("Settings.rules")}</h1>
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
          <h2 className="text-2xl font-semibold tracking-tight">{t("Settings.staffCalls")}</h2>
          <p className="text-sm text-muted-foreground">{t("Settings.staffCallsHint")}</p>
        </div>
        <ActionForm
          action={saveStaffCalls.bind(null, brand, location)}
          successMessage={t("Common.saved")}
          className="flex flex-col gap-4"
        >
          <Label>
            <Checkbox name="enabled" defaultChecked={staffCalls.enabled} />
            {t("Settings.staffCallsEnabled")}
          </Label>
          <SubmitButton className="self-start">{t("Settings.staffCallsSave")}</SubmitButton>
        </ActionForm>
      </section>

      <section className="flex flex-col gap-4">
        <div>
          <h2 className="text-2xl font-semibold tracking-tight">{t("Settings.takeout")}</h2>
          <p className="text-sm text-muted-foreground">{t("Settings.takeoutHint")}</p>
          {!linePay.enabled && <p className="text-sm text-muted-foreground">{t("Settings.takeoutNeedsLinePay")}</p>}
        </div>
        <ActionForm
          action={saveTakeout.bind(null, brand, location)}
          successMessage={t("Common.saved")}
          className="flex flex-col gap-4"
        >
          <Label>
            <Checkbox name="enabled" defaultChecked={takeout.enabled} />
            {t("Settings.takeoutEnabled")}
          </Label>
          <Field
            name="leadMinutes"
            label={t("Settings.takeoutLead")}
            hint={t("Settings.takeoutLeadHint")}
            type="number"
            inputMode="numeric"
            min={5}
            max={180}
            defaultValue={takeout.leadMinutes}
            required
          />
          <Field
            name="perTime"
            label={t("Settings.takeoutPerTime")}
            hint={t("Settings.takeoutPerTimeHint")}
            type="number"
            inputMode="numeric"
            min={1}
            max={99}
            defaultValue={takeout.perTime}
            required
          />
          <SubmitButton className="self-start">{t("Settings.takeoutSave")}</SubmitButton>
        </ActionForm>
      </section>

      <section className="flex flex-col gap-4">
        <div>
          <h2 className="text-2xl font-semibold tracking-tight">{t("Settings.pickupBoard")}</h2>
          <p className="text-sm text-muted-foreground">{t("Settings.pickupBoardHint")}</p>
        </div>
        <ActionForm
          action={savePickupBoard.bind(null, brand, location)}
          successMessage={t("Common.saved")}
          className="flex flex-col gap-4"
        >
          <Label>
            <Checkbox name="enabled" defaultChecked={pickupBoard.enabled} />
            {t("Settings.pickupBoardEnabled")}
          </Label>
          <SubmitButton className="self-start">{t("Settings.pickupBoardSave")}</SubmitButton>
        </ActionForm>
      </section>

      <section className="flex flex-col gap-4">
        <div>
          <h2 className="text-2xl font-semibold tracking-tight">{t("Settings.serviceCharge")}</h2>
          <p className="text-sm text-muted-foreground">{t("Settings.serviceChargeHint")}</p>
        </div>
        <ActionForm
          action={saveServiceCharge.bind(null, brand, location)}
          successMessage={t("Common.saved")}
          className="flex flex-col gap-4"
        >
          <Field
            name="percent"
            label={t("Settings.serviceChargePercent")}
            type="number"
            inputMode="numeric"
            min={0}
            max={20}
            defaultValue={serviceCharge.percent}
            required
          />
          <SubmitButton className="self-start">{t("Settings.serviceChargeSave")}</SubmitButton>
        </ActionForm>
      </section>

      <section className="flex flex-col gap-4">
        <div>
          <h2 className="text-2xl font-semibold tracking-tight">{t("Settings.discounts")}</h2>
          <p className="text-sm text-muted-foreground">{t("Settings.discountsHint")}</p>
        </div>
        {discounts.length > 0 && (
          <ul className="divide-y rounded-lg border">
            {discounts.map((d) => (
              <li key={d.id} className="flex items-center gap-3 p-3">
                <span className="mr-auto min-w-0 break-words">{d.name}</span>
                <span className="text-muted-foreground tabular-nums">{discountValue(format, d)}</span>
                <FormDialog
                  trigger={t("Settings.discountRemove")}
                  triggerProps={{ variant: "ghost", size: "sm" }}
                  subject={d.name}
                  title={t("Settings.discountRemove")}
                  submit={t("Settings.discountRemove")}
                  submitProps={{ variant: "destructive" }}
                  action={removeDiscount.bind(null, brand, location, d.id)}
                >
                  <p className="text-sm">{t("Settings.discountRemoveConfirm", { name: d.name })}</p>
                </FormDialog>
              </li>
            ))}
          </ul>
        )}
        <div>
          <FormDialog
            trigger={t("Settings.discountAdd")}
            title={t("Settings.discountAdd")}
            submit={t("Settings.discountAdd")}
            action={addDiscount.bind(null, brand, location)}
          >
            <DiscountFields />
          </FormDialog>
        </div>
      </section>

      <section className="flex flex-col gap-4">
        <div>
          <h2 className="text-2xl font-semibold tracking-tight">{t("Settings.paymentMethods")}</h2>
          <p className="text-sm text-muted-foreground">{t("Settings.paymentMethodsHint")}</p>
        </div>
        {paymentMethods.length > 0 && (
          <ul className="divide-y rounded-lg border">
            {paymentMethods.map((m) => (
              <li key={m.id} className="flex items-center gap-3 p-3">
                <span className="mr-auto min-w-0 break-words">{m.name}</span>
                <FormDialog
                  trigger={t("Settings.paymentMethodRemove")}
                  triggerProps={{ variant: "ghost", size: "sm" }}
                  subject={m.name}
                  title={t("Settings.paymentMethodRemove")}
                  submit={t("Settings.paymentMethodRemove")}
                  submitProps={{ variant: "destructive" }}
                  action={removePaymentMethod.bind(null, brand, location, m.id)}
                >
                  <p className="text-sm">{t("Settings.paymentMethodRemoveConfirm", { name: m.name })}</p>
                </FormDialog>
              </li>
            ))}
          </ul>
        )}
        <div>
          <FormDialog
            trigger={t("Settings.paymentMethodAdd")}
            title={t("Settings.paymentMethodAdd")}
            submit={t("Settings.paymentMethodAdd")}
            action={addPaymentMethod.bind(null, brand, location)}
          >
            <Field
              name="name"
              label={t("Settings.paymentMethodName")}
              hint={t("Settings.paymentMethodNameHint")}
              autoComplete="off"
              {...nameInput}
            />
          </FormDialog>
        </div>
      </section>

      <section className="flex flex-col gap-4">
        <div>
          <h2 className="text-2xl font-semibold tracking-tight">{t("Settings.cashFloat")}</h2>
          <p className="text-sm text-muted-foreground">{t("Settings.cashFloatHint")}</p>
        </div>
        <ActionForm
          action={saveCashFloat.bind(null, brand, location)}
          successMessage={t("Common.saved")}
          className="flex flex-col gap-4"
        >
          <Field
            name="amount"
            label={t("Settings.cashFloatAmount")}
            type="number"
            inputMode="numeric"
            min={0}
            max={100_000}
            defaultValue={cash.float}
            required
          />
          <SubmitButton className="self-start">{t("Settings.cashFloatSave")}</SubmitButton>
        </ActionForm>
      </section>

      <PrinterSettings brand={brand} location={location} printers={printers} />
      {printers.length > 0 && (
        <>
          <KitchenPrinters brand={brand} location={location} printers={printers} kitchen={kitchen} />
          <CounterPrinting brand={brand} location={location} printers={printers} counter={counter} />
        </>
      )}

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
