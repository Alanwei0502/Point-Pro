import type { components } from "../api/schema";
import type { Halt, OfflineStore, SavedRecord } from "./store";

const TIMEOUT_MS = 15_000;

// kept：拿到最新的資料。waiting：還有沒傳完的，先不換資料。not_register：這台已經不是離線收銀機。
export type Synced = "kept" | "waiting" | "not_register" | "unreachable" | Halt;

type Verdict = "sent" | "refused" | "hold" | "unreachable" | Halt;

// 伺服器的回應要怎麼處理。分不出原因時當作連不上，留著再試：寧可重送，不能弄丟收過的錢。
export function verdict(status: number): Verdict {
  switch (status) {
    case 200:
      return "sent";
    case 401:
      return "unauthorized";
    case 403:
      return "suspended";
    case 409: // LINE Pay 正在扣款，等一下才知道結果
      return "hold";
    case 400:
    case 404:
    case 422:
      return "refused";
    default:
      return "unreachable";
  }
}

// 這一筆屬於哪一組來客或哪一張外帶。前面的還沒傳上去時，同一組後面的也要等。
export function subjectOf(record: SavedRecord, records: SavedRecord[]): string {
  const { id, order, cancel, pay, close } = record;
  if (cancel) {
    const from = records.find((r) => r.order?.lines.some((l) => l.id === cancel.lineId));
    return from ? subjectOf(from, records) : id;
  }
  return order?.visitId ?? pay?.visitId ?? pay?.orderId ?? close?.visitId ?? close?.orderId ?? id;
}

const inputOf = ({ id, at, operator, seat, order, cancel, pay, close }: SavedRecord): components["schemas"]["OfflineRecordInput"] => ({
  id, at, operator, seat, order, cancel, pay, close, sentAt: new Date().toISOString(),
});

async function send(record: SavedRecord): Promise<{ result: Verdict; error?: string }> {
  try {
    const response = await fetch("/pos/offline/records", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(inputOf(record)),
      signal: AbortSignal.timeout(TIMEOUT_MS),
    });
    const result = verdict(response.status);
    return { result, error: result === "refused" ? ((await response.json().catch(() => ({}))) as { code?: string }).code : undefined };
  } catch {
    return { result: "unreachable" };
  }
}

type Uploads = Pick<OfflineStore, "name" | "read" | "mark" | "setHalt">;

// 依發生的順序上傳。伺服器不收的標起來，不擋住後面的。回傳提早停下來的原因。
export async function upload(store: Uploads): Promise<Halt | "unreachable" | undefined> {
  // 開了好幾個分頁時只由其中一個上傳。
  return navigator.locks.request(`${store.name}-upload`, async () => {
    const { records, halt } = await store.read();
    const held = new Set<string>();
    for (const record of records.filter((r) => r.status === "waiting")) {
      const subject = subjectOf(record, records);
      if (held.has(subject)) {
        continue;
      }
      const { result, error } = await send(record);
      if (result === "hold") {
        held.add(subject);
        continue;
      }
      if (result !== "sent" && result !== "refused") {
        if (result !== "unreachable" && result !== halt) {
          await store.setHalt(result);
        }
        return result;
      }
      await store.mark(record, { status: result, error });
    }
    if (halt) {
      await store.setHalt(undefined);
    }
    return undefined;
  });
}

type Syncs = Uploads & Pick<OfflineStore, "saveData" | "forget">;

// 先把離線時做的傳上去，再換成最新的資料。連不上時什麼都不變：這正是要用它的時候。
export async function sync(store: Syncs): Promise<Synced> {
  const halted = await upload(store);
  if (halted) {
    return halted;
  }
  const { records } = await store.read();
  if (records.some((r) => r.status === "waiting")) {
    return "waiting";
  }
  const reflected = records.filter((r) => r.status === "sent").map((r) => r.seq);
  let response: Response;
  let data: components["schemas"]["OfflineData"] | undefined;
  try {
    response = await fetch("/pos/offline/data", { cache: "no-store", signal: AbortSignal.timeout(TIMEOUT_MS) });
    data = response.ok ? await response.json() : undefined;
  } catch {
    return "unreachable";
  }
  if (data) {
    await store.saveData(data, reflected);
    return "kept";
  }
  // 409：指定了別台。401：這台被撤銷了。
  if (response.status === 409 || response.status === 401) {
    await store.forget();
    return "not_register";
  }
  return "unreachable";
}
