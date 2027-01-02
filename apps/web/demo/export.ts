// 把真正的系統的每一頁存成靜態檔，成為公開示範網站（out/demo）。由 make demo 執行，說明見 README.md。
import { spawn } from "node:child_process";
import { cp, mkdir, readdir, readFile, rm, writeFile } from "node:fs/promises";
import { request } from "node:http";
import { createRequire, stripTypeScriptTypes } from "node:module";
import { dirname, join } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";

import { scenarios } from "../src/features/site/scenarios.ts";
import { DEFAULT_LOCALE, folderOf, placeOf, type Place } from "./places.ts";

const web = join(import.meta.dirname, "..");
const out = join(web, "out/demo");
const BASE = `${required("DEMO_BASE_PATH")}/`;
const PORT = process.env.WEB_PORT ?? "3100";
const BRAND = "abc";
const LOCATION = "zhongshan";
const LOCALES = [DEFAULT_LOCALE, "en"];

type Manifest = { token: string; device: string; operator: string; now: string; pages: Record<string, string> };
const manifest: Manifest = JSON.parse(await readFile(required("DEMO_MANIFEST"), "utf8"));
const now = new Date(manifest.now);
const today = manifest.now.slice(0, 10);

const messages = Object.fromEntries(
  await Promise.all(LOCALES.map(async (l) => [l, JSON.parse(await readFile(join(web, `messages/${l}.json`), "utf8"))])),
);
const text: Record<string, { notSaved: string; notIncluded: string; about: string }> = {
  "zh-TW": {
    notSaved: "這是示範，這個動作不會真的執行。",
    notIncluded: "示範沒有收錄這一頁。",
    about: "這是示範餐廳。看所有情境",
  },
  en: {
    notSaved: "This is a demo, so this action doesn't run.",
    notIncluded: "This page isn't part of the demo.",
    about: "This is a demo restaurant. See all scenarios",
  },
};

// 從這些頁面開始，再沿著畫面上的連結找。
const START = [
  ...["/pos", "/pos/floor", "/pos/kitchen", `/${BRAND}`, `/${BRAND}/${LOCATION}`, `/${BRAND}/zuoying`].map((path) => `app:${path}`),
  ...["/", `/${LOCATION}/menu`, `/${LOCATION}/book`, `/${LOCATION}/takeout`, "/zuoying/menu", "/zuoying/book", "/zuoying/takeout"].map((path) => `shop:${path}`),
  // 訂位的條件在表單裡，不是連結：今天的每一種人數，以及接下來幾天的 2 位與 4 位。
  ...Array.from({ length: 12 }, (_, n) => `shop:/${LOCATION}/book?party=${n + 1}&date=${today}`),
  ...Array.from({ length: 6 }, (_, n) => [2, 4].map((party) => `shop:/${LOCATION}/book?party=${party}&date=${addDays(n + 1)}`)).flat(),
  ...Object.values(manifest.pages),
];

function addDays(days: number): string {
  return new Date(Date.parse(today) + days * 24 * 60 * 60 * 1000).toISOString().slice(0, 10);
}

// 在這台裝置上操作過的人，換人時點名字就好。
const RECENT = [{ employeeNumber: "101", name: "小美" }, { employeeNumber: "102", name: "阿宏" }, { employeeNumber: "1", name: "陳老闆" }];

// 不收錄的頁面：登入與付款會離開系統，下載與即時更新不是畫面，平台管理只有我們自己用。
const SKIP = /^\/(auth|platform|onboarding|invite)(\/|$)|\/(export|live|version|presence)(\?|$)/;
const DAY = 24 * 60 * 60 * 1000;

function included(place: Place, from?: Place): boolean {
  if (SKIP.test(place.path)) {
    return false;
  }
  const { pathname, searchParams } = new URL(place.path, "http://localhost");
  const date = searchParams.get("date");
  if (date && Math.abs(Date.parse(date) - Date.parse(today)) > 7 * DAY) {
    return false;
  }
  // 每張帳單都連到那一桌。只收今天與昨天的，不然 60 天的紀錄會有幾百頁。
  if (/^\/pos\/visits\//.test(pathname) && from) {
    const listed = new URL(from.path, "http://localhost").searchParams.get("date");
    return !listed || Math.abs(Date.parse(listed) - Date.parse(today)) <= DAY;
  }
  return true;
}

function get(place: Place): Promise<{ status: number; location?: string; body: string }> {
  const cookies = {
    pp_access: manifest.token, pp_email: "admin@example.com", pp_device: manifest.device,
    NEXT_LOCALE: place.locale,
    // 輸入 PIN 的畫面要在還沒有人操作時才看得到。
    ...(place.path === "/pos" ? { pp_recent: encodeURIComponent(JSON.stringify(RECENT)) } : { pp_operator: manifest.operator }),
  };
  return new Promise((resolve, reject) => {
    const host = place.site === "app" ? "app.localhost" : `${BRAND}.localhost`;
    const req = request(
      {
        host: "localhost", port: PORT, path: place.path,
        headers: { host, accept: "text/html", cookie: Object.entries(cookies).map((c) => c.join("=")).join("; ") },
      },
      (res) => {
        const chunks: Buffer[] = [];
        res.on("data", (chunk) => chunks.push(chunk));
        res.on("end", () => resolve({ status: res.statusCode ?? 0, location: res.headers.location, body: Buffer.concat(chunks).toString() }));
        res.on("error", reject);
      },
    );
    req.on("error", reject);
    req.end();
  });
}

