import type { ActionState } from "../action-state";
import { boardOf, refusal } from "./board";
import type { Action, OfflineStore } from "./store";
import { uuidv7 } from "./uuid";

// id 由要先知道編號的呼叫者給，例如入座之後接著點餐。
export type What = Omit<Action, "id" | "at" | "operator"> & { id?: string };
export type Record = (what: What, where: string) => Promise<ActionState>;

// 做一件事並存進平板。存進去才算數：空間滿了時要明確說沒有成立，不能當成已經收錢。
export const recorder = (store: OfflineStore, operator: string): Record => async (what, where) => {
  const action: Action = { id: uuidv7(), at: new Date().toISOString(), operator, ...what };
  try {
    const error = await store.append(action, where, ({ data, records }) => data && refusal(boardOf(data, records), action));
    return error ? { error } : { succeededAt: Date.now() };
  } catch (error) {
    console.error("離線紀錄沒有存到", error);
    return { error: "offline_not_saved" };
  }
};
