// 離線收銀機的 service worker（docs/adr/0009-offline-register-event-log.md）。
// 只做一件事：門市頁面連不上時，改開存好的離線收銀畫面。由 src/lib/offline/shell.ts 註冊並存檔，
// 名稱與網址要和它一致。平常的頁面與資料都不經過快取。
const CACHE = "takotable-offline";
const PAGE = "/pos/offline";
// Wi-Fi 還在但對外的網路斷了時，瀏覽器會等很久才放棄。
const WAIT_MS = 10_000;

self.addEventListener("install", () => self.skipWaiting());
self.addEventListener("activate", (event) => event.waitUntil(self.clients.claim()));

self.addEventListener("fetch", (event) => {
  const { request } = event;
  const url = new URL(request.url);
  if (request.method !== "GET" || url.origin !== self.location.origin) {
    return;
  }
  if (request.mode !== "navigate") {
    if (url.pathname.startsWith("/_next/static/")) {
      event.respondWith(saved(request).then((found) => found ?? fetch(request)));
    }
    return;
  }
  // 範圍 /pos 也包含 /possum 這種品牌的後台，要排除。
  if (url.pathname === PAGE) {
    event.respondWith(saved(PAGE).then((found) => found ?? fetch(request)));
  } else if (url.pathname === "/pos" || url.pathname.startsWith("/pos/")) {
    event.respondWith(open(request));
  }
});

async function saved(key) {
  const cache = await caches.open(CACHE);
  return cache.match(key, { ignoreVary: true });
}

async function open(request) {
  const ready = await saved(PAGE);
  if (!ready) {
    return fetch(request);
  }
  // 網址也要換：同一份畫面放在別的網址，Next.js 會以為自己在另一頁。
  const fallback = () => Response.redirect(PAGE);
  try {
    const response = await fetch(request, { signal: AbortSignal.timeout(WAIT_MS) });
    // 網站本身故障，或正在更新。
    return [502, 503, 504].includes(response.status) ? fallback() : response;
  } catch {
    return fallback();
  }
}