const unescape = (attribute: string) => attribute.replaceAll("&amp;", "&");
const links = (html: string) => [...html.matchAll(/<a\b[^>]*?\shref="([^"]+)"/g)].map((m) => unescape(m[1]));

// ---- 1. 讀取每一頁 ----

const server = spawn("node", [join(web, ".next/standalone/server.js")], {
  stdio: ["ignore", "inherit", "inherit"],
  env: {
    ...process.env, NODE_ENV: "production", PORT,
    HOSTNAME: "localhost", // 不能用 127.0.0.1：Next.js 會把改寫網址當成連到別的網站
    ROOT_DOMAIN: "localhost", APP_URL: "http://app.localhost",
    OIDC_ISSUER: "http://unused.invalid", OIDC_CLIENT_ID: "unused", OIDC_CLIENT_SECRET: "unused",
  },
});
const pages = new Map<string, { place: Place; html: string }>();
const problems: string[] = [];
try {
  const queue = START.map((target): Place => {
    const at = target.indexOf(":");
    return { locale: DEFAULT_LOCALE, site: target.slice(0, at) as Place["site"], path: target.slice(at + 1) };
  });
  const seen = new Set(queue.map(folderOf));
  for (let n = 0; ; n++) {
    try {
      await get({ locale: DEFAULT_LOCALE, site: "app", path: "/pos" });
      break;
    } catch (error) {
      if (n > 60) throw error;
      await sleep(500);
    }
  }

  const visit = async (place: Place) => {
    const { status, location, body } = await get(place);
    if (status !== 200) {
      problems.push(`${place.locale} ${place.site}:${place.path} 收到 ${status} ${location ?? ""}`);
      return;
    }
    // 已經開始輸出才決定轉址的頁面，狀態仍然是 200。
    const redirect = body.match(/id="__next-page-redirect"[^>]*content="[^"]*url=([^"]+)"/)?.[1];
    if (redirect) {
      problems.push(`${place.locale} ${place.site}:${place.path} 轉到 ${redirect}`);
      return;
    }
    pages.set(folderOf(place), { place, html: body });
    for (const href of links(body)) {
      const next = placeOf(href.split("#")[0] || place.path, place, BRAND);
      if (next && included(next, place) && !seen.has(folderOf(next))) {
        seen.add(folderOf(next));
        queue.push(next);
      }
    }
  };
  // 先走完中文，英文讀取同樣的頁面。
  const each = async (places: Place[], fn: (place: Place) => Promise<void>) => {
    let active = 0;
    await Promise.all(
      Array.from({ length: 6 }, async () => {
        for (;;) {
          const place = places.shift();
          if (place) {
            active++;
            await fn(place).finally(() => active--);
          } else if (active === 0) {
            return;
          } else {
            await sleep(20); // 別人正在讀的頁面可能還有新的連結
          }
        }
      }),
    );
  };
  await each(queue, visit);
  for (const locale of LOCALES.slice(1)) {
    await each([...pages.values()].filter((p) => p.place.locale === DEFAULT_LOCALE).map((p) => ({ ...p.place, locale })), visit);
  }
} finally {
  server.kill();
}
if (problems.length > 0) {
  throw new Error(`有 ${problems.length} 頁讀取失敗：\n${problems.join("\n")}`);
}

// ---- 2. 寫成靜態檔 ----

// 入口頁（index.html）由 make showcase 產生，要留著。
await Promise.all(["app", "shop", "go", "en/app", "en/shop", "en/go", "_next", "photos"].map((name) => rm(join(out, name), { recursive: true, force: true })));
const save = async (name: string, content: string) => {
  await mkdir(dirname(join(out, name)), { recursive: true });
  await writeFile(join(out, name), content);
};

// 寫進 <script> 的資料：跳脫會提早結束標籤或換行的字元。
const literal = (value: unknown) =>
  JSON.stringify(value).replace(/[<>\u2028\u2029]/g, (c) => `\\u${c.charCodeAt(0).toString(16).padStart(4, "0")}`);
const escape = (attribute: string) => attribute.replaceAll("&", "&amp;");
const missing = new Map<string, string>();
for (const [folder, { place, html }] of pages) {
  const head = `<script>window.demoPage=${literal({ place, now: now.getTime() })}</script><script src="${BASE}demo.js"></script><meta name="robots" content="noindex"/>`;
  const page = html
    .replace(/<head[^>]*>/, (tag) => tag + head)
    // 直接換成靜態檔的網址，在新分頁打開與複製連結也才能用。
    .replace(/(<a\b[^>]*?\shref=")([^"]+)"/g, (whole, before: string, href: string) => {
      if (href.startsWith("#")) return whole;
      const next = placeOf(unescape(href), place, BRAND);
      if (!next) return whole;
      if (!pages.has(folderOf(next))) {
        missing.set(next.path, place.path);
        return whole;
      }
      return `${before}${escape(BASE + folderOf(next))}"`;
    })
    // 網站的圖示在根目錄。React 接手時會再放一次，所以它的資料裡也要換。
    .replaceAll(/\/((?:favicon|icon|apple-icon)\.(?:ico|svg|png)\?)/g, `${BASE}$1`)
    // 門市的時區為了停在晚餐時間而改過（見 README.md），畫面上寫的還是台北。
    .replaceAll(/([（(])Etc\/GMT[+-]\d+([）)])/g, "$1Asia/Taipei$2")
    // 沒有回應時介面會顯示錯誤。示範已經在下方說明，所以清空這一句，再由 runtime.ts 藏起外框。
    .replaceAll(messages[place.locale].Errors.no_response, "");
  await save(`${folder}index.html`, page);
}

