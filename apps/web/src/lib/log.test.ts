import { afterEach, expect, test, vi } from "vitest";

import { logError } from "./log";

afterEach(() => {
  vi.unstubAllEnvs();
  vi.restoreAllMocks();
});

test("正式環境的錯誤是一行 JSON，level 和 Go API 一樣是 ERROR", () => {
  vi.stubEnv("NODE_ENV", "production");
  const write = vi.spyOn(console, "error").mockImplementation(() => {});
  logError("request failed", new Error("第一行\n第二行"), { route: "/o/[token]" });

  const line = write.mock.calls[0][0] as string;
  expect(line).not.toContain("\n");
  expect(JSON.parse(line)).toMatchObject({ level: "ERROR", msg: "request failed", route: "/o/[token]" });
});
