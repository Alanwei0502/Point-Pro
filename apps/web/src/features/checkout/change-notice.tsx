"use client";

import { useFormatter, useTranslations } from "next-intl";
import { createContext, type ReactNode, use, useState } from "react";

import { Button } from "@/components/ui/button";
import { twd } from "@/lib/money";

type Notice = { where: string; received: number; change: number };

const ShowChange = createContext<(notice: Notice) => void>(() => undefined);

export const useShowChange = () => use(ShowChange);

// 要找給客人的錢。結帳後對話框會關閉、頁面也會更新，但店員這時才正要拿零錢，
// 所以放在 layout：換頁也還在，直到店員按「知道了」。
export function ChangeNotice({ children }: { children: ReactNode }) {
  const t = useTranslations("Checkout");
  const format = useFormatter();
  const [notice, setNotice] = useState<Notice>();
  return (
    <ShowChange value={setNotice}>
      {/* 外層一直都在，內容出現時螢幕閱讀器才會唸。 */}
      <div role="status" className="sticky top-[var(--sticky-top,0px)] z-20">
        {notice && (
          <div className="flex flex-wrap items-center gap-x-4 gap-y-2 bg-emerald-700 px-3 py-2 text-white">
            <p className="text-4xl font-bold tabular-nums">{t("change", { change: format.number(notice.change, twd) })}</p>
            <p className="text-lg">{t("changeFrom", { where: notice.where, received: format.number(notice.received, twd) })}</p>
            <Button variant="outline" size="lg" className="ml-auto text-foreground" onClick={() => setNotice(undefined)}>
              {t("changeDone")}
            </Button>
          </div>
        )}
      </div>
      {children}
    </ShowChange>
  );
}
