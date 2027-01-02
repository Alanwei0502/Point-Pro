import type { components } from "../api/schema";

export type OfflineData = components["schemas"]["OfflineData"];

// 離線收銀存在平板上的東西。用 IndexedDB：重新整理、關掉分頁或重新開機都還在。
const NAME = "takotable-offline";
const VERSION = 1;
const STATE = "state";
const DATA = "data";

const done = <T>(request: IDBRequest<T>) =>
  new Promise<T>((resolve, reject) => {
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error);
  });

const open = () => {
  const request = indexedDB.open(NAME, VERSION);
  request.onupgradeneeded = () => request.result.createObjectStore(STATE);
  return done(request);
};

// 執行一次交易。等到真的寫進去才算完成，空間滿了會在這裡失敗。
async function run<T>(mode: IDBTransactionMode, work: (store: (name: string) => IDBObjectStore) => Promise<T>): Promise<T> {
  const db = await open();
  try {
    const tx = db.transaction([STATE], mode, { durability: "strict" });
    const finished = new Promise<void>((resolve, reject) => {
      tx.oncomplete = () => resolve();
      tx.onabort = () => reject(tx.error);
    });
    finished.catch(() => undefined); // work 先失敗時，由下面丟出去
    const result = await work((name) => tx.objectStore(name));
    await finished;
    return result;
  } finally {
    db.close();
  }
}

export const readData = () => run("readonly", (store) => done<OfflineData | undefined>(store(STATE).get(DATA)));
export const writeData = (data: OfflineData) => run("readwrite", (store) => done(store(STATE).put(data, DATA)));
export const clearData = () => run("readwrite", (store) => done(store(STATE).delete(DATA)));
