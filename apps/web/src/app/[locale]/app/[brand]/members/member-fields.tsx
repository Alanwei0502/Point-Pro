"use client";

import { useTranslations } from "next-intl";
import { useState } from "react";

import { Field, nameInput } from "@/components/forms/field";
import { Checkbox } from "@/components/ui/checkbox";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";

type Values = { role: "admin" | "manager"; displayName: string; locations: string[] };

// 名稱、角色與門市。管理者能存取所有門市，所以只有店長需要選。
export function MemberFields({
  locations,
  initial = { role: "manager", displayName: "", locations: [] },
}: {
  locations: { slug: string; name: string }[];
  initial?: Values;
}) {
  const t = useTranslations();
  const [role, setRole] = useState(initial.role);

  return (
    <>
      <Field name="displayName" label={t("Members.name")} defaultValue={initial.displayName} {...nameInput} />
      <Field name="role" label={t("Members.role")} hint={t(`Members.roleHint.${role}`)}>
        <NativeSelect
          id="role"
          name="role"
          value={role}
          onChange={(event) => setRole(event.target.value === "admin" ? "admin" : "manager")}
        >
          <NativeSelectOption value="manager">{t("Role.manager")}</NativeSelectOption>
          <NativeSelectOption value="admin">{t("Role.admin")}</NativeSelectOption>
        </NativeSelect>
      </Field>
      {role === "manager" && (
        <fieldset className="flex flex-col gap-2">
          <legend className="mb-2 text-sm font-medium">{t("Members.locations")}</legend>
          {locations.map((l) => (
            <label key={l.slug} className="flex items-center gap-2 text-sm">
              <Checkbox name="locations" value={l.slug} defaultChecked={initial.locations.includes(l.slug)} />
              {l.name}
            </label>
          ))}
        </fieldset>
      )}
    </>
  );
}
