"use client";

import { cn } from "cn";
import { Check } from "lucide-react";
import { useTranslations } from "next-intl";
import { type CSSProperties, useEffect, useRef, useState } from "react";

import { Cook } from "./illustrations";
import { KitchenCard, TerminalHeader } from "./screen";
import { PlayButton } from "./tablet-demo";
import { type KitchenEvent, kitchenFrames } from "./timeline";
import { usePlayback } from "./use-playback";

// 內場示範：廚房牆上的畫面跟著訂單與出餐更新，左邊列出剛剛發生的事。
export function KitchenDemo() {
  const t = useTranslations("Site.kitchen");
  const root = useRef<HTMLDivElement>(null);
  const [index, setIndex] = useState(0);
  const { playing, running, toggle } = usePlayback(root);
  const frame = kitchenFrames[index];

  useEffect(() => {
    if (!running) {
      return;
    }
    const timer = setTimeout(() => setIndex((index + 1) % kitchenFrames.length), kitchenFrames[index].hold);
    return () => clearTimeout(timer);
  }, [index, running]);

  const events = kitchenFrames
    .slice(0, index + 1)
    .flatMap(({ event }, i) => (event ? [{ event, key: i }] : []))
    .slice(-4)
    .reverse();
  // 廚師看著剛更新的那一張。
  const looking = frame.tickets.findIndex((ticket) => ticket.number === frame.changed);

  return (
    <div
      ref={root}
      className="demo grid gap-10 lg:grid-cols-[minmax(0,22rem)_minmax(0,1fr)] lg:gap-14"
      data-running={running || undefined}
    >
      <div className="flex flex-col gap-6">
        <h2 className="text-3xl leading-tight font-semibold tracking-tight text-balance md:text-4xl">{t("title")}</h2>
        <p className="text-lg text-pretty text-muted-foreground">{t("text")}</p>
        <div className="flex items-center gap-3">
          <PlayButton playing={playing} onClick={toggle} />
          {/* 手機放不下整串，只顯示最新的一則。 */}
          {events.length > 0 && (
            <p aria-hidden key={events[0].key} className="demo-latest flex min-w-0 items-center gap-2 text-sm lg:hidden">
              <EventMark event={events[0].event} />
              <span className="truncate">
                <EventText event={events[0].event} />
              </span>
            </p>
          )}
        </div>
        <ul aria-hidden className="flex h-44 flex-col gap-2 overflow-hidden max-lg:hidden">
          {events.map(({ event, key }) => (
            <li key={key} className="demo-event flex items-center gap-3 rounded-lg border px-3 py-2 text-sm">
              <EventMark event={event} />
              <EventText event={event} />
            </li>
          ))}
        </ul>
      </div>

      <div aria-hidden className="demo-device relative select-none">
        <div className="rounded-[calc(var(--u)*18)] bg-neutral-800 p-[calc(var(--u)*10)] shadow-2xl ring-1 ring-white/15">
          <div className="relative aspect-5/9 overflow-hidden rounded-[calc(var(--u)*10)] bg-background text-sm @xl:aspect-16/9">
            <TerminalHeader active="Pos.kitchen" />
            <KitchenTickets frame={frame} />
          </div>
        </div>
        <Cook
          className="demo-cook"
          style={{ "--look": looking < 0 ? 0 : looking - 1 } as CSSProperties}
        />
        <span className="demo-steam" />
        <span className="demo-steam" />
        <span className="demo-steam" />
      </div>
    </div>
  );
}

function minuteOfDay(at: string) {
  const [hour, minute] = at.split(":").map(Number);
  return hour * 60 + minute;
}

function KitchenTickets({ frame }: { frame: (typeof kitchenFrames)[number] }) {
  const { event } = frame;
  // 示範裡沒有時鐘，把最新那張訂單的時間當成現在。
  const now = Math.max(...frame.tickets.map((ticket) => minuteOfDay(ticket.at)));
  return (
    <div className="relative m-2">
      {frame.tickets.map((ticket, i) => (
        <div key={ticket.number} className="demo-slot" style={{ "--i": i } as CSSProperties}>
          <div className="demo-arrive relative">
            <KitchenCard
              ticket={ticket}
              waited={now - minuteOfDay(ticket.at)}
              justServed={event?.type === "served" && event.table === ticket.table ? event.dish : undefined}
              className={cn(
                "transition-[border-color,opacity] duration-500",
                ticket.fresh && "border-(--spark)",
                ticket.done && "opacity-40",
              )}
            />
            {ticket.done && (
              <span className="demo-stamp">
                <Check strokeWidth={3} />
              </span>
            )}
          </div>
        </div>
      ))}
    </div>
  );
}

function EventMark({ event }: { event: KitchenEvent }) {
  if (event.type === "done") {
    return <Check className="size-4 shrink-0 text-(--spark)" />;
  }
  return (
    <span className="flex size-4 shrink-0 items-center justify-center">
      <span className={cn("size-2 rounded-full", event.type === "new" ? "bg-(--spark)" : "border-2 border-(--spark)")} />
    </span>
  );
}

function EventText({ event }: { event: KitchenEvent }) {
  const t = useTranslations("Site");
  if (event.type === "served") {
    const { table, served, ordered, dish } = event;
    return t("kitchen.events.served", { table, item: t(`demo.items.${dish}`), served, ordered });
  }
  return t(`kitchen.events.${event.type}`, { table: event.table, number: event.number });
}
