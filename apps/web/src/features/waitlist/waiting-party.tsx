import { useTranslations } from "next-intl";

import { ButtonLink } from "@/components/button-link";
import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { FormDialog } from "@/components/forms/form-dialog";
import { Badge } from "@/components/ui/badge";
import type { components } from "@/lib/api/schema";
import { waitedMinutes } from "@/lib/kitchen";

import { callParty, removeParty } from "./actions";

type Props = { brand: string; location: string; entry: components["schemas"]["WaitlistEntry"]; now: number };

// 候位的一組客人。叫號之後下一步是入座，所以最顯眼的按鈕跟著換。
export function WaitingParty({ brand, location, entry, now }: Props) {
  const t = useTranslations();
  const { id, number, name, phone, partySize, joinedAt, calledAt } = entry;
  const subject = `#${number} ${name}`;
  const seat = new URLSearchParams({ waitlist: id, party: String(partySize) });

  return (
    <li className="flex flex-wrap items-center gap-x-3 gap-y-1 py-1.5 pr-1.5 pl-3">
      <span className="min-w-14 text-3xl font-bold tabular-nums">#{number}</span>
      <div className="mr-auto min-w-40">
        <p className="flex flex-wrap items-center gap-x-2 text-xl font-semibold">
          {name}
          <span>{t("Floor.people", { count: partySize })}</span>
          {calledAt && <Badge>{t("Waitlist.called", { minutes: waitedMinutes(calledAt, now) })}</Badge>}
        </p>
        <p className="text-lg/6 text-muted-foreground">
          {t("Waitlist.waited", { minutes: waitedMinutes(joinedAt, now) })}
          {phone && (
            <>
              {" · "}
              <a href={`tel:${phone.replace(/[^0-9+]/g, "")}`} className="inline-block py-2.5 underline underline-offset-4">
                {phone}
              </a>
            </>
          )}
        </p>
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <FormDialog
          trigger={t("Waitlist.remove")}
          triggerProps={{ variant: "ghost", size: "lg", className: "text-lg text-muted-foreground" }}
          subject={subject}
          title={t("Waitlist.removeTitle", { name: subject })}
          submit={t("Waitlist.remove")}
          submitProps={{ variant: "destructive" }}
          action={removeParty.bind(null, brand, location, id)}
        >
          <p className="text-sm pos:text-lg">{t("Waitlist.removeHint")}</p>
        </FormDialog>
        <ActionForm action={callParty.bind(null, brand, location, id)}>
          <SubmitButton
            size="lg"
            className="min-w-28 text-xl font-semibold"
            variant={calledAt ? "outline" : "default"}
            aria-label={t("Common.actionOn", { action: t(calledAt ? "Waitlist.callAgain" : "Waitlist.call"), name: subject })}
          >
            {t(calledAt ? "Waitlist.callAgain" : "Waitlist.call")}
          </SubmitButton>
        </ActionForm>
        <ButtonLink
          href={`/pos/seat?${seat}`}
          size="lg"
          className="min-w-28 text-xl font-semibold"
          variant={calledAt ? "default" : "outline"}
          aria-label={t("Common.actionOn", { action: t("Floor.seat"), name: subject })}
        >
          {t("Floor.seat")}
        </ButtonLink>
      </div>
    </li>
  );
}
