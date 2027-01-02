"use client";

import { cn } from "cn";
import { useTranslations } from "next-intl";
import { useOptimistic, useState, useTransition } from "react";

import { FormError } from "@/components/forms/action-form";
import { Button } from "@/components/ui/button";
import type { ActionState } from "@/lib/action-state";
import type { components } from "@/lib/api/schema";
import { replyOf } from "@/lib/reply";

type Availability = components["schemas"]["Availability"];

const choices: Availability[] = ["available", "sold_out", "hidden"];

// 供應中是平常的樣子，不特別標示；不能點的才上色，捲過去就看得出是哪幾道。
const chosen: Record<Availability, string> = {
  available: "bg-foreground/10 hover:bg-foreground/10",
  sold_out: "bg-amber-400 text-black hover:bg-amber-400 hover:text-black",
  hidden: "bg-foreground text-background hover:bg-foreground hover:text-background",
};

// 按了就儲存。先顯示新的狀態，儲存失敗時自動變回伺服器上的值。
export function AvailabilityPicker({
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
      <div role="group" aria-label={label} aria-busy={pending} className="flex shrink-0 rounded-lg border">
        {choices.map((c) => (
          <Button
            key={c}
            variant="ghost"
            aria-pressed={shown === c}
            className={cn("px-2.5", shown === c ? ["font-semibold", chosen[c]] : "text-muted-foreground")}
            onClick={() => {
              if (shown === c) {
                return;
              }
              startTransition(async () => {
                setShown(c);
                setError((await replyOf(save(c))).error);
              });
            }}
          >
            {t(c)}
          </Button>
        ))}
      </div>
      <FormError code={error} />
    </div>
  );
}
