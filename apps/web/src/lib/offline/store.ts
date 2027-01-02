import type { components } from "../api/schema";

type Schemas = components["schemas"];
export type OfflineData = Schemas["OfflineData"];

// 離線時做的一件事。只新增，不修改內容。
export type Action = Omit<Schemas["OfflineRecordInput"], "sentAt">;
// waiting：還沒上傳。sent：伺服器收下了，但手上的資料還沒有反映。refused：伺服器不收，要照著內容補登。
export type SavedRecord = Action & {
  seq: number;
  where: string; // 哪一桌或誰的外帶，當時的名稱
  status: "waiting" | "sent" | "refused";
  error?: string;
};
// 上傳不了的原因，不是單純連不上。
export type Halt = "unauthorized" | "suspended";
export type Snapshot = { data?: OfflineData; records: SavedRecord[]; halt?: Halt };

const VERSION = 2;
const STATE = "state";
const RECORDS = "records";

const done = <T>(request: IDBRequest<T>) =>
  new Promise<T>((resolve, reject) => {
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error);
  });

// 離線收銀存在平板上的東西。用 IndexedDB：重新整理、關掉分頁或重新開機都還在。
export class OfflineStore {
  constructor(readonly name: string) {}

  private open() {
    const request = indexedDB.open(this.name, VERSION);
    request.onupgradeneeded = () => {
      const db = request.result;
      for (const [name, options] of [[STATE, undefined], [RECORDS, { keyPath: "seq", autoIncrement: true }]] as const) {
        if (!db.objectStoreNames.contains(name)) {
          db.createObjectStore(name, options);
        }
      }
    };
    return done(request);
  }

  // 執行一次交易。等到真的寫進去才算完成，空間滿了會在這裡失敗。
  private async run<T>(mode: IDBTransactionMode, work: (state: IDBObjectStore, records: IDBObjectStore) => Promise<T>): Promise<T> {
    const db = await this.open();
    // 別的分頁要升級時讓開，否則它會一直等。
    db.onversionchange = () => db.close();
    try {
      const tx = db.transaction([STATE, RECORDS], mode, { durability: "strict" });
      const finished = new Promise<void>((resolve, reject) => {
        tx.oncomplete = () => resolve();
        tx.onabort = () => reject(tx.error);
      });
      finished.catch(() => undefined); // work 先失敗時，由下面丟出去
      const result = await work(tx.objectStore(STATE), tx.objectStore(RECORDS));
      await finished;
      if (mode === "readwrite") {
        this.notify();
      }
      return result;
    } finally {
      db.close();
    }
  }

  read(): Promise<Snapshot> {
    return this.run("readonly", snapshot);
  }

  // 新增一筆。check 在同一個交易裡看最新的內容，回傳不能做的原因：兩個分頁同時替同一桌收錢時，只有一邊成功。
  append(action: Action, where: string, check: (now: Snapshot) => string | undefined): Promise<string | undefined> {
    return this.run("readwrite", async (state, records) => {
      const refused = check(await snapshot(state, records));
      if (!refused) {
        await done(records.add({ ...action, where, status: "waiting" }));
      }
      return refused;
    });
  }

  // 換成新的資料，並刪掉已經反映在裡面的紀錄。要在同一個交易裡，畫面才不會多算或少算。
  // 拿資料的同時又有紀錄上傳完成時，分不出有沒有包含，這一次就不換。別的分頁已經換成更新的也不換。
  saveData(data: OfflineData, reflected: number[]): Promise<void> {
    return this.run("readwrite", async (state, records) => {
      const { data: saved, records: current } = await snapshot(state, records);
      const older = saved && Date.parse(data.takenAt) < Date.parse(saved.takenAt);
      if (older || current.some((r) => r.status === "sent" && !reflected.includes(r.seq))) {
        return;
      }
      await done(state.put(data, "data"));
      await Promise.all(reflected.map((seq) => done(records.delete(seq))));
    });
  }

  mark(record: SavedRecord, patch: Pick<SavedRecord, "status" | "error">): Promise<unknown> {
    return this.run("readwrite", (_, records) => done(records.put({ ...record, ...patch })));
  }

  setHalt(halt: Halt | undefined): Promise<unknown> {
    return this.run("readwrite", (state) => (halt ? done(state.put(halt, "halt")) : done(state.delete("halt"))));
  }

  remove(seq: number): Promise<unknown> {
    return this.run("readwrite", (_, records) => done(records.delete(seq)));
  }

  // 刪掉資料。還沒上傳的與伺服器不收的留著，那是收過的錢。
  forget(): Promise<void> {
    return this.run("readwrite", async (state, records) => {
      const { records: current } = await snapshot(state, records);
      await done(state.delete("data"));
      await Promise.all(current.filter((r) => r.status === "sent").map((r) => done(records.delete(r.seq))));
    });
  }

  // 換成全新的內容，紀錄一起清掉。只用在練習：真的那一份不能這樣刪。
  reset(data?: OfflineData): Promise<void> {
    return this.run("readwrite", async (state, records) => {
      await Promise.all([done(state.clear()), done(records.clear())]);
      if (data) {
        await done(state.put(data, "data"));
      }
    });
  }

  private notify() {
    const channel = new BroadcastChannel(this.name);
    channel.postMessage("changed");
    channel.close();
  }

  // 這個分頁或其他分頁改了內容時執行，回傳停止的函式。
  subscribe(onChange: () => void): () => void {
    const channel = new BroadcastChannel(this.name);
    channel.onmessage = onChange;
    return () => channel.close();
  }
}

async function snapshot(state: IDBObjectStore, records: IDBObjectStore): Promise<Snapshot> {
  const [data, halt, all] = await Promise.all([
    done<OfflineData | undefined>(state.get("data")),
    done<Halt | undefined>(state.get("halt")),
    done<SavedRecord[]>(records.getAll()),
  ]);
  return { data, halt, records: all };
}

export const register = new OfflineStore("takotable-offline");
// 練習用的另外一份，不會上傳。有資料就是練習中，重新整理也還在練習。
export const practice = new OfflineStore("takotable-practice");
