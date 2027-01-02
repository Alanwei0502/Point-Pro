import { getLocale, getTranslations } from "next-intl/server";
import Image from "next/image";
import type { ReactNode } from "react";

import { ThemeToggle } from "@/components/theme-toggle";
import { buttonVariants } from "@/components/ui/button";
import logo from "@/features/site/logo.svg";
import type { Locale } from "@/i18n/routing";
import { marketingHref, showcase } from "@/lib/marketing";

// 產品網站每一頁上方的列。languageHref 是這一頁另一個語系的網址，children 放在最右邊。
export async function SiteHeader({ languageHref, children }: { languageHref: (locale: Locale) => string; children?: ReactNode }) {
  const [t, product, locale] = await Promise.all([getTranslations("Site"), getTranslations("Metadata"), getLocale()]);
  const other = locale === "en" ? { lang: "zh-TW", label: "繁體中文" } as const : { lang: "en", label: "English" } as const;

  return (
    <header className="border-b">
      <div className="mx-auto flex w-full max-w-7xl items-center justify-between px-4 py-4">
        <a href={marketingHref(locale, showcase.basePath)} className="flex items-center gap-2.5 text-lg font-semibold tracking-tight">
          {/* 旁邊就是產品名稱，所以 alt 是空的。 */}
          <Image src={logo} alt="" unoptimized loading="eager" className="size-9" />
          {product("title")}
        </a>
        <nav aria-label={t("navLabel")} className="flex items-center gap-1">
          <a href={languageHref(other.lang)} hrefLang={other.lang} lang={other.lang} className={buttonVariants({ variant: "ghost" })}>
            {other.label}
          </a>
          <ThemeToggle />
          {children}
        </nav>
      </div>
    </header>
  );
}
