"use client";

import { cn } from "cn";
import { Volume2, VolumeX } from "lucide-react";
import { useTranslations } from "next-intl";
import { type ReactNode, useEffect, useMemo, useRef, useState } from "react";

import { Button } from "@/components/ui/button";
import { useChime } from "@/features/kitchen/use-chime";
import { useNow } from "@/features/kitchen/use-now";
import { useWakeLock } from "@/features/kitchen/use-wake-lock";
import { boardAt, type Call, callOrder } from "@/lib/pickup-board";

// 掛在店裡給客人看的號碼。字要大到隔幾公尺也看得到，操作的按鈕收在角落。
export function PickupBoard({ calls, serverNow, leave }: { calls: Call[]; serverNow: number; leave: ReactNode }) {
  const t = useTranslations("PickupBoard");
  const now = useNow(serverNow);
  const chime = useChime();
  useWakeLock();

  const { preparing, ready } = useMemo(() => boardAt(calls, now), [calls, now]);
  const ids = ready.map((c) => c.id);

  const [order, setOrder] = useState(() => callOrder([], ids));
  const next = callOrder(order, ids);
  if (next.join() !== order.join()) {
    setOrder(next);
  }

  // 剛打開畫面時不響；退回之後再做好的要再響一次。
  const called = useRef<string[]>(undefined);
  const { ring } = chime;
  useEffect(() => {
    const before = called.current;
    called.current = ready.map((c) => c.id);
    if (before && called.current.some((id) => !before.includes(id))) {
      ring();
    }
  }, [ready, ring]);

  return (
    <main className="flex flex-1 flex-col gap-4 p-4 lg:p-6">
      <div className="flex flex-wrap items-center gap-2">
        <h1 className="mr-auto text-xl font-semibold tracking-tight">{t("title")}</h1>
        <p role="status" className={chime.on && !chime.ready ? "text-sm font-medium text-destructive" : "sr-only"}>
          {chime.on && !chime.ready && t("soundBlocked")}
        </p>
        <Button variant="outline" size="lg" aria-pressed={chime.on} onClick={chime.toggle}>
          {chime.on ? <Volume2 aria-hidden /> : <VolumeX aria-hidden />}
          {t("sound")}
          <span className="text-muted-foreground">{t(chime.on ? "on" : "off")}</span>
        </Button>
        {leave}
      </div>
      {preparing.length + ready.length === 0 ? (
        <p className="m-auto text-center text-4xl text-muted-foreground">{t("empty")}</p>
      ) : (
        <div className="grid flex-1 gap-4 md:grid-cols-[2fr_3fr]">
          <Column title={t("preparing")}>
            {preparing.map((c) => (
              <li key={c.id} className="text-5xl font-semibold text-muted-foreground lg:text-7xl">
                {c.number}
              </li>
            ))}
          </Column>
          <Column title={t("ready")} className="border-primary">
            {next.map((id, i) => (
              <li key={id} className={cn("font-bold", i === 0 ? "w-full text-8xl lg:text-[12rem] lg:leading-none" : "text-6xl lg:text-8xl")}>
                {ready.find((c) => c.id === id)?.number}
              </li>
            ))}
          </Column>
        </div>
      )}
    </main>
  );
}

function Column({ title, className, children }: { title: string; className?: string; children: ReactNode }) {
  return (
    <section aria-label={title} className={cn("rounded-xl border-2 p-4 lg:p-6", className)}>
      <h2 className="text-3xl font-semibold lg:text-4xl">{title}</h2>
      <ul className="mt-6 flex flex-wrap items-baseline gap-x-10 gap-y-6 tabular-nums">{children}</ul>
    </section>
  );
}
