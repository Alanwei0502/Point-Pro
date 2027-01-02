"use client";

import { useTranslations } from "next-intl";
import { useEffect, useState } from "react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { coalesce } from "@/lib/coalesce";
import { CHANGED } from "@/lib/live";
import { hasShell, removeShell, saveShell, supported } from "@/lib/offline/shell";
import { register as store } from "@/lib/offline/store";
import { sync, upload } from "@/lib/offline/sync";

// 沒有收到通知時（例如停在輸入 PIN 的畫面），最慢多久更新一次。
const DATA_MS = 30_000;
// 忙的時候通知很多，合併起來更新。
const CHANGED_MS = 2_000;
// 網站更新後，平板可能好幾天都沒有重新載入。
const SHELL_MS = 60 * 60 * 1000;

// 離線收銀機平常就把畫面與資料存好，恢復連線後把離線時做的傳上去；
// 不是（或不再是）的平板，把存過的刪掉。
export function OfflineKeeper({ register }: { register: boolean }) {
  const t = useTranslations("Offline");
  // 傳不上去、要有人處理的。
  const [stuck, setStuck] = useState(false);

  useEffect(() => {
    if (!supported()) {
      return;
    }
    const check = async () => {
      const { records, halt } = await store.read();
      setStuck(records.some((r) => r.status === "refused" || (halt && r.status === "waiting")));
    };
    const run = async () => {
      if (register) {
        await sync(store);
        await check();
      } else if (await hasShell()) {
        await forget();
        await check();
      }
    };
    const data = coalesce(() => void run().catch(report), CHANGED_MS);
    const timers = [setInterval(data.trigger, DATA_MS)];
    data.trigger();
    if (register) {
      const shell = () => void saveShell().catch(report);
      // 瀏覽器空間不夠時，不要先刪我們的。不答應也沒關係。
      void navigator.storage?.persist?.();
      shell();
      timers.push(setInterval(shell, SHELL_MS));
    }
    window.addEventListener(CHANGED, data.trigger);
    return () => {
      timers.forEach(clearInterval);
      window.removeEventListener(CHANGED, data.trigger);
      data.cancel();
    };
  }, [register]);

  return (
    stuck && (
      <div className="w-full px-4 pt-4">
        <Alert variant="destructive">
          <AlertDescription>
            {t("stuck")}{" "}
            {/* eslint-disable-next-line @next/next/no-html-link-for-pages -- 這一頁由 service worker 提供 */}
            <a href="/pos/offline" className="font-medium underline">
              {t("stuckLink")}
            </a>
          </AlertDescription>
        </Alert>
      </div>
    )
  );
}

// 收過的錢還沒傳完之前，不能把存的東西刪掉。
async function forget() {
  await upload(store);
  const { records } = await store.read();
  await store.forget();
  if (records.every((r) => r.status === "sent")) {
    await removeShell();
  }
}

// 存不起來不影響平常的使用，離線收銀的頁面會寫出還沒準備好。
const report = (error: unknown) => console.warn("離線收銀沒有準備好", error);
