"use client";

import { cn } from "cn";
import { useTranslations } from "next-intl";
import { type ComponentProps, type ReactNode, useState } from "react";

import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog";

import { ActionForm, SubmitButton } from "./action-form";

// 按鈕打開對話框，裡面是一張表單；成功後自動關閉。
export function FormDialog({
  trigger,
  triggerProps,
  subject,
  title,
  submit,
  submitProps,
  action,
  withRequestId,
  className,
  children,
}: {
  trigger: string;
  triggerProps?: ComponentProps<typeof Button>;
  // 列表裡每一列都有同樣的按鈕時，說明是哪一列。螢幕閱讀器會唸「刪除：蛤蠣湯」。
  subject?: string;
  title: string;
  submit: string;
  submitProps?: ComponentProps<typeof Button>;
  action: ComponentProps<typeof ActionForm>["action"];
  withRequestId?: boolean;
  className?: string;
  children: ReactNode;
}) {
  const t = useTranslations("Common");
  const [open, setOpen] = useState(false);
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger
        render={<Button aria-label={subject && t("actionOn", { action: trigger, name: subject })} {...triggerProps} />}
      >
        {trigger}
      </DialogTrigger>
      <DialogContent className={cn("max-h-[90dvh] overflow-y-auto", className)}>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
        </DialogHeader>
        <ActionForm action={action} withRequestId={withRequestId} onSuccess={() => setOpen(false)} className="flex flex-col gap-4 pos:gap-3">
          {children}
          <SubmitButton {...submitProps}>{submit}</SubmitButton>
        </ActionForm>
      </DialogContent>
    </Dialog>
  );
}
