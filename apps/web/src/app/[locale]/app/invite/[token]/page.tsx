import { getTranslations } from "next-intl/server";

import { AccountMenu } from "@/components/account-menu";
import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { load } from "@/lib/api/load";
import { sessionApi } from "@/lib/auth/session";
import { titled } from "@/lib/page-title";

import { acceptInvitation } from "./actions";

export const generateMetadata = titled("Invite.accept");

// 收到邀請連結的人。沒有登入時 proxy 會先帶去登入，登入後再回到這裡。
export default async function InvitePage({ params }: PageProps<"/[locale]/app/invite/[token]">) {
  const { token } = await params;
  const api = await sessionApi();
  const [invitation, t] = await Promise.all([
    load(api.POST("/invitations/preview", { body: { token } })),
    getTranslations(),
  ]);

  return (
    <main className="mx-auto flex w-full max-w-lg flex-1 flex-col gap-8 px-4 py-12">
      <div className="self-end">
        <AccountMenu />
      </div>
      <div className="flex flex-col gap-2">
        <h1 className="text-2xl font-semibold tracking-tight">
          {t("Invite.title", { brand: invitation.brandName })}
        </h1>
        <p className="text-muted-foreground">
          {t("Invite.description", { name: invitation.displayName, role: t(`Role.${invitation.role}`) })}
        </p>
      </div>
      <ActionForm action={acceptInvitation.bind(null, token)} className="flex flex-col gap-4">
        <SubmitButton size="lg">{t("Invite.accept")}</SubmitButton>
      </ActionForm>
    </main>
  );
}
