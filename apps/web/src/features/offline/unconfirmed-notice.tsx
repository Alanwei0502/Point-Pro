import { useTranslations } from "next-intl";

import { ButtonLink } from "@/components/button-link";

// 補傳時對不上的離線紀錄還沒有人處理時，每一台門市裝置的每一頁都看得到。只是提醒，不擋任何操作。
export function UnconfirmedNotice({ count }: { count: number }) {
  const t = useTranslations("Unconfirmed");
  if (count === 0) {
    return null;
  }
  return (
    <div className="w-full px-2 pt-2">
      <div role="status" className="flex flex-wrap items-center gap-x-4 gap-y-2 rounded-lg bg-red-700 px-3 py-1 text-white">
        <p className="min-w-0 flex-1 basis-64 text-lg font-semibold">{t("notice", { count })}</p>
        <ButtonLink href="/pos/unconfirmed" variant="outline" size="lg" className="text-foreground">
          {t("view")}
        </ButtonLink>
      </div>
    </div>
  );
}
