import { redirect } from "next/navigation";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { change, save, savePublic } from "./attempt";
import { ApiError } from "./result";

const { refresh, updateTag } = vi.hoisted(() => ({ refresh: vi.fn(), updateTag: vi.fn() }));
vi.mock("next/cache", () => ({ refresh, updateTag }));
vi.mock("../log", () => ({ logError: vi.fn() }));

beforeEach(() => vi.clearAllMocks());

// redirect() 丟出的例外裡帶著網址。
const target = async (run: Promise<unknown>) =>
  run.then(
    () => undefined,
    (e: { digest?: string }) => e.digest?.split(";")[2],
  );

const fail = (status: number, code: string) => async () => {
  throw new ApiError(status, code, "");
};

describe.each([
  { name: "save", run: save, refreshOnError: false },
  { name: "change", run: change, refreshOnError: true },
])("$name", ({ run, refreshOnError }) => {
  it("成功後重新讀取頁面，並回傳結果", async () => {
    const state = await run(async () => ({ link: "x" }));
    expect(state).toMatchObject({ data: { link: "x" }, succeededAt: expect.any(Number) });
    expect(refresh).toHaveBeenCalledOnce();
  });

  it("成功後換頁也要重新讀取", async () => {
    expect(await target(run(async () => redirect("/pos/floor")))).toBe("/pos/floor");
    expect(refresh).toHaveBeenCalledOnce();
  });

  it(`API 拒絕時回傳錯誤代碼，${refreshOnError ? "並" : "不"}重新讀取`, async () => {
    expect(await run(fail(409, "table_taken"))).toEqual({ error: "table_taken" });
    expect(refresh).toHaveBeenCalledTimes(refreshOnError ? 1 : 0);
  });

  it("憑證過期時回到指定的登入頁", async () => {
    expect(await target(run(fail(401, "unauthorized"), "/pos"))).toBe("/pos");
    expect(await target(run(fail(401, "unauthorized")))).toBe("/auth/login");
  });

  it("不影響公開菜單的快取：很多家門市隨時都在點餐，清掉就等於沒有快取", async () => {
    await run(async () => {});
    expect(updateTag).not.toHaveBeenCalled();
  });
});

describe("change", () => {
  it.each([
    ["連不上 API", async () => { throw new TypeError("fetch failed"); }],
    ["API 自己出錯", fail(500, "internal")],
  ])("%s時不重新讀取：這時讀取也會失敗，廚房和收銀的畫面會被換成錯誤頁", async (_, broken) => {
    expect(await change(broken)).toEqual({ error: "internal" });
    expect(refresh).not.toHaveBeenCalled();
  });
});

describe("savePublic", () => {
  it("只清掉這個品牌的公開頁面", async () => {
    expect(await savePublic("sushi", async () => {})).toMatchObject({ succeededAt: expect.any(Number) });
    expect(updateTag.mock.calls).toEqual([["public:sushi"]]);
  });

  it("成功後換頁也要清掉", async () => {
    expect(await target(savePublic("sushi", async () => redirect("/sushi/menu")))).toBe("/sushi/menu");
    expect(updateTag).toHaveBeenCalledOnce();
  });

  it("沒收到 API 的回應時也要清掉，資料可能已經改了", async () => {
    const lost = async () => {
      throw new TypeError("fetch failed");
    };
    expect(await savePublic("sushi", lost)).toEqual({ error: "internal" });
    expect(updateTag).toHaveBeenCalledOnce();
  });
});
