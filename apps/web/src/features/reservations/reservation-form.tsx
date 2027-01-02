import { useTranslations } from "next-intl";

import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { Field, nameInput } from "@/components/forms/field";
import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";
import type { components } from "@/lib/api/schema";

import { createReservation, updateReservation } from "./actions";
import type { Draft, Target } from "./board";
import { seatsOf } from "./day";

// 新增或修改訂位。日期、時間與桌子在旁邊的畫面上選，這裡只顯示選了什麼。
export function ReservationForm({
  target: { via, brand, location },
  draft: { editing, partySize },
  when,
  picked,
  room,
  onPartySize,
  onDone,
  onDiscard,
}: {
  target: Target;
  draft: Draft;
  // 選好的時間；還沒選到可以訂的時間就沒有。
  when: { startsAt: string; label: string } | undefined;
  picked: components["schemas"]["Table"][];
  // 這個時間所有空桌的座位數。
  room: number;
  onPartySize: (value: string) => void;
  onDone: (id: string) => void;
  onDiscard: () => void;
}) {
  const t = useTranslations();
  const seats = seatsOf(picked);
  const party = Number(partySize);
  const missing = picked.length > 0 ? Math.max(party - seats, 0) : 0;
  const noRoom = when !== undefined && room < party;

  return (
    <ActionForm
      action={
        editing
          ? updateReservation.bind(null, via, brand, location, editing.id)
          : createReservation.bind(null, via, brand, location)
      }
      onSuccess={(state) => state.data && onDone(state.data.id)}
      withRequestId
      className="flex flex-col gap-4 pos:gap-3"
    >
      <input type="hidden" name="startsAt" value={when?.startsAt ?? ""} />
      {picked.map((table) => (
        <input key={table.id} type="hidden" name="table" value={table.id} />
      ))}
      <div role="status" className="rounded-md bg-muted p-3 text-sm pos:py-2 pos:text-lg">
        <p className="font-medium tabular-nums pos:text-xl pos:font-semibold">{when?.label ?? t("Reservations.pickTime")}</p>
        {when && (
          <p className={noRoom || missing > 0 ? "text-destructive" : "text-muted-foreground"}>
            {noRoom
              ? t("Reservations.noRoom", { count: party })
              : missing > 0
                ? t("Reservations.tooSmall", { count: missing })
                : picked.length > 0
                  ? t("Reservations.chosen", { tables: picked.map((x) => x.name).join("、"), seats })
                  : t("Reservations.autoTables")}
          </p>
        )}
      </div>
      <Field
        name="partySize"
        label={t("Booking.partySize")}
        type="number"
        min={1}
        max={50}
        value={partySize}
        onChange={(event) => onPartySize(event.target.value)}
        required
      />
      <Field name="name" label={t("Booking.name")} defaultValue={editing?.name} autoComplete="off" {...nameInput} />
      <Field
        name="phone"
        label={t("Booking.phone")}
        type="tel"
        pattern="[0-9+\(\) \-]{6,20}"
        defaultValue={editing?.phone}
        autoComplete="off"
        required
      />
      <Field
        name="email"
        label={t("Reservations.email")}
        hint={t("Reservations.emailHint")}
        type="email"
        maxLength={254}
        defaultValue={editing?.email}
        autoComplete="off"
      />
      <Field name="note" label={t("Booking.note")}>
        <Textarea id="note" name="note" maxLength={300} defaultValue={editing?.note} />
      </Field>
      <div className="flex gap-2">
        <SubmitButton disabled={!when || noRoom || missing > 0}>
          {t(editing ? "Reservations.save" : "Reservations.add")}
        </SubmitButton>
        <Button type="button" variant="ghost" onClick={onDiscard}>
          {t("Reservations.discard")}
        </Button>
      </div>
    </ActionForm>
  );
}
