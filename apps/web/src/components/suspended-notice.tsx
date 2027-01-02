import { getTranslations } from "next-intl/server";

import { Alert, AlertDescription } from "@/components/ui/alert";

// 品牌被平台停用時，在每一頁上方說明為什麼不能修改。
export async function SuspendedNotice() {
  const t = await getTranslations("Common");
  return (
    <div className="mx-auto w-full max-w-6xl px-4 pt-4 pos:max-w-none pos:px-2 pos:pt-2">
      <Alert variant="destructive">
        <AlertDescription>{t("suspended")}</AlertDescription>
      </Alert>
    </div>
  );
}
