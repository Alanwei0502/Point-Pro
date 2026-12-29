import "server-only";

import { readFileSync } from "node:fs";
import { join } from "node:path";

// 頁面目前的版本：網站的建置編號，加上 API 由內容算出的版本。
// 要包含建置編號：部署之後就算內容沒變，也要讓開著的頁面換成新的程式。
// 舊的程式送出表單時，新的伺服器不認得，會送不出去。
export const pageVersion = (contentVersion: string) => `${(buildId ??= readBuildId())}.${contentVersion}`;

let buildId: string | undefined;

function readBuildId(): string {
  try {
    return readFileSync(join(/* turbopackIgnore: true */ process.cwd(), ".next/BUILD_ID"), "utf8").trim();
  } catch {
    return "dev"; // next dev 沒有這個檔案，改了程式會自己更新
  }
}
