// 廚房看過哪些訂單（seen），以及哪些是新來的、還沒有人看（fresh）。
// 沒有變化時回傳同一個物件，畫面才不會重新產生，提示音也不會重新計時。
export type Watch = { seen: ReadonlySet<string>; fresh: string[] };

// 剛打開畫面時，原本就有的不算新的。
export const startWatching = (ids: string[]): Watch => ({ seen: new Set(ids), fresh: [] });

export function arrivals(watch: Watch, ids: string[]): Watch {
  const fresh = ids.filter((id) => !watch.seen.has(id));
  return fresh.length === 0 ? watch : { seen: new Set([...watch.seen, ...fresh]), fresh: [...watch.fresh, ...fresh] };
}

// 有人看過了。
export const attended = (watch: Watch): Watch => (watch.fresh.length === 0 ? watch : { ...watch, fresh: [] });
