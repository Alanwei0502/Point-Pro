import { afterEach, describe, expect, test, vi } from "vitest";

import { applyTheme, themeScript, toggleTheme } from "./theme";

// 假的瀏覽器：只有主題會用到的部分。
function browser({ stored, systemDark, blocked = false }: { stored?: string; systemDark: boolean; blocked?: boolean }) {
  const store = new Map(stored ? [["theme", stored]] : []);
  const classes = new Set<string>();
  const guard = () => {
    if (blocked) throw new Error("SecurityError");
  };
  vi.stubGlobal("localStorage", {
    getItem: (k: string) => (guard(), store.get(k) ?? null),
    setItem: (k: string, v: string) => (guard(), store.set(k, v)),
    removeItem: (k: string) => (guard(), store.delete(k)),
  });
  vi.stubGlobal("getComputedStyle", () => ({}));
  vi.stubGlobal("matchMedia", () => ({ matches: systemDark }));
  vi.stubGlobal("document", {
    documentElement: {
      classList: {
        contains: (c: string) => classes.has(c),
        toggle: (c: string, on: boolean) => (on ? classes.add(c) : classes.delete(c)),
      },
    },
  });
  return { isDark: () => classes.has("dark"), stored: () => store.get("theme") };
}

afterEach(() => vi.unstubAllGlobals());

// <head> 的 script 與 React 用的函式是兩份程式，結果必須一樣。
describe.each([
  ["themeScript", () => new Function(themeScript)()],
  ["applyTheme", applyTheme],
])("%s", (_, apply) => {
  test.each([
    { systemDark: false, dark: false },
    { systemDark: true, dark: true },
    { stored: "dark", systemDark: false, dark: true },
    { stored: "light", systemDark: true, dark: false },
    { blocked: true, systemDark: true, dark: true },
  ])("$stored, system dark $systemDark, blocked $blocked → dark $dark", ({ dark, ...env }) => {
    const b = browser(env);
    apply();
    expect(b.isDark()).toBe(dark);
  });
});

test("toggling away from the system is remembered, toggling back follows the system again", () => {
  const b = browser({ systemDark: false });
  applyTheme();
  toggleTheme();
  expect([b.isDark(), b.stored()]).toEqual([true, "dark"]);
  toggleTheme();
  expect([b.isDark(), b.stored()]).toEqual([false, undefined]);
});

test("toggling still works when storage is blocked", () => {
  const b = browser({ systemDark: false, blocked: true });
  toggleTheme();
  expect(b.isDark()).toBe(true);
});
