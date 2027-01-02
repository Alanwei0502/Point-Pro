import { expect, test } from "vitest";

import { assetsOf, fontsOf } from "./shell";

test("找出網頁需要的檔案，同一個只列一次", () => {
  const html = `<link rel="stylesheet" href="/_next/static/chunks/0a-b_1.css"/><script src="/_next/static/chunks/main.js" async=""></script>
    <script>self.__next_f.push([1,"5:I[12,[\\"/_next/static/chunks/main.js\\",\\"static/chunks/app~offline.js\\"],\\"Screen\\"]"])</script>
    <img src="/icon.svg"/>`;
  expect(assetsOf(html)).toEqual([
    "/_next/static/chunks/0a-b_1.css",
    "/_next/static/chunks/main.js",
    "/_next/static/chunks/app~offline.js",
  ]);
});

test("CSS 裡的字型是相對的路徑", () => {
  const css = `@font-face{src:url(../media/geist-s.p.abc.woff2)format("woff2")}@font-face{src:url("/_next/static/media/b.woff2")}.a{background:url(data:image/png;base64,xx)}`;
  expect(fontsOf(css, "/_next/static/chunks/0a.css")).toEqual(["/_next/static/media/geist-s.p.abc.woff2", "/_next/static/media/b.woff2"]);
});
