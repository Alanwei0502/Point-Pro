import { useTranslations } from "next-intl";

import { buttonVariants } from "@/components/ui/button";

// 按 Tab 的第一站：跳過每一頁都一樣的選單。平常看不見，有焦點才出現。
export function SkipLink() {
  const t = useTranslations("Common");
  return (
    <a href="#main" className={`${buttonVariants()} sr-only focus:not-sr-only focus:absolute focus:top-2 focus:left-2 focus:z-50 focus:px-3 focus:py-2`}>
      {t("skipToContent")}
    </a>
  );
}
