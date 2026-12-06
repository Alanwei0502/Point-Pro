"use client";

import { useLocale, useTranslations } from "next-intl";
import { useTransition } from "react";

import { Button } from "@/components/ui/button";
import { usePathname, useRouter } from "@/i18n/navigation";
import { routing } from "@/i18n/routing";

// Client Component：需要點擊事件，所以在瀏覽器端執行。
// 切換時 next-intl 會更新語系 cookie，再重新取得目前頁面。
export function LocaleSwitcher() {
  const t = useTranslations("LocaleSwitcher");
  const locale = useLocale();
  const router = useRouter();
  const pathname = usePathname();
  const [isPending, startTransition] = useTransition();

  return (
    <div role="group" aria-label={t("label")} className="flex gap-2">
      {routing.locales.map((l) => (
        <Button
          key={l}
          size="sm"
          variant={l === locale ? "default" : "outline"}
          aria-pressed={l === locale}
          disabled={isPending}
          onClick={() =>
            startTransition(() => router.replace(pathname, { locale: l }))
          }
        >
          {t(l)}
        </Button>
      ))}
    </div>
  );
}
