"use client";

import { Moon, Sun } from "lucide-react";
import { useTranslations } from "next-intl";

import { Button } from "@/components/ui/button";
import { toggleTheme } from "@/lib/theme";

// 兩個圖示都輸出，由 CSS 決定顯示哪一個：伺服器不知道使用者的主題，
// 用 state 決定的話，伺服器與瀏覽器的結果會不一致。
export function ThemeToggle() {
  const t = useTranslations("ThemeToggle");
  return (
    <Button type="button" size="icon-sm" variant="outline" aria-label={t("label")} title={t("label")} onClick={toggleTheme}>
      <Moon aria-hidden className="dark:hidden" />
      <Sun aria-hidden className="hidden dark:block" />
    </Button>
  );
}
