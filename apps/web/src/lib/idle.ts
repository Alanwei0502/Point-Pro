const CHECK_MS = 30_000;

type Options = {
  target: EventTarget;
  limit: number;
  // 這個畫面本來就沒有人碰（例如掛在廚房），不鎖定。
  keepAwake: boolean;
  // 最後一次有人碰的時間，還沒有紀錄時是 0。放在分頁之間共用的地方，才不會因為某一頁沒人碰，就把正在用的另一頁鎖掉。
  last: { read: () => number; write: (at: number) => void };
  onIdle: () => void;
};

// 太久沒有人碰就呼叫 onIdle。回傳停止用的函式。
// 用時鐘比對，不能只靠計時器：平板休眠時計時器會停，醒來後還要再等一段時間才會響。
export function watchIdle({ target, limit, keepAwake, last, onIdle }: Options): () => void {
  const check = () => {
    if (keepAwake) {
      last.write(Date.now());
      return false;
    }
    const idle = Date.now() - last.read() >= limit;
    if (idle) {
      onIdle();
    }
    return idle;
  };
  // 休眠後醒來的第一下也會到這裡，所以先檢查，再算成有人在用。
  const touched = () => {
    if (!check()) {
      last.write(Date.now());
    }
  };

  // 平板休眠很久之後，瀏覽器可能會重新載入整頁，所以不能一開始就當成剛有人碰過。
  if (last.read() === 0) {
    last.write(Date.now());
  } else {
    check();
  }
  const timer = setInterval(check, CHECK_MS);
  const events: [string, () => void][] = [
    ["pointerdown", touched],
    ["keydown", touched],
    ["visibilitychange", () => void check()],
  ];
  events.forEach(([name, listener]) => target.addEventListener(name, listener));
  return () => {
    clearInterval(timer);
    events.forEach(([name, listener]) => target.removeEventListener(name, listener));
  };
}
