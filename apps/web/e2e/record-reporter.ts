import { execFileSync } from "node:child_process";
import { readFileSync, writeFileSync } from "node:fs";

import type { FullConfig, FullResult, Reporter, Suite, TestCase, TestResult, TestStep } from "@playwright/test/reporter";

type Attachment = TestResult["attachments"][number];

// 把每個步驟的結果與截圖整理成一個 HTML 檔。圖片放在檔案裡，可以直接打開或轉寄。
export default class RecordReporter implements Reporter {
  private suite?: Suite;

  constructor(private readonly options: { outputFile: string }) {}

  onBegin(_config: FullConfig, suite: Suite) {
    this.suite = suite;
  }

  onEnd(result: FullResult) {
    const tests = (this.suite?.allTests() ?? []).filter((t) => t.results.length > 0);
    writeFileSync(this.options.outputFile, page(tests, result));
    console.log(`\n過程截圖與結果：${this.options.outputFile}`);
  }

  printsToStdio() {
    return false;
  }
}

const escape = (text: string) => text.replace(/[&<>"]/g, (c) => `&#${c.charCodeAt(0)};`);
const seconds = (ms: number) => `${(ms / 1000).toFixed(1)} 秒`;
// 錯誤訊息裡有終端機的顏色代碼。
const plain = (text: string) => escape(text.replace(/\u001b\[[0-9;]*m/g, ""));

function commit() {
  try {
    return execFileSync("git", ["rev-parse", "--short", "HEAD"], { encoding: "utf8" }).trim();
  } catch {
    return "不明";
  }
}

function page(tests: TestCase[], result: FullResult) {
  const passed = tests.filter((t) => t.ok()).length;
  const at = new Intl.DateTimeFormat("zh-TW", { dateStyle: "long", timeStyle: "short", timeZone: "Asia/Taipei" });
  return `<!doctype html>
<html lang="zh-Hant">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width">
<title>E2E 測試紀錄</title>
<style>
  body { max-width: 1100px; margin: 0 auto; padding: 24px 16px; font: 16px/1.6 system-ui, sans-serif; color: #171717; }
  table { width: 100%; border-collapse: collapse; }
  td, th { padding: 6px 8px; border-bottom: 1px solid #e5e5e5; text-align: left; vertical-align: top; }
  section { margin-top: 48px; border-top: 2px solid #171717; }
  h3 { margin: 32px 0 8px; font-size: 16px; }
  .shots { display: flex; flex-wrap: wrap; gap: 16px; align-items: flex-start; }
  figure { margin: 0; max-width: 100%; }
  img { display: block; max-width: 100%; max-height: 560px; border: 1px solid #d4d4d4; border-radius: 8px; cursor: zoom-in; }
  img.full { max-height: none; cursor: zoom-out; }
  figcaption, .note { color: #525252; font-size: 14px; }
  .ok { color: #15803d; } .bad { color: #b91c1c; }
  pre { overflow-x: auto; padding: 12px; background: #fef2f2; white-space: pre-wrap; }
</style>
<h1>E2E 測試紀錄</h1>
<p>${at.format(result.startTime)}，版本 ${commit()}，共 ${tests.length} 個測試，${passed} 個通過，${tests.length - passed} 個失敗，花了 ${seconds(result.duration)}。點一下截圖可以放大。</p>
<table>
<tr><th>結果<th>測試<th>檔案<th>時間</tr>
${tests.map((t, i) => `<tr><td>${mark(t.ok())}<td><a href="#t${i}">${escape(t.title)}</a><td>${escape(file(t))}<td>${seconds(last(t).duration)}</tr>`).join("\n")}
</table>
${tests.map(section).join("\n")}
<script>
  addEventListener("click", (e) => e.target.matches("img") && e.target.classList.toggle("full"));
</script>
</html>
`;
}

const mark = (ok: boolean) => (ok ? '<span class="ok">✓ 通過</span>' : '<span class="bad">✗ 失敗</span>');
const last = (t: TestCase) => t.results[t.results.length - 1];
const file = (t: TestCase) => t.location.file.split("/").pop() ?? "";

function section(t: TestCase, index: number) {
  const result = last(t);
  const steps = result.steps.filter((s) => s.category === "test.step");
  const inSteps = new Set(steps.flatMap((s) => s.attachments));
  // 沒有分步驟的測試，或在步驟之外附加的。
  const rest = result.attachments.filter((a) => isShot(a) && !inSteps.has(a));
  return `<section id="t${index}">
<h2>${escape(t.title)}</h2>
<p>${mark(t.ok())}　<span class="note">${escape(file(t))}，${seconds(result.duration)}</span></p>
${steps.map(stepHtml).join("\n")}
${rest.length > 0 ? `<h3>結束時的畫面</h3>${shots(rest)}` : ""}
${result.errors.map((e) => `<pre>${plain(e.message ?? e.value ?? "")}</pre>`).join("\n")}
</section>`;
}

function stepHtml(step: TestStep, index: number) {
  return `<h3>${index + 1}. ${escape(step.title)}　${mark(!step.error)}</h3>${shots(step.attachments)}`;
}

const isShot = (a: Attachment) => a.contentType === "image/jpeg" || a.name === "沒有截到畫面";

function shots(attachments: Attachment[]) {
  const all = attachments.filter(isShot);
  if (all.length === 0) {
    return '<p class="note">畫面和上一步相同。</p>';
  }
  return `<div class="shots">${all.map(figure).join("")}</div>`;
}

function figure(a: Attachment) {
  const body = a.body ?? (a.path ? readFileSync(a.path) : Buffer.alloc(0));
  if (a.contentType !== "image/jpeg") {
    return `<p class="note">${escape(a.name)}：${plain(body.toString())}</p>`;
  }
  return `<figure><img alt="${escape(a.name)}" src="data:image/jpeg;base64,${body.toString("base64")}"><figcaption>${escape(a.name)}</figcaption></figure>`;
}
