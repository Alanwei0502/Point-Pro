"use client";

import { useTranslations } from "next-intl";
import { type ComponentProps, type ReactNode, useState } from "react";

import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";

// 和 FormDialog 的差別：成功後不關閉，改成顯示 action 回傳的連結（data.link）。連結只有這一次看得到。
export function OneTimeLinkDialog({
  trigger,
  submit,
  linkTitle,
  linkHint,
  action,
  children,
}: {
  trigger: string;
  submit: string;
  linkTitle: string;
  linkHint: string;
  action: ComponentProps<typeof ActionForm>["action"];
  children: ReactNode;
}) {
  const t = useTranslations("Common");
  const [open, setOpen] = useState(false);
  const [link, setLink] = useState<string>();
  const [copied, setCopied] = useState(false);

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        setOpen(next);
        if (next) {
          setLink(undefined);
          setCopied(false);
        }
      }}
    >
      <DialogTrigger render={<Button />}>{trigger}</DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{link ? linkTitle : trigger}</DialogTitle>
        </DialogHeader>
        {link ? (
          <div className="flex flex-col gap-3">
            <p className="text-sm text-muted-foreground">{linkHint}</p>
            <Input readOnly value={link} aria-label={linkTitle} onFocus={(event) => event.target.select()} />
            <Button
              onClick={async () => {
                await navigator.clipboard.writeText(link);
                setCopied(true);
              }}
            >
              {t(copied ? "copied" : "copy")}
            </Button>
          </div>
        ) : (
          <ActionForm action={action} onSuccess={(state) => setLink(state.data?.link)} className="flex flex-col gap-4">
            {children}
            <SubmitButton>{submit}</SubmitButton>
          </ActionForm>
        )}
      </DialogContent>
    </Dialog>
  );
}