// 情境清單的連結固定，裡面的編號每次產生都不同，所以由這一頁轉過去。
for (const [key, target] of Object.entries(manifest.pages)) {
  const at = target.indexOf(":");
  for (const locale of LOCALES) {
    const url = BASE + folderOf({ locale, site: target.slice(0, at) as Place["site"], path: target.slice(at + 1) });
    await save(
      `${locale === DEFAULT_LOCALE ? "" : `${locale}/`}go/${key}/index.html`,
      `<!doctype html><meta charset="utf-8"><meta name="robots" content="noindex"><title>…</title><link rel="icon" href="${BASE}icon.svg"><meta http-equiv="refresh" content="0;url=${escape(url)}">`,
    );
  }
}

// 入口頁列出的情境都要看得到。
for (const path of Object.values(scenarios).flatMap((group) => Object.values(group))) {
  if (!pages.has(path) && !(path.startsWith("go/") && path.slice(3, -1) in manifest.pages)) {
    throw new Error(`入口頁的 ${path} 不在示範裡`);
  }
}

// 瀏覽器端的程式：拿掉型別，和 places.ts 合成一個檔案。
const site = {
  base: BASE, brand: BRAND, folders: [...pages.keys()],
  text: Object.fromEntries(LOCALES.map((l) => [l, { ...text[l], switchOperator: messages[l].Pos.switch }])),
};
const source = await Promise.all(["places.ts", "runtime.ts"].map((name) => readFile(join(import.meta.dirname, name), "utf8")));
const script = stripTypeScriptTypes(source.join("\n").replaceAll(/^import .*$/gm, "").replaceAll(/^export /gm, ""));
await save("demo.js", `(()=>{const SITE=${literal(site)};\n${script}\n})();\n`);

await cp(join(web, ".next/static"), join(out, "_next/static"), { recursive: true });
if (process.env.DEMO_PHOTOS) {
  await photos(process.env.DEMO_PHOTOS);
}
for (const name of ["favicon.ico", "icon.svg", "apple-icon.png"]) {
  await cp(join(web, "src/app", name), join(out, name));
}

// sharp 是 Next.js 帶來的套件，沒有列在 package.json，所以型別只寫用到的部分。
type Sharp = (file: string, options: { failOn: "none" }) => SharpImage;
type SharpImage = {
  rotate(): SharpImage;
  resize(width: number, height: number, options: { fit: "cover" }): SharpImage;
  jpeg(options: { quality: number; mozjpeg: boolean }): SharpImage;
  toFile(file: string): Promise<unknown>;
};

// 餐點照片縮成菜單上用得到的大小。
async function photos(from: string) {
  const sharp = createRequire(createRequire(import.meta.url).resolve("next/package.json"))("sharp") as Sharp;
  const files = (await readdir(from, { recursive: true })).filter((name) => /\.\w+$/.test(name));
  await Promise.all(
    files.map(async (name) => {
      await mkdir(dirname(join(out, "photos", name)), { recursive: true });
      // 有幾張原圖的結尾不完整，瀏覽器照樣顯示，所以這裡也不當成錯誤。
      await sharp(join(from, name), { failOn: "none" }).rotate().resize(640, 480, { fit: "cover" }).jpeg({ quality: 72, mozjpeg: true }).toFile(join(out, "photos", name));
    }),
  );
}

function required(name: string): string {
  const value = process.env[name];
  if (!value) throw new Error(`沒有設定環境變數 ${name}`);
  return value;
}

console.log(`輸出 ${pages.size} 頁。沒有收錄的連結 ${missing.size} 個：`);
for (const [path, from] of [...missing].slice(0, 30)) {
  console.log(`  ${path}（在 ${from}）`);
}
