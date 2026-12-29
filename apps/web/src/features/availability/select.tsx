"use client";

import { useTranslations } from "next-intl";
import { useOptimistic, useState, useTransition } from "react";

import { FormError } from "@/components/forms/action-form";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import type { ActionState } from "@/lib/action-state";
import type { components } from "@/lib/api/schema";
import { replyOf } from "@/lib/reply";

type Availability = components["schemas"]["Availability"];

const choices: Availability[] = ["available", "sold_out", "hidden"];

// 選了就儲存。先顯示新的狀態，儲存失敗時自動變回伺服器上的值。
export function AvailabilitySelect({
  label,
  value,
  save,
}: {
  label: string;
  value: Availability;
  save: (value: Availability) => Promise<ActionState>;
}) {
  const t = useTranslations("Availability");
  const [shown, setShown] = useOptimistic(value);
  const [error, setError] = useState<string>();
  const [pending, startTransition] = useTransition();

  return (
    <div className="flex flex-col items-end gap-1">
      <NativeSelect
        aria-label={label}
        aria-busy={pending}
        value={shown}
        onChange={(event) => {
          const next = choices.find((c) => c === event.target.value) ?? "available";
          startTransition(async () => {
            setShown(next);
            setError((await replyOf(save(next))).error);
          });
        }}
      >
        {choices.map((c) => (
          <NativeSelectOption key={c} value={c}>
            {t(c)}
          </NativeSelectOption>
        ))}
      </NativeSelect>
      <FormError code={error} />
    </div>
  );
}
