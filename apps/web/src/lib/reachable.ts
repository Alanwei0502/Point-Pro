const TIMEOUT_MS = 5_000;

// 現在連不連得到網站。不能只看 navigator.onLine：Wi-Fi 還在、但對外的網路斷了時，它仍然是 true。
// robots.txt 每個網域都有，內容很小，而且由 Next.js 自己回應，部署中也會失敗。
export async function reachable(): Promise<boolean> {
  try {
    const response = await fetch("/robots.txt", {
      method: "HEAD",
      cache: "no-store",
      signal: AbortSignal.timeout(TIMEOUT_MS),
    });
    return response.ok;
  } catch {
    return false;
  }
}
