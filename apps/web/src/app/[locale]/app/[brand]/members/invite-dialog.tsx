"use client";

import { useTranslations } from "next-intl";
import { type ComponentProps, type ReactNode, useState } from "react";

import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";

// 和 FormDialog 的差別：成功後不關閉，改成顯示邀請連結。連結只有這一次看得到。
export function InviteDialog({
  action,
  children,
}: {
  action: ComponentProps<typeof ActionForm>["action"];
  children: ReactNode;
}) {
  const t = useTranslations("Members");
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
      <DialogTrigger render={<Button />}>{t("invite")}</DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t(link ? "linkTitle" : "invite")}</DialogTitle>
        </DialogHeader>
        {link ? (
          <div className="flex flex-col gap-3">
            <p className="text-sm text-muted-foreground">{t("linkHint")}</p>
            <Input readOnly value={link} aria-label={t("linkTitle")} onFocus={(event) => event.target.select()} />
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
            <SubmitButton>{t("createLink")}</SubmitButton>
          </ActionForm>
        )}
      </DialogContent>
    </Dialog>
  );
}
