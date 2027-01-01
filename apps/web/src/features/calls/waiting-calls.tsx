import { BellRing } from "lucide-react";
import { useTranslations } from "next-intl";

import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { Link } from "@/components/link";
import type { WaitingCall } from "@/lib/calls";
import { waitedMinutes } from "@/lib/kitchen";

import { answerCall } from "./actions";

type Props = { brand: string; location: string; calls: WaitingCall[]; now: number };

// 正在等店員的客人，等最久的排前面。
export function WaitingCalls({ brand, location, calls, now }: Props) {
  const t = useTranslations("StaffCall");
  if (calls.length === 0) {
    return null;
  }
  return (
    <ul aria-label={t("waiting")} className="divide-y rounded-lg border border-destructive/40 bg-destructive/5">
      {calls.map((c) => {
        const tables = c.tables.join("、");
        return (
          <li key={`${c.visitId}-${c.kind}`} className="flex flex-wrap items-center gap-x-3 gap-y-2 p-3">
            <BellRing aria-hidden className="size-5 shrink-0 text-destructive" />
            <Link href={`/pos/visits/${c.visitId}`} className="text-lg font-semibold hover:underline">
              {tables}
            </Link>
            <span className="font-medium">{t(`kind.${c.kind}`)}</span>
            <span className="mr-auto text-sm text-muted-foreground">
              {t("waited", { minutes: waitedMinutes(c.calledAt, now) })}
            </span>
            <ActionForm action={answerCall.bind(null, brand, location, c.visitId, c.kind)}>
              <SubmitButton variant="outline" size="lg" aria-label={t("answerFor", { tables, kind: t(`kind.${c.kind}`) })}>
                {t("answer")}
              </SubmitButton>
            </ActionForm>
          </li>
        );
      })}
    </ul>
  );
}
