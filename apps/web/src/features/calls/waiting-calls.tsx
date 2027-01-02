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
    <ul aria-label={t("waiting")} className="divide-y divide-destructive/40 rounded-lg border-2 border-destructive bg-destructive/5">
      {calls.map((c) => {
        const tables = c.tables.join("、");
        return (
          <li key={`${c.visitId}-${c.kind}`} className="flex flex-wrap items-center gap-x-2 py-1 pr-1 pl-3">
            <BellRing aria-hidden className="size-6 shrink-0 text-destructive" />
            <div className="mr-auto min-w-0">
              <Link href={`/pos/visits/${c.visitId}`} className="text-2xl/7 font-bold hover:underline">
                {tables}
              </Link>{" "}
              <span className="text-lg font-semibold">{t(`kind.${c.kind}`)}</span>
              <p className="text-base/5 text-muted-foreground">{t("waited", { minutes: waitedMinutes(c.calledAt, now) })}</p>
            </div>
            <ActionForm action={answerCall.bind(null, brand, location, c.visitId, c.kind)}>
              <SubmitButton variant="outline" aria-label={t("answerFor", { tables, kind: t(`kind.${c.kind}`) })}>
                {t("answer")}
              </SubmitButton>
            </ActionForm>
          </li>
        );
      })}
    </ul>
  );
}
