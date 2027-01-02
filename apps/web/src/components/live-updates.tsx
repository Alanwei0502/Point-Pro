"use client";

import { cn } from "cn";
import { useFormatter, useTranslations } from "next-intl";
import { useRouter } from "next/navigation";
import { type ReactNode, useEffect, useState } from "react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { coalesce } from "@/lib/coalesce";
import { CHANGED, watchLive } from "@/lib/live";

// 忙的時候一秒內可能有好幾筆變動，合併成一次重新讀取。
const REFRESH_MS = 1_000;

// 門市的資料有變動時，重新讀取目前的畫面；連線中斷時，提示畫面停在什麼時候。
// 放在 layout，切換分頁時連線不會中斷。className 是提示的留白，依放的位置而定；children 是提示後面接著的內容。
export function LiveUpdates({ url, className, children }: { url: string; className?: string; children?: ReactNode }) {
  const router = useRouter();
  const t = useTranslations("Live");
  const format = useFormatter();
  const [lostSince, setLostSince] = useState<Date>();

  useEffect(() => {
    const refresh = coalesce(() => {
      router.refresh();
      window.dispatchEvent(new Event(CHANGED));
    }, REFRESH_MS);
    const stop = watchLive(() => new EventSource(url), { onChange: refresh.trigger, onLost: setLostSince });
    return () => {
      stop();
      refresh.cancel();
    };
  }, [router, url]);

  return (
    lostSince && (
      <div className={cn("sticky top-[var(--sticky-top,0px)] z-30", className)}>
        <Alert variant="destructive">
          <AlertDescription>
            {t("lost", { time: format.dateTime(lostSince, { hour: "2-digit", minute: "2-digit", hourCycle: "h23" }) })} {children}
          </AlertDescription>
        </Alert>
      </div>
    )
  );
}
