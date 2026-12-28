import { redirect } from "next/navigation";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { change, save } from "./attempt";
import { ApiError } from "./result";

const revalidatePath = vi.hoisted(() => vi.fn());
vi.mock("next/cache", () => ({ revalidatePath }));
vi.mock("../log", () => ({ logError: vi.fn() }));

beforeEach(() => revalidatePath.mockClear());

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
    expect(revalidatePath).toHaveBeenCalledOnce();
  });

  it("成功後換頁也要重新讀取", async () => {
    expect(await target(run(async () => redirect("/pos/floor")))).toBe("/pos/floor");
    expect(revalidatePath).toHaveBeenCalledOnce();
  });

  it(`API 拒絕時回傳錯誤代碼，${refreshOnError ? "並" : "不"}重新讀取`, async () => {
    expect(await run(fail(409, "table_taken"))).toEqual({ error: "table_taken" });
    expect(revalidatePath).toHaveBeenCalledTimes(refreshOnError ? 1 : 0);
  });

  it("憑證過期時回到指定的登入頁", async () => {
    expect(await target(run(fail(401, "unauthorized"), "/pos"))).toBe("/pos");
    expect(await target(run(fail(401, "unauthorized")))).toBe("/auth/login");
  });
});
