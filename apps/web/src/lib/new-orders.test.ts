import { expect, test } from "vitest";

import { arrivals, attended, startWatching } from "./new-orders";

test("只有沒看過的訂單才算新來的，剛打開畫面時不算", () => {
  const opened = startWatching(["o1", "o2"]);
  expect(opened.fresh).toEqual([]);
  const next = arrivals(opened, ["o2", "o3"]);
  expect(next.fresh).toEqual(["o3"]);
  // 上完後按復原、又出現的舊訂單，不用再提醒一次。
  expect(arrivals(next, ["o1", "o2", "o3"])).toBe(next);
});

test("沒有人看之前一直算新的，後來的加在後面", () => {
  const one = arrivals(startWatching([]), ["o1"]);
  expect(arrivals(one, ["o1"])).toBe(one); // 沒有變化就是同一個，才不會重新計時
  expect(arrivals(one, ["o1", "o2"]).fresh).toEqual(["o1", "o2"]);
});

test("有人看過就都不算新的，之後再來的才算", () => {
  const seen = attended(arrivals(startWatching([]), ["o1", "o2"]));
  expect(seen.fresh).toEqual([]);
  expect(attended(seen)).toBe(seen); // 每碰一下畫面都會呼叫，沒有變化就不重新產生畫面
  expect(arrivals(seen, ["o1", "o2", "o3"]).fresh).toEqual(["o3"]);
});
