import type { ComponentProps, ReactNode } from "react";

import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";

// 標籤、輸入框與說明文字。name 同時當成 id，同一頁重複使用時要自己給 id。
export function Field({
  label,
  hint,
  id,
  name,
  children,
  ...input
}: ComponentProps<typeof Input> & { label: ReactNode; hint?: ReactNode; name: string }) {
  const inputId = id ?? name;
  const hintId = hint ? `${inputId}-hint` : undefined;
  return (
    <div className="flex flex-col gap-1.5">
      <Label htmlFor={inputId}>{label}</Label>
      {children ?? <Input id={inputId} name={name} aria-describedby={hintId} {...input} />}
      {hint && (
        <p id={hintId} className="text-xs text-muted-foreground pos:text-base">
          {hint}
        </p>
      )}
    </div>
  );
}

// 網址代稱的規則，和 openapi.yaml 的 Slug 一致。
export const slugInput = {
  minLength: 3,
  maxLength: 30,
  pattern: "[a-z0-9]+(-[a-z0-9]+)*",
  autoCapitalize: "none",
  autoComplete: "off",
  spellCheck: false,
  required: true,
} as const;

export const nameInput = { maxLength: 50, required: true } as const;
