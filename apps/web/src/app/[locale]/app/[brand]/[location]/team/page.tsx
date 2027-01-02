import { cn } from "cn";
import { getFormatter, getTranslations } from "next-intl/server";

import { Field, nameInput } from "@/components/forms/field";
import { FormDialog } from "@/components/forms/form-dialog";
import { Link } from "@/components/link";
import { Badge } from "@/components/ui/badge";
import { load } from "@/lib/api/load";
import { sessionApi } from "@/lib/auth/session";
import { needsPractice } from "@/lib/offline/practice";
import { titled } from "@/lib/page-title";

import { bindDevice, createStaff, removeStaff, revokeDevice, setMyPin, setOfflineRegister, updateStaff } from "./actions";

const numberInput = { inputMode: "numeric", pattern: "[0-9]{1,6}", autoComplete: "off", required: true } as const;
const pinInput = {
  type: "password",
  inputMode: "numeric",
  pattern: "[0-9]{6}",
  maxLength: 6,
  autoComplete: "new-password",
} as const;

export const generateMetadata = titled("LocationNav.team");

export default async function TeamPage({ params }: PageProps<"/[locale]/app/[brand]/[location]/team">) {
  const { brand, location } = await params;
  const path = { params: { path: { brand, location } } };
  const api = await sessionApi();
  const [staff, devices, myPin, t, format] = await Promise.all([
    load(api.GET("/brands/{brand}/locations/{location}/staff", path)),
    load(api.GET("/brands/{brand}/locations/{location}/devices", path)),
    load(api.GET("/brands/{brand}/pin", { params: { path: { brand } } })),
    getTranslations(),
    getFormatter(),
  ]);
  const date = (iso: string) => format.dateTime(new Date(iso), { dateStyle: "medium", timeStyle: "short" });

  return (
    <div className="flex max-w-2xl flex-col gap-12">
      <section className="flex flex-col gap-4">
        <div className="flex items-center justify-between">
          <h1 className="text-2xl font-semibold tracking-tight">{t("Team.staff")}</h1>
          <FormDialog
            trigger={t("Team.addStaff")}
            title={t("Team.addStaff")}
            submit={t("Common.save")}
            action={createStaff.bind(null, brand, location)}
          >
            <Field name="displayName" label={t("Members.name")} {...nameInput} />
            <Field name="employeeNumber" label={t("Pos.employeeNumber")} {...numberInput} />
            <Field name="pin" label={t("Pos.pin")} hint={t("Team.pinHint")} {...pinInput} required />
          </FormDialog>
        </div>
        <p className="text-sm text-muted-foreground">{t("Team.staffHint")}</p>
        {staff.length > 0 && (
          <ul className="divide-y rounded-lg border">
            {staff.map((s) => (
              <li key={s.id} className="flex items-center gap-1 p-3">
                <span className="font-medium">{s.displayName}</span>
                <span className="mr-auto ml-2 font-mono text-sm text-muted-foreground">{s.employeeNumber}</span>
                <FormDialog
                  trigger={t("Common.edit")}
                  triggerProps={{ variant: "ghost", size: "sm" }}
                  title={t("Team.editStaff")}
                  submit={t("Common.save")}
                  subject={s.displayName}
                  action={updateStaff.bind(null, brand, location, s.id)}
                >
                  <Field name="displayName" label={t("Members.name")} defaultValue={s.displayName} {...nameInput} />
                  <Field
                    name="employeeNumber"
                    label={t("Pos.employeeNumber")}
                    defaultValue={s.employeeNumber}
                    {...numberInput}
                  />
                  <Field name="pin" label={t("Team.newPin")} hint={t("Team.newPinHint")} {...pinInput} />
                </FormDialog>
                <FormDialog
                  trigger={t("Members.remove")}
                  triggerProps={{ variant: "ghost", size: "sm" }}
                  title={t("Members.remove")}
                  submit={t("Members.remove")}
                  submitProps={{ variant: "destructive" }}
                  subject={s.displayName}
                  action={removeStaff.bind(null, brand, location, s.id)}
                >
                  <p className="text-sm">{t("Members.removeConfirm", { name: s.displayName })}</p>
                </FormDialog>
              </li>
            ))}
          </ul>
        )}
      </section>

      <section className="flex flex-col gap-4">
        <div className="flex items-center justify-between">
          <h2 className="text-2xl font-semibold tracking-tight">{t("Team.devices")}</h2>
          <FormDialog
            trigger={t("Team.bind")}
            title={t("Team.bind")}
            submit={t("Team.bind")}
            action={bindDevice.bind(null, brand, location)}
          >
            <p className="text-sm text-muted-foreground">{t("Team.bindHint")}</p>
            <Field name="name" label={t("Team.deviceName")} placeholder={t("Team.deviceExample")} {...nameInput} />
          </FormDialog>
        </div>
        <p className="text-sm text-muted-foreground">
          {t("Team.devicesHint")}{" "}
          <Link href="/pos" className="text-foreground underline underline-offset-4">
            {t("Team.openPos")}
          </Link>
        </p>
        {devices.length > 0 && !devices.some((d) => d.offlineRegister) && (
          <p className="text-sm text-muted-foreground">{t("Team.offlineHint")}</p>
        )}
        {devices.length > 0 && (
          <ul className="divide-y rounded-lg border">
            {devices.map((d) => (
              <li key={d.id} className="flex flex-wrap items-center gap-2 p-3">
                <div className="mr-auto">
                  <p className="font-medium">
                    {d.name} {d.offlineRegister && <Badge>{t("Team.offlineRegister")}</Badge>}
                  </p>
                  <p className="text-sm text-muted-foreground">
                    {d.lastUsedAt ? t("Team.lastUsed", { at: date(d.lastUsedAt) }) : t("Team.neverUsed")}
                  </p>
                  {d.offlineRegister && (
                    <p className={cn("text-sm", needsPractice(d.practicedAt) ? "text-destructive" : "text-muted-foreground")}>
                      {d.practicedAt ? t("Team.practiced", { at: date(d.practicedAt) }) : t("Team.neverPracticed")}
                      {needsPractice(d.practicedAt) && ` ${t("Team.practiceHint")}`}
                    </p>
                  )}
                </div>
                <FormDialog
                  trigger={d.offlineRegister ? t("Team.offlineUnset") : t("Team.offlineSet")}
                  triggerProps={{ variant: "ghost", size: "sm" }}
                  title={d.offlineRegister ? t("Team.offlineUnset") : t("Team.offlineSet")}
                  submit={d.offlineRegister ? t("Team.offlineUnset") : t("Team.offlineSet")}
                  subject={d.name}
                  action={setOfflineRegister.bind(null, brand, location, d.offlineRegister ? undefined : d.id)}
                >
                  <p className="text-sm">
                    {d.offlineRegister
                      ? t("Team.offlineUnsetConfirm", { name: d.name })
                      : t("Team.offlineSetConfirm", { name: d.name })}
                  </p>
                </FormDialog>
                <FormDialog
                  trigger={t("Members.revoke")}
                  triggerProps={{ variant: "ghost", size: "sm" }}
                  title={t("Team.revoke")}
                  submit={t("Members.revoke")}
                  submitProps={{ variant: "destructive" }}
                  subject={d.name}
                  action={revokeDevice.bind(null, brand, location, d.id)}
                >
                  <p className="text-sm">{t("Team.revokeConfirm", { name: d.name })}</p>
                </FormDialog>
              </li>
            ))}
          </ul>
        )}
      </section>

      <section className="flex flex-col items-start gap-4">
        <h2 className="text-2xl font-semibold tracking-tight">{t("Team.myPin")}</h2>
        <p className="text-sm text-muted-foreground">
          {myPin.employeeNumber ? t("Team.myNumber", { number: myPin.employeeNumber }) : t("Team.myPinHint")}
        </p>
        <FormDialog
          trigger={t("Team.setPin")}
          triggerProps={{ variant: "outline" }}
          title={t("Team.setPin")}
          submit={t("Common.save")}
          action={setMyPin.bind(null, brand)}
        >
          <Field
            name="employeeNumber"
            label={t("Pos.employeeNumber")}
            defaultValue={myPin.employeeNumber}
            {...numberInput}
          />
          <Field name="pin" label={t("Pos.pin")} hint={t("Team.pinHint")} {...pinInput} required />
        </FormDialog>
      </section>
    </div>
  );
}
