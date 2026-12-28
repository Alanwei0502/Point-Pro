"use client";

import { useTranslations } from "next-intl";
import { useRouter } from "next/navigation";
import { useEffect, useState, useTransition } from "react";

import { Button } from "@/components/ui/button";
import type { ActionState } from "@/lib/action-state";

// 顧客從 LINE Pay 回來後自動完成付款。用按鈕同樣的 Server Action，而不是在開啟頁面時直接扣款：
// 瀏覽器或通訊軟體可能會預先讀取網址，讀取頁面不能有副作用。
export function Confirm({ action }: { action: () => Promise<ActionState> }) {
  const t = useTranslations("Payment");
  const [tried, setTried] = useState(false);
  const [pending, startTransition] = useTransition();
  const confirm = () =>
    startTransition(async () => {
      await action();
      setTried(true);
    });
  // 只在第一次顯示時執行。重複執行也不會重複扣款。
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(confirm, []);

  if (pending || !tried) {
    return <p role="status">{t("confirming")}</p>;
  }
  return (
    <div className="flex flex-col items-start gap-4">
      <p role="alert">{t("notAuthorized")}</p>
      <Button onClick={confirm}>{t("retry")}</Button>
    </div>
  );
}

// 結果還不確定時，每隔幾秒重新讀取。
export function Waiting() {
  const t = useTranslations("Payment");
  const router = useRouter();
  useEffect(() => {
    const timer = setInterval(() => router.refresh(), 5_000);
    return () => clearInterval(timer);
  }, [router]);
  return <p role="status">{t("unknown")}</p>;
}
