"use client";

import { useFormatter, useTranslations } from "next-intl";
import { useEffect, useState } from "react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button, buttonVariants } from "@/components/ui/button";
import { ChangeNotice } from "@/features/checkout/change-notice";
import { clockFormat } from "@/lib/date";
import { shellReady, supported } from "@/lib/offline/shell";
import { practice, register as store } from "@/lib/offline/store";
import { sync, type Synced } from "@/lib/offline/sync";
import { reachable } from "@/lib/reachable";

import { Practice } from "./practice";
import { Records } from "./records";
import { Register } from "./register";
import { useSnapshot } from "./use-offline";

const CHECK_MS = 10_000;

// 連得上時不需要離線收銀，只說明準備好了沒有：不能用舊的資料收錢。停在這一頁時斷網就直接開始。
// 開始之後才恢復的，讓店員把手上的做完，再自己回到平常的畫面。
type Mode = "checking" | "online" | "offline";

export function OfflineScreen() {
  const t = useTranslations("Offline");
  const format = useFormatter();
  const snapshot = useSnapshot(store);
  const practising = useSnapshot(practice);
  const [connected, setConnected] = useState(false);
  const [mode, setMode] = useState<Mode>("checking");
  const [synced, setSynced] = useState<Synced>("unreachable");
  const [ready, setReady] = useState(false);

  useEffect(() => {
    let stopped = false;
    let timer: ReturnType<typeof setTimeout>;
    const check = async () => {
      const online = await reachable();
      const result = online && supported() ? await sync(store).catch((): Synced => "unreachable") : "unreachable";
      const saved = supported() && (await shellReady().catch(() => false));
      if (!stopped) {
        setMode((m) => (m === "offline" || !online ? "offline" : "online"));
        setConnected(online);
        setSynced(online && result === "unreachable" ? "waiting" : result);
        setReady(saved);
        timer = setTimeout(check, CHECK_MS);
      }
    };
    void check();
    return () => {
      stopped = true;
      clearTimeout(timer);
    };
  }, []);

  // 不用 next/link：它會在背景讀取頁面，斷網時只會一直失敗。
  const back = (
    // eslint-disable-next-line @next/next/no-html-link-for-pages
    <a href="/pos" className={buttonVariants({ size: "lg" })}>
      {t("back")}
    </a>
  );
  const data = snapshot?.data;
  const at = data && format.dateTime(new Date(data.takenAt), { ...clockFormat, timeZone: data.timeZone });
  const reconnected = synced !== "unreachable";

  if (mode === "checking") {
    return <Message text={t("checking")} />;
  }
  if (practising?.data) {
    return <Practice snapshot={practising} connected={connected} />;
  }
  if (mode === "online") {
    return (
      <Message title={t("onlineTitle")} text={t("onlineHint")}>
        <p>{synced === "not_register" || synced === "unauthorized" ? t("notRegister") : at && ready ? t("ready", { at }) : t("notReady")}</p>
        <Records store={store} snapshot={snapshot} />
        <div className="flex flex-wrap gap-2">
          {back}
          {data && ready && (
            <Button variant="outline" size="lg" onClick={() => void practice.reset(data)}>
              {t("practice.start")}
            </Button>
          )}
        </div>
        {data && ready && <p className="text-base text-muted-foreground">{t("practice.hint")}</p>}
      </Message>
    );
  }
  if (!data || !at) {
    return (
      <Message title={t("emptyTitle")} text={t("emptyHint")}>
        <p role="status">{reconnected && t("reconnected")}</p>
        <Records store={store} snapshot={snapshot} />
        {reconnected && back}
      </Message>
    );
  }
  const waiting = snapshot.records.filter((r) => r.status === "waiting").length;
  return (
    <ChangeNotice>
      <div role="status" className="px-2 pt-2">
        {reconnected ? (
          <div className="flex flex-wrap items-center gap-3 rounded-lg border py-1 pr-1 pl-3">
            <p className="mr-auto text-lg font-semibold">{waiting > 0 ? t("uploading", { count: waiting }) : t("reconnected")}</p>
            {back}
          </div>
        ) : (
          <Alert variant="destructive">
            <AlertDescription>
              {t("offlineNow", { at })} {waiting > 0 && t("waiting", { count: waiting })}
            </AlertDescription>
          </Alert>
        )}
      </div>
      <Register store={store} data={data} records={snapshot.records} />
      <div className="px-2 pb-2">
        <Records store={store} snapshot={snapshot} />
      </div>
    </ChangeNotice>
  );
}

function Message({ title, text, children }: { title?: string; text: string; children?: React.ReactNode }) {
  return (
    <main className="mx-auto flex w-full max-w-md flex-1 flex-col items-start gap-3 px-4 py-6 text-lg">
      {title && <h1 className="text-2xl font-bold">{title}</h1>}
      <p className="text-muted-foreground">{text}</p>
      {children}
    </main>
  );
}
