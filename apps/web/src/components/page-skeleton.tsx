import { useTranslations } from "next-intl";

import { RefreshMissing } from "@/components/refresh-missing";

// 第一次打開網站、等資料時的骨架畫面。換頁用 components/link.tsx 的進度條。
// 延遲一下才出現：多數頁面很快就好，馬上顯示反而會閃一下。
export function PageSkeleton() {
  const t = useTranslations("Common");
  return (
    <div role="status" className="flex animate-in flex-col gap-6 fade-in fill-mode-backwards delay-150">
      <span className="sr-only">{t("loading")}</span>
      <RefreshMissing />
      <Bar className="h-8 w-40" />
      <div className="flex flex-col gap-3">
        {["w-full", "w-full", "w-full", "w-2/3"].map((width, i) => (
          <Bar key={i} className={`h-16 ${width}`} />
        ))}
      </div>
    </div>
  );
}

function Bar({ className }: { className: string }) {
  return <div aria-hidden className={`animate-pulse rounded-lg bg-muted ${className}`} />;
}
