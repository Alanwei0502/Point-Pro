import { useEffect, useState } from "react";

import type { OfflineStore, Snapshot } from "@/lib/offline/store";

// 平板上存的內容，這個或其他分頁改變時自動更新。還沒讀到或讀不到時是 undefined。
export function useSnapshot(store: OfflineStore): Snapshot | undefined {
  const [snapshot, setSnapshot] = useState<Snapshot>();
  useEffect(() => {
    let stopped = false;
    const read = () =>
      void store.read().then(
        (next) => !stopped && setSnapshot(next),
        (error) => console.warn("讀不到離線收銀的資料", error),
      );
    const unsubscribe = store.subscribe(read);
    read();
    return () => {
      stopped = true;
      unsubscribe();
    };
  }, [store]);
  return snapshot;
}
