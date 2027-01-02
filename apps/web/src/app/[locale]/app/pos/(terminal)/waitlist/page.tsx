import { getTranslations } from "next-intl/server";

import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { Field, nameInput } from "@/components/forms/field";
import { FormDialog } from "@/components/forms/form-dialog";
import { QrDialog } from "@/components/qr-dialog";
import { RefreshEvery } from "@/components/refresh-every";
import { PartySize } from "@/features/seating/party-size";
import { guestWaitlistLink, joinWaitlist, setGuestWaitlist } from "@/features/waitlist/actions";
import { WaitingParty } from "@/features/waitlist/waiting-party";
import { titled } from "@/lib/page-title";
import { getTerminal, getWaitlist } from "@/lib/pos";

export const generateMetadata = titled("Waitlist.title");

// 客滿時在等空桌的客人，先登記的排前面。店員可以先帶後面的：空出來的桌子不一定坐得下第一組。
export default async function WaitlistPage() {
  const [{ brand, location }, { guestsCanJoin, entries }, t] = await Promise.all([getTerminal(), getWaitlist(), getTranslations("Waitlist")]);
  const now = new Date().getTime();

  return (
    <div className="flex flex-col gap-2">
      {/* 等了多久會自己改變，不是有人改了資料才更新。 */}
      <RefreshEvery seconds={60} />
      <div className="flex items-center justify-between gap-2">
        <h1 className="text-2xl font-bold">{t("title")}</h1>
        <FormDialog
          trigger={t("join")}
          triggerProps={{ size: "lg", className: "min-w-40 text-2xl font-semibold" }}
          title={t("join")}
          submit={t("submit")}
          action={joinWaitlist.bind(null, brand.slug, location.slug)}
          withRequestId
        >
          <PartySize initial={2} />
          <Field name="name" label={t("name")} autoComplete="off" {...nameInput} />
          <Field name="phone" label={t("phone")} hint={t("phoneHint")} type="tel" autoComplete="off" pattern="[0-9+\(\) \-]{6,20}" />
        </FormDialog>
      </div>
      <div className="flex flex-wrap items-center gap-2 rounded-lg border py-1 pr-1 pl-3">
        <p className="mr-auto text-lg/6">{t(guestsCanJoin ? "guestsCanJoin" : "guestsCannotJoin")}</p>
        {guestsCanJoin && (
          <QrDialog
            trigger={t("qr")}
            title={t("qrTitle")}
            hint={t("qrHint")}
            action={guestWaitlistLink.bind(null, brand.slug, location.slug)}
          />
        )}
        <ActionForm action={setGuestWaitlist.bind(null, brand.slug, location.slug, !guestsCanJoin)}>
          <SubmitButton variant="outline">{t(guestsCanJoin ? "stopGuests" : "allowGuests")}</SubmitButton>
        </ActionForm>
      </div>
      {entries.length === 0 ? (
        <p className="py-8 text-center text-2xl text-muted-foreground">{t("empty")}</p>
      ) : (
        <ul aria-label={t("title")} className="divide-y rounded-lg border">
          {entries.map((e) => (
            <WaitingParty key={e.id} brand={brand.slug} location={location.slug} entry={e} now={now} />
          ))}
        </ul>
      )}
    </div>
  );
}
