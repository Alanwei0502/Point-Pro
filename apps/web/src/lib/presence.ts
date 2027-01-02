// 正在看「廚房」或其他頁面。輸入 PIN 的畫面是 undefined：看不到訂單，但也不是店員換到別頁。
export type Screen = "kitchen" | "other";

// segments 是 pos 底下的路徑，例如 ["(terminal)", "kitchen"]；輸入 PIN 的畫面是空的。
export function screenOf(segments: string[]): Screen | undefined {
  if (segments.length === 0) {
    return undefined;
  }
  return segments.includes("kitchen") ? "kitchen" : "other";
}

// 瀏覽器送來的回報。網站更新後，還沒重新載入的平板送的仍然是舊的格式（只有 true 或 false）。
export function parseReport(text: string): { watching: boolean; screen?: Screen } {
  let body: unknown;
  try {
    body = JSON.parse(text);
  } catch {}
  if (typeof body !== "object" || body === null) {
    return { watching: body === true };
  }
  const { watching, screen } = body as Record<string, unknown>;
  return { watching: watching === true, screen: screen === "kitchen" || screen === "other" ? screen : undefined };
}

// 超過 60 秒沒有回報，伺服器就當作店裡離線（apps/api/db/queries/device.sql 的 IsLocationOffline）。
const REPORT_MS = 20_000;

type Options = {
  target: EventTarget;
  isVisible: () => boolean;
  report: (watching: boolean) => void;
};

// 畫面開著時定期回報，看不到之前先說一聲。回傳停止用的函式。
// 平板休眠時也不會再有訊號，沒有先說的話，伺服器分不出是休眠還是斷網。
export function watchPresence({ target, isVisible, report }: Options): () => void {
  let timer: ReturnType<typeof setInterval> | undefined;

  const arrive = () => {
    if (timer === undefined && isVisible()) {
      report(true);
      timer = setInterval(() => report(true), REPORT_MS);
    }
  };
  const leave = () => {
    if (timer !== undefined) {
      clearInterval(timer);
      timer = undefined;
      report(false);
    }
  };

  const events: [string, () => void][] = [
    ["visibilitychange", () => (isVisible() ? arrive() : leave())],
    // 有些瀏覽器離開頁面時只有 pagehide；按上一頁回來時只有 pageshow。
    ["pagehide", leave],
    ["pageshow", arrive],
  ];
  events.forEach(([name, listener]) => target.addEventListener(name, listener));
  arrive();
  return () => {
    events.forEach(([name, listener]) => target.removeEventListener(name, listener));
    leave();
  };
}
