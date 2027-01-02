"use client";

import { Undo2, Volume2, VolumeX } from "lucide-react";
import { useTranslations } from "next-intl";
import { useEffect, useMemo, useOptimistic, useRef, useState, useTransition } from "react";

import { FormError } from "@/components/forms/action-form";
import { Button } from "@/components/ui/button";
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select";
import type { ActionState } from "@/lib/action-state";
import { arrivals, inStation, type Order, serveAll, type ServedChange, type TicketLine, tickets } from "@/lib/kitchen";
import { replyOf } from "@/lib/reply";

import { setServed } from "./actions";
import { KitchenTicket } from "./ticket";
import { useChime } from "./use-chime";
import { useNow } from "./use-now";
import { useStation } from "./use-station";
import { useWakeLock } from "./use-wake-lock";

const ALL = "all";

type Props = { brand: string; location: string; timeZone: string; orders: Order[]; stations: { id: string; name: string }[]; serverNow: number };

// 廚房要做的所有訂單，先開始等的在前面。
export function KitchenBoard({ brand, location, timeZone, orders, stations, serverNow }: Props) {
  const t = useTranslations("Kitchen");
  const now = useNow(serverNow);
  const chime = useChime();
  useWakeLock();

  const [station, chooseStation] = useStation(stations);
  const list = useMemo(
    () => tickets(orders, now, station === undefined ? undefined : inStation(station, stations)),
    [orders, now, station, stations],
  );
  const seen = useRef<ReadonlySet<string>>(undefined);
  // 換一區看時，那一區原本就有的訂單不是新來的。要放在下面的提示音之前執行。
  useEffect(() => {
    seen.current = undefined;
  }, [station]);
  const { ring } = chime;
  useEffect(() => {
    const next = arrivals(seen.current, list.map((o) => o.id));
    seen.current = next.seen;
    if (next.fresh.length > 0) {
      ring();
    }
  }, [list, ring]);

  const [, startTransition] = useTransition();
  // 按下去立刻變淡，不用等伺服器回應；讀到新的內容後自動清掉。
  const [busy, setBusy] = useOptimistic<string[], string[]>([], (current, items) => [...current, ...items]);
  const [error, setError] = useState<ActionState>({});
  const [last, setLast] = useState<{ what: string; undo: ServedChange[] }>();

  const send = (changes: ServedChange[], next: typeof last) =>
    startTransition(async () => {
      setBusy(changes.map((c) => c.item));
      const result: ActionState = await replyOf(setServed(brand, location, changes));
      startTransition(() => {
        setError(result);
        setLast(result.error ? undefined : next);
      });
    });
  const serve = (where: string, lines: TicketLine[], count?: number) => {
    const { changes, undo } = serveAll(lines, count);
    const what =
      lines.length === 1
        ? t("servedOne", { where, name: lines[0].name, count: count ?? lines[0].remaining })
        : t("servedAll", { where });
    send(changes, { what, undo });
  };

  const portions = list.reduce((sum, o) => sum + o.lines.reduce((s, l) => s + l.remaining, 0), 0);

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <h1 className="text-xl font-semibold tracking-tight">{t("title")}</h1>
        <p className="text-muted-foreground tabular-nums">{t("summary", { orders: list.length, portions })}</p>
        {stations.length > 0 && (
          <NativeSelect
            aria-label={t("station")}
            className="ml-auto"
            value={station ?? ALL}
            onChange={(event) => chooseStation(event.target.value === ALL ? undefined : event.target.value)}
          >
            <NativeSelectOption value={ALL}>{t("allStations")}</NativeSelectOption>
            {stations.map((s) => (
              <NativeSelectOption key={s.id} value={s.id}>
                {s.name}
              </NativeSelectOption>
            ))}
            <NativeSelectOption value="">{t("otherStation")}</NativeSelectOption>
          </NativeSelect>
        )}
        <Button variant="outline" size="lg" className={stations.length > 0 ? undefined : "ml-auto"} aria-pressed={chime.on} onClick={chime.toggle}>
          {chime.on ? <Volume2 aria-hidden /> : <VolumeX aria-hidden />}
          {t("sound")}
          <span className="text-muted-foreground">{t(chime.on ? "on" : "off")}</span>
        </Button>
      </div>
      <p role="status" className={chime.on && !chime.ready ? "text-sm font-medium text-destructive" : "sr-only"}>
        {chime.on && !chime.ready && t("soundBlocked")}
      </p>
      <FormError code={error.error} subject={error.subject} />
      {list.length === 0 && <p className="py-16 text-center text-2xl text-muted-foreground">{t("empty")}</p>}
      <ul className="grid grid-cols-[repeat(auto-fill,minmax(min(100%,20rem),1fr))] items-start gap-3">
        {list.map((o) => (
          <li key={o.id}>
            <KitchenTicket ticket={o} timeZone={timeZone} now={now} busy={busy} onServe={serve} />
          </li>
        ))}
      </ul>
      {/* 外層一直都在，內容改變時螢幕閱讀器才會唸。 */}
      <div role="status" className="sticky bottom-3 z-10 mx-auto max-w-full">
        {last && (
          <div className="flex items-center gap-4 rounded-xl border bg-background py-2 pr-2 pl-4 shadow-lg">
            <span className="min-w-0 truncate font-medium">{last.what}</span>
            <Button variant="outline" size="lg" className="h-12 text-base" onClick={() => send(last.undo, undefined)}>
              <Undo2 aria-hidden />
              {t("undo")}
            </Button>
          </div>
        )}
      </div>
    </div>
  );
}
