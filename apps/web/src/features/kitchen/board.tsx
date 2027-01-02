"use client";

import { ArrowLeft, ArrowRight, Undo2, Volume2, VolumeX } from "lucide-react";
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
import { useOffScreen } from "./use-off-screen";
import { useStation } from "./use-station";
import { useWakeLock } from "./use-wake-lock";

const ALL = "all";
const turnStyle = "h-12 px-3 text-lg font-semibold tabular-nums pointer-coarse:h-12";

type Props = { brand: string; location: string; timeZone: string; orders: Order[]; stations: { id: string; name: string }[]; serverNow: number };

// 廚房要做的所有訂單，先開始等的在前面。平板以上一個畫面排滿：由上往下，滿了再往右，看不完時往右滑。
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

  const board = useRef<HTMLUListElement>(null);
  const offScreen = useOffScreen(board, list);

  const portions = list.reduce((sum, o) => sum + o.lines.reduce((s, l) => s + l.remaining, 0), 0);

  return (
    // data-fill：整頁剛好一個畫面高，見門市裝置的 layout。
    <div data-fill className="-m-2 flex min-h-0 flex-1 flex-col gap-2">
      <div className="flex min-h-12 items-center gap-2 max-md:flex-wrap">
        <h1 className="mr-auto shrink-0 text-xl font-semibold tabular-nums">
          <span className="sr-only">{t("title")} </span>
          {t("summary", { orders: list.length, portions })}
        </h1>
        {/* 放在工具列才不會蓋住訂單；手機要往下捲，所以固定在下方。外層一直都在，內容改變時螢幕閱讀器才會唸。 */}
        <div role="status" className="min-w-0 md:mr-auto max-md:fixed max-md:inset-x-2 max-md:bottom-2 max-md:z-10">
          {last && (
            <div className="flex items-center justify-between gap-3 rounded-lg border bg-background pl-3 max-md:py-1 max-md:pr-1 max-md:shadow-lg">
              <span className="min-w-0 truncate text-lg font-medium">{last.what}</span>
              <Button variant="secondary" className="h-12 px-4 text-lg pointer-coarse:h-12" onClick={() => send(last.undo, undefined)}>
                <Undo2 aria-hidden />
                {t("undo")}
              </Button>
            </div>
          )}
        </div>
        {/* 沒有出現在畫面上的訂單一定要寫出來，才不會漏做。 */}
        {offScreen.before > 0 && (
          <Button className={turnStyle} aria-label={t("moreBefore", { count: offScreen.before })} onClick={() => offScreen.turn(-1)}>
            <ArrowLeft aria-hidden />
            {t("before", { count: offScreen.before })}
          </Button>
        )}
        {offScreen.after > 0 && (
          <Button className={turnStyle} aria-label={t("moreAfter", { count: offScreen.after })} onClick={() => offScreen.turn(1)}>
            {t("after", { count: offScreen.after })}
            <ArrowRight aria-hidden />
          </Button>
        )}
        {stations.length > 0 && (
          <NativeSelect
            aria-label={t("station")}
            className="shrink-0"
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
        <Button variant="outline" size="lg" aria-pressed={chime.on} onClick={chime.toggle}>
          {chime.on ? <Volume2 aria-hidden /> : <VolumeX aria-hidden />}
          <span className="max-md:sr-only">{t("sound")}</span>
          <span className="text-muted-foreground">{t(chime.on ? "on" : "off")}</span>
        </Button>
      </div>
      <p role="status" className={chime.on && !chime.ready ? "text-sm font-medium text-destructive" : "sr-only"}>
        {chime.on && !chime.ready && t("soundBlocked")}
      </p>
      <FormError code={error.error} subject={error.subject} />
      {list.length === 0 && <p className="py-16 text-center text-2xl text-muted-foreground">{t("empty")}</p>}
      <ul
        ref={board}
        // 大螢幕通常掛在牆上，離得比較遠，所以整張訂單放大。
        className="max-md:space-y-2 md:min-h-0 md:flex-1 md:columns-[17.5rem] md:gap-2 md:overflow-x-auto md:[column-fill:auto] min-[1800px]:[zoom:1.2]"
      >
        {list.map((o) => (
          <li key={o.id} className="break-inside-avoid md:pb-2">
            <KitchenTicket ticket={o} timeZone={timeZone} now={now} busy={busy} onServe={serve} />
          </li>
        ))}
      </ul>
    </div>
  );
}
