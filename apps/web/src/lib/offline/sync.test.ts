import { afterEach, beforeEach, expect, test, vi } from "vitest";

import type { Action, OfflineData, SavedRecord, Snapshot } from "./store";
import { sync, upload } from "./sync";

// 平板上存的內容。真正寫進瀏覽器的部分在 E2E offline-sales。
function fakeStore(...actions: Partial<Action>[]) {
  const state: Snapshot = {
    data: { takenAt: "舊的" } as OfflineData,
    records: actions.map((a, i) => ({ id: `r${i}`, at: "2027-01-02T12:00:00Z", operator: "小陳", seq: i, where: "A1", status: "waiting", ...a })),
  };
  return {
    state,
    name: "test",
    read: async () => structuredClone(state),
    mark: async (record: SavedRecord, patch: Partial<SavedRecord>) => void Object.assign(state.records.find((r) => r.seq === record.seq)!, patch),
    setHalt: async (halt: Snapshot["halt"]) => void (state.halt = halt),
    saveData: async (data: OfflineData, reflected: number[]) => {
      state.data = data;
      state.records = state.records.filter((r) => !reflected.includes(r.seq));
    },
    forget: async () => {
      state.data = undefined;
      state.records = state.records.filter((r) => r.status !== "sent");
    },
    statuses: () => state.records.map((r) => r.status),
  };
}

const order = (visitId: string) => ({ order: { visitId, lines: [] } });
const pay = (visitId: string) => ({ pay: { visitId, total: 50, serviceCharge: 0 } });

let sent: string[];
// 依序回覆每一次上傳；資料一律是新的。
function server(...statuses: (number | "offline")[]) {
  vi.stubGlobal("fetch", async (url: string, init?: RequestInit) => {
    const status = url.endsWith("/data") ? (dataStatus ?? 200) : statuses.shift();
    if (status === "offline" || status === undefined) {
      throw new TypeError("Failed to fetch");
    }
    if (url.endsWith("/data")) {
      return Response.json({ takenAt: "新的" }, { status });
    }
    sent.push((JSON.parse(String(init?.body)) as { id: string }).id);
    return Response.json(status === 200 ? {} : { code: "not_found" }, { status });
  });
}
let dataStatus: number | undefined;

beforeEach(() => {
  sent = [];
  dataStatus = undefined;
  vi.stubGlobal("navigator", { locks: { request: (_: string, work: () => unknown) => work() } });
});
afterEach(() => vi.unstubAllGlobals());

test("依序上傳，全部傳完才換成新的資料並刪掉紀錄", async () => {
  const store = fakeStore(order("v1"), pay("v1"));
  server(200, 200);
  expect(await sync(store)).toBe("kept");
  expect(sent).toEqual(["r0", "r1"]);
  expect(store.state).toMatchObject({ data: { takenAt: "新的" }, records: [] });
});

test("傳到一半又斷線，恢復後從沒有傳完的繼續", async () => {
  const store = fakeStore(order("v1"), pay("v1"), order("v2"));
  server(200, "offline");
  expect(await sync(store)).toBe("unreachable");
  expect(store.statuses()).toEqual(["sent", "waiting", "waiting"]);
  expect(store.state.data?.takenAt).toBe("舊的");
  server(200, 200);
  expect(await sync(store)).toBe("kept");
  expect(sent).toEqual(["r0", "r1", "r2"]);
});

test("上傳完、還沒拿到新資料就又斷線，紀錄留著", async () => {
  const store = fakeStore(order("v1"));
  dataStatus = 502;
  server(200);
  expect(await sync(store)).toBe("unreachable");
  expect(store.statuses()).toEqual(["sent"]);
});

test("伺服器不收的留下來並記下原因，不擋住後面的", async () => {
  const store = fakeStore(order("v1"), order("v2"));
  server(404, 200);
  expect(await sync(store)).toBe("kept");
  expect(store.state.records).toMatchObject([{ id: "r0", status: "refused", error: "not_found" }]);
});

test("LINE Pay 正在扣款時，同一組後面的一起等，別組照常上傳", async () => {
  const store = fakeStore(pay("v1"), { close: { visitId: "v1" } }, pay("v2"));
  server(409, 200);
  expect(await sync(store)).toBe("waiting");
  expect(sent).toEqual(["r0", "r2"]);
  expect(store.statuses()).toEqual(["waiting", "waiting", "sent"]);
  expect(store.state.data?.takenAt).toBe("舊的"); // 換成新的資料會看不到還沒傳完的
});

test.each([
  [401, "unauthorized"],
  [403, "suspended"],
] as const)("%i：停下來並記住原因，紀錄都留著，恢復之後清除", async (status, halt) => {
  const store = fakeStore(order("v1"), order("v2"));
  server(status);
  expect(await upload(store)).toBe(halt);
  expect(store.state.halt).toBe(halt);
  expect(store.statuses()).toEqual(["waiting", "waiting"]);
  server(200, 200);
  await upload(store);
  expect(store.state.halt).toBeUndefined();
});

test("已經不是離線收銀機時刪掉資料，伺服器不收的留著", async () => {
  const store = fakeStore(order("v1"), order("v2"));
  dataStatus = 409;
  server(200, 422);
  expect(await sync(store)).toBe("not_register");
  expect(store.state.data).toBeUndefined();
  expect(store.statuses()).toEqual(["refused"]);
});
