import { getTranslations } from "next-intl/server";

import { ButtonLink } from "@/components/button-link";
import { FormDialog } from "@/components/forms/form-dialog";
import { RefreshEvery } from "@/components/refresh-every";
import { guestApi } from "@/lib/api/guest";
import { load } from "@/lib/api/load";
import { titled } from "@/lib/page-title";

import { leaveWaitlist } from "./actions";

// 網址本身就是憑證：不讓搜尋引擎收錄，也不把網址帶給外部網站。
export const generateMetadata = titled("GuestWaitlist.mine", { robots: { index: false }, referrer: "no-referrer" });

// 客人自己的候位進度，開著就會更新。
export default async function MyWaitlistPage({ params }: PageProps<"/[locale]/shop/[brand]/w/[token]">) {
  const { token } = await params;
  const api = await guestApi();
  const [entry, t] = await Promise.all([load(api.POST("/waitlist/lookup", { body: { token } })), getTranslations("GuestWaitlist")]);
  const { status, number, partySize, ahead } = entry;
  const waiting = status === "waiting" || status === "called";

  return (
    <main className="mx-auto flex w-full max-w-lg flex-1 flex-col gap-8 px-4 py-10">
      <header className="flex flex-col gap-2">
        <p className="text-muted-foreground">
          {entry.brandName} {entry.locationName}
        </p>
        {/* 狀態自己改變時，螢幕閱讀器才會唸。不能直接寫在 h1 上，那樣就不是標題了。 */}
        <div role="status" className="flex flex-col gap-2">
          <h1 className="text-3xl font-semibold tracking-tight">{t(`status.${status}`, { count: ahead })}</h1>
          <p className="text-muted-foreground">{t(`statusHint.${status}`)}</p>
        </div>
      </header>
      <dl className="grid grid-cols-[auto_1fr] items-baseline gap-x-6 gap-y-2">
        <dt className="text-muted-foreground">{t("number")}</dt>
        <dd className="text-5xl font-semibold tabular-nums">#{number}</dd>
        <dt className="text-muted-foreground">{t("partySize")}</dt>
        <dd>{t("people", { count: partySize })}</dd>
      </dl>
      {waiting && (
        <>
          <div className="flex flex-col items-start gap-3">
            <p className="text-sm text-muted-foreground">{t("keepOpen")}</p>
            <FormDialog
              trigger={t("cancel")}
              triggerProps={{ variant: "outline" }}
              title={t("cancel")}
              submit={t("cancel")}
              submitProps={{ variant: "destructive" }}
              action={leaveWaitlist.bind(null, token)}
            >
              <p className="text-sm">{t("cancelConfirm")}</p>
            </FormDialog>
          </div>
          <RefreshEvery seconds={15} />
        </>
      )}
      {status === "closed" && (
        <ButtonLink href={`/${entry.locationSlug}/waitlist`} variant="outline" className="self-start">
          {t("again")}
        </ButtonLink>
      )}
    </main>
  );
}
