"use client";

import { useTranslations } from "next-intl";

import { Button } from "@/components/ui/button";
import { ChangeNotice } from "@/features/checkout/change-notice";
import { practice, type Snapshot } from "@/lib/offline/store";

import { Register } from "./register";

// 收過一次現金才算練習過。沒有記到也沒關係，下次再記。
async function finish({ records }: Snapshot) {
  if (records.some((r) => r.pay)) {
    await fetch("/pos/offline/practice", { method: "POST", signal: AbortSignal.timeout(5_000) }).catch(() => undefined);
  }
  await practice.reset();
}

// 練習離線收銀。操作和真的完全相同，只是存在另外一份，不會上傳。
// 真的斷網時不能繼續練習：收到的錢會跟著練習一起清掉。
export function Practice({ snapshot, connected }: { snapshot: Snapshot; connected: boolean }) {
  const t = useTranslations("Offline.practice");
  if (!snapshot.data) {
    return null;
  }
  if (!connected) {
    return (
      <main className="mx-auto flex w-full max-w-md flex-1 flex-col items-start gap-4 px-4 py-10">
        <h1 className="text-2xl font-semibold tracking-tight">{t("outageTitle")}</h1>
        <p>{t("outageHint")}</p>
        <Button size="lg" onClick={() => void practice.reset()}>
          {t("outageStart")}
        </Button>
      </main>
    );
  }
  return (
    <ChangeNotice>
      <div role="status" className="sticky top-0 z-10 flex flex-wrap items-center gap-3 bg-amber-300 px-4 py-2 text-black">
        <p className="mr-auto font-semibold">{t("active")}</p>
        <Button variant="outline" size="lg" className="text-foreground" onClick={() => void finish(snapshot)}>
          {t("end")}
        </Button>
      </div>
      <Register store={practice} data={snapshot.data} records={snapshot.records} />
    </ChangeNotice>
  );
}
