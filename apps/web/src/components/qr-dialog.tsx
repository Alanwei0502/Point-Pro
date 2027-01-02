"use client";

import { useTranslations } from "next-intl";
import { type ComponentProps, useState } from "react";

import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { QrCode } from "@/components/qr-code";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";

type Props = {
  trigger: string;
  title: string;
  hint: string;
  action: ComponentProps<typeof ActionForm>["action"];
};

// 每次按下都向 API 要一個新的網址（action 回傳的 data.url），再畫成 QR code 給顧客掃。
export function QrDialog({ trigger, title, hint, action }: Props) {
  const t = useTranslations("Common");
  const [url, setUrl] = useState<string>();
  return (
    <>
      <ActionForm action={action} onSuccess={(state) => setUrl(state.data?.url)}>
        <SubmitButton variant="outline">{trigger}</SubmitButton>
      </ActionForm>
      <Dialog open={url !== undefined} onOpenChange={(open) => !open && setUrl(undefined)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{title}</DialogTitle>
          </DialogHeader>
          {url && <QrCode value={url} label={title} />}
          <p className="text-center text-sm text-muted-foreground pos:text-lg">{hint}</p>
          {url && (
            <a href={url} target="_blank" rel="noreferrer" className="text-center text-sm underline pos:text-base underline-offset-4">
              {t("openLink")}
            </a>
          )}
        </DialogContent>
      </Dialog>
    </>
  );
}
