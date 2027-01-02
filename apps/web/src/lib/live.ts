// 門市的資料有變動時在 window 上發出的事件，離線收銀機靠它馬上更新存起來的資料。
export const CHANGED = "takotable:changed";

const RETRY_MS = 5_000;
// 伺服器每 15 秒送一次 ping（apps/api/internal/live/handler.go）。連續漏掉兩次，就當作連線已經失效。
const SILENCE_MS = 40_000;
// 伺服器每小時會主動斷線一次，部署時也會短暫中斷，幾秒內恢復就不用打擾店員。
const NOTICE_MS = 10_000;

type Handlers = {
  // 門市的資料可能變了，要重新讀取。
  onChange: () => void;
  // 連線中斷，since 是最後一次確定連線正常的時間；恢復時收到 undefined。
  onLost: (since: Date | undefined) => void;
};

// 維持一條即時更新的連線，中斷時重新連線並回報。回傳停止用的函式。
export function watchLive(open: () => EventSource, { onChange, onLost }: Handlers): () => void {
  let source: EventSource;
  let lastSeen = new Date();
  let retry: ReturnType<typeof setTimeout> | undefined;
  let silence: ReturnType<typeof setTimeout> | undefined;
  let notice: ReturnType<typeof setTimeout> | undefined;

  // 重試會失敗很多次，只從第一次中斷開始計時。
  const interrupted = () => {
    notice ??= setTimeout(() => onLost(lastSeen), NOTICE_MS);
  };
  // Wi-Fi 還在但對外的網路斷了，或平板休眠後醒來時，瀏覽器不會發現連線已經失效，要自己重新連線。
  const expectSignal = () => {
    clearTimeout(silence);
    silence = setTimeout(() => {
      interrupted();
      connect();
    }, SILENCE_MS);
  };
  const alive = () => {
    lastSeen = new Date();
    expectSignal();
    if (notice !== undefined) {
      clearTimeout(notice);
      notice = undefined;
      onLost(undefined);
    }
  };

  const connect = () => {
    clearTimeout(retry);
    source?.close();
    const current = (source = open());
    expectSignal();
    // 還沒連上時的變動不會補送，所以每次連上都要重新讀取。
    // 第一次也一樣：從伺服器產生頁面到連上之間，可能已經有新的訂單。
    for (const event of ["open", "changed"]) {
      current.addEventListener(event, () => {
        alive();
        onChange();
      });
    }
    current.addEventListener("ping", alive);
    current.addEventListener("error", () => {
      interrupted();
      // 網路中斷時瀏覽器會自動重連；伺服器回應錯誤（例如正在部署）時不會，要自己再試。
      if (current.readyState === current.CLOSED) {
        clearTimeout(retry);
        retry = setTimeout(connect, RETRY_MS);
      }
    });
  };

  connect();
  return () => {
    clearTimeout(retry);
    clearTimeout(silence);
    clearTimeout(notice);
    source.close();
  };
}
