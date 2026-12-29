import { existsSync, globSync, readFileSync } from "node:fs";
import { dirname, join } from "node:path";

import { describe, expect, it } from "vitest";

import { shopNamespaces } from "./client-messages";

const src = join(import.meta.dirname, "..");

// 從這些頁面沿著 import 往下找，收集 Client Component 用到的翻譯。
// "use client" 的檔案和它 import 的所有檔案都會在瀏覽器執行。
function clientNamespaces(pages: string[]) {
  const found = new Set<string>();
  const visited = new Set<string>();

  function visit(file: string, parentIsClient: boolean) {
    const code = readFileSync(file, "utf8");
    if (/^["']use server["']/m.test(code)) {
      return; // Server Action 只在伺服器執行
    }
    const isClient = parentIsClient || /^["']use client["']/m.test(code);
    const key = `${file}:${isClient}`;
    if (visited.has(key)) {
      return;
    }
    visited.add(key);
    if (isClient) {
      for (const [, name] of code.matchAll(/useTranslations\(\s*(?:["']([^"'.]+)[^)]*)?\)/g)) {
        found.add(name ?? `${file} 要指定用哪一組翻譯，例如 useTranslations("Common")`);
      }
    }
    for (const [, names, path] of code.matchAll(/^(?:import|export)\b([^"';]*)["']([^"']+)["']/gm)) {
      const target = names.startsWith(" type ") ? undefined : resolve(file, path); // 型別不會送到瀏覽器
      if (target) {
        visit(target, isClient);
      }
    }
  }

  pages.forEach((page) => visit(page, false));
  return [...found].sort();
}

// 只找專案裡的檔案；套件不會用到我們的翻譯。
function resolve(from: string, path: string) {
  const base = path.startsWith("@/") ? join(src, path.slice(2)) : path.startsWith(".") ? join(dirname(from), path) : "";
  return base && [".tsx", ".ts"].map((extension) => base + extension).find(existsSync);
}

// folder 裡有 [locale]，放進 glob 會被當成萬用字元，所以用 cwd。
function pagesIn(folder: string) {
  const cwd = join(src, folder);
  const files = globSync("**/*.tsx", { cwd });
  expect(files, "找不到頁面，資料夾是不是搬走了？").not.toHaveLength(0);
  return files.map((file) => join(cwd, file));
}

describe("送到瀏覽器的翻譯", () => {
  it("顧客頁剛好是 Client Component 用到的那幾組", () => {
    expect([...shopNamespaces].sort()).toEqual(clientNamespaces(pagesIn("app/[locale]/shop")));
  });
});
