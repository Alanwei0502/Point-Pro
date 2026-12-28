import "server-only";

import { env } from "./env";

// 品牌顧客頁面的完整網址。協定與 port 和後台相同。
export function shopUrl(brand: string, path: string): string {
  const url = new URL(path, env.appUrl);
  url.hostname = `${brand}.${env.rootDomain}`;
  return url.href;
}
