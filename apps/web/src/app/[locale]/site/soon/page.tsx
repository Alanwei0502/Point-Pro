import { getLocale, getTranslations } from "next-intl/server";
import { notFound } from "next/navigation";

import { buttonVariants } from "@/components/ui/button";
import { SiteHeader } from "@/features/site/site-header";
import { demoHref, marketingHref, showcase, startHref } from "@/lib/marketing";
import { titled } from "@/lib/page-title";

export const generateMetadata = titled("Site.soonTitle", { robots: { index: false } });

// 還沒有後台可以登入時，GitHub Pages 首頁的「登入」與「免費開店」會到這裡。其他環境沒有這一頁。
export default async function SoonPage() {
  if (!showcase.basePath) {
    notFound();
  }
  const [t, demo, locale] = await Promise.all([getTranslations("Site"), getTranslations("Demo"), getLocale()]);

  return (
    <>
      <SiteHeader languageHref={(other) => startHref(other, { basePath: showcase.basePath })} />
      <main className="mx-auto flex max-w-md flex-1 flex-col items-center justify-center gap-4 px-4 py-24 text-center">
        <h1 className="text-2xl font-semibold">{t("soonTitle")}</h1>
        <p className="text-pretty text-muted-foreground">{t("soonHint")}</p>
        <div className="flex flex-wrap justify-center gap-3">
          <a href={demoHref(locale, showcase.basePath)} className={buttonVariants()}>
            {demo("open")}
          </a>
          <a href={marketingHref(locale, showcase.basePath)} className={buttonVariants({ variant: "outline" })}>
            {t("backHome")}
          </a>
        </div>
      </main>
    </>
  );
}
