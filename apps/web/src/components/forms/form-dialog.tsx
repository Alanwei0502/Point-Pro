"use client";

import { type ComponentProps, type ReactNode, useState } from "react";

import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog";

import { ActionForm, SubmitButton } from "./action-form";

// 按鈕打開對話框，裡面是一張表單；成功後自動關閉。
export function FormDialog({
  trigger,
  triggerProps,
  title,
  submit,
  submitProps,
  action,
  children,
}: {
  trigger: ReactNode;
  triggerProps?: ComponentProps<typeof Button>;
  title: string;
  submit: string;
  submitProps?: ComponentProps<typeof Button>;
  action: ComponentProps<typeof ActionForm>["action"];
  children: ReactNode;
}) {
  const [open, setOpen] = useState(false);
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger render={<Button {...triggerProps} />}>{trigger}</DialogTrigger>
      <DialogContent className="max-h-[90dvh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
        </DialogHeader>
        <ActionForm action={action} onSuccess={() => setOpen(false)} className="flex flex-col gap-4">
          {children}
          <SubmitButton {...submitProps}>{submit}</SubmitButton>
        </ActionForm>
      </DialogContent>
    </Dialog>
  );
}
