"use client";

import { useFormatter, useTranslations } from "next-intl";
import { useEffect, useState } from "react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { buttonVariants } from "@/components/ui/button";
import { clockFormat } from "@/lib/date";
import { keepData, type Kept } from "@/lib/offline/keep";
import { shellReady, supported } from "@/lib/offline/shell";
import { type OfflineData, readData } from "@/lib/offline/store";
import { reachable } from "@/lib/reachable";

import { Board } from "./board";

const CHECK_MS = 10_000;

type State =
  | { step: "checking" }
  // 一打開就連得上：不需要離線收銀，只說明準備好了沒有。
  | { step: "online"; kept: Kept; data?: OfflineData; ready: boolean }
  | { step: "offline"; data?: OfflineData };

export function OfflineScreen() {
  const t = useTranslations("Offline");
  const format = useFormatter();
  const [state, setState] = useState<State>({ step: "checking" });
  const [reconnected, setReconnected] = useState(false);

  useEffect(() => {
    let stopped = false;
    void start().then((next) => !stopped && setState(next));
    return () => {
      stopped = true;
    };
  }, []);

  // 恢復連線時只提醒，不自己跳走：店員可能正在看金額。
  const offline = state.step === "offline";
  useEffect(() => {
    if (!offline) {
      return;
    }
    const timer = setInterval(() => void reachable().then(setReconnected), CHECK_MS);
    return () => clearInterval(timer);
  }, [offline]);

  // 不用 next/link：它會在背景讀取頁面，斷網時只會一直失敗。
  const back = (
    // eslint-disable-next-line @next/next/no-html-link-for-pages
    <a href="/pos" className={buttonVariants({ size: "lg" })}>
      {t("back")}
    </a>
  );
  const clock = (data: OfflineData) => format.dateTime(new Date(data.takenAt), { ...clockFormat, timeZone: data.timeZone });

  if (state.step === "checking") {
    return <Message text={t("checking")} />;
  }
  if (state.step === "online") {
    const { kept, data, ready } = state;
    return (
      <Message title={t("onlineTitle")} text={t("onlineHint")}>
        <p>{kept === "not_register" ? t("notRegister") : data && ready ? t("ready", { at: clock(data) }) : t("notReady")}</p>
        {back}
      </Message>
    );
  }
  if (!state.data) {
    return (
      <Message title={t("emptyTitle")} text={t("emptyHint")}>
        <p role="status">{reconnected && t("reconnected")}</p>
        {reconnected && back}
      </Message>
    );
  }
  return (
    <div className="flex flex-1 flex-col">
      <header className="flex flex-wrap items-baseline gap-x-2 border-b px-4 py-3">
        <h1 className="text-xl font-semibold">{t("title")}</h1>
        <p className="text-muted-foreground">{state.data.menu.locationName}</p>
      </header>
      <div role="status" className="px-4 pt-4">
        {reconnected ? (
          <div className="flex flex-wrap items-center gap-3 rounded-lg border p-3">
            <p className="mr-auto font-medium">{t("reconnected")}</p>
            {back}
          </div>
        ) : (
          <Alert variant="destructive">
            <AlertDescription>{t("offlineNow", { at: clock(state.data) })}</AlertDescription>
          </Alert>
        )}
      </div>
      <main className="flex flex-col gap-6 p-4">
        <Board data={state.data} />
      </main>
    </div>
  );
}

function Message({ title, text, children }: { title?: string; text: string; children?: React.ReactNode }) {
  return (
    <main className="mx-auto flex w-full max-w-md flex-1 flex-col items-start gap-4 px-4 py-10">
      {title && <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>}
      <p className="text-muted-foreground">{text}</p>
      {children}
    </main>
  );
}

async function start(): Promise<State> {
  if (!supported()) {
    return (await reachable()) ? { step: "online", kept: "unreachable", ready: false } : { step: "offline" };
  }
  if (await reachable()) {
    const kept = await keepData();
    return { step: "online", kept, data: await readData(), ready: await shellReady() };
  }
  return { step: "offline", data: await readData().catch(() => undefined) };
}
