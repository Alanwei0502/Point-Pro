import { getTranslations } from "next-intl/server";
import { connection } from "next/server";

import { Badge } from "@/components/ui/badge";
import { api } from "@/lib/api/client";
import { getApiHealth } from "@/lib/api/health";

// Server Component：在伺服器端呼叫 Go API，再把結果渲染成 HTML。
// 外層要包 <Suspense>：狀態是每個請求即時查詢的，頁面其他部分不用等它。
export async function ApiHealthStatus() {
  // 告訴 Next.js 這裡要等到真正的請求才執行，不要在建置時預先產生。
  await connection();

  const [health, t] = await Promise.all([
    getApiHealth(api),
    getTranslations("ApiHealth"),
  ]);

  if (health.state === "ok") {
    return (
      <div className="flex items-center gap-3">
        <Badge>{t("ok")}</Badge>
        <span className="text-sm text-muted-foreground">
          {t("version", { version: health.version })}
        </span>
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-2">
      <Badge variant="destructive">{t("unreachable")}</Badge>
      <p className="text-sm text-muted-foreground">{t("unreachableHint")}</p>
    </div>
  );
}

export async function ApiHealthStatusFallback() {
  const t = await getTranslations("ApiHealth");
  return <Badge variant="outline">{t("checking")}</Badge>;
}
