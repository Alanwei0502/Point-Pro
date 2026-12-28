// 第一次立刻執行；之後的 ms 毫秒內不管呼叫幾次，都只在時間到時再執行一次。
export function coalesce(run: () => void, ms: number) {
  let timer: ReturnType<typeof setTimeout> | undefined;
  let again = false;

  const start = () => {
    run();
    timer = setTimeout(() => {
      timer = undefined;
      if (again) {
        again = false;
        start();
      }
    }, ms);
  };
  return {
    trigger() {
      if (timer === undefined) {
        start();
      } else {
        again = true;
      }
    },
    cancel() {
      clearTimeout(timer);
      timer = undefined;
      again = false;
    },
  };
}
