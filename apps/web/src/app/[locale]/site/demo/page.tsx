import { ChevronRight } from "lucide-react";
import { getLocale, getTranslations } from "next-intl/server";
import { notFound } from "next/navigation";

import { buttonVariants } from "@/components/ui/button";
import { featureArt } from "@/features/site/feature-art";
import { InView } from "@/features/site/in-view";
import { scenarios } from "@/features/site/scenarios";
import { SiteHeader } from "@/features/site/site-header";
import { demoHref, marketingHref, showcase } from "@/lib/marketing";
import { titled } from "@/lib/page-title";

import "@/features/site/site.css";

export const generateMetadata = titled("Demo.title");

const main = [
  { key: "pos", path: scenarios.live.floor },
  { key: "guest", path: scenarios.ordering.scan },
  { key: "office", path: scenarios.locations.sales },
] as const;

const groups = Object.keys(scenarios) as (keyof typeof scenarios)[];

// 公開示範的入口，列出每一種情境。只有 GitHub Pages 有示範（見 demo/README.md），其他環境沒有這一頁。
export default async function DemoPage() {
  if (!showcase.basePath) {
    notFound();
  }
  const [t, site, locale] = await Promise.all([getTranslations("Demo"), getTranslations("Site"), getLocale()]);
  const home = demoHref(locale, showcase.basePath);

  return (
    <div className="site flex flex-1 flex-col overflow-x-clip">
      <SiteHeader languageHref={(other) => demoHref(other, showcase.basePath)}>
        <a href={marketingHref(locale, showcase.basePath)} className={buttonVariants({ variant: "outline" })}>
          {site("backHome")}
        </a>
      </SiteHeader>

      <main className="mx-auto flex w-full max-w-7xl flex-col gap-16 px-4 py-12 lg:py-20">
        <section className="flex flex-col gap-10">
          <div className="flex max-w-2xl flex-col gap-4">
            <h1 className="text-4xl leading-tight font-semibold tracking-tight text-balance">{t("title")}</h1>
            <p className="text-lg text-pretty text-muted-foreground">{t("lead")}</p>
            <p className="text-pretty text-muted-foreground">{t("hint")}</p>
          </div>
          <ul aria-label={t("mainTitle")} className="grid gap-4 md:grid-cols-3">
            {main.map(({ key, path }) => (
              <li key={key}>
                <a href={home + path} className="flex h-full items-center justify-between gap-4 rounded-xl border p-6 transition-colors hover:bg-muted">
                  <span className="flex flex-col gap-1">
                    <span className="text-xl font-semibold">{t(`main.${key}.title`)}</span>
                    <span className="text-muted-foreground">{t(`main.${key}.text`)}</span>
                  </span>
                  <ChevronRight aria-hidden className="size-5 shrink-0" />
                </a>
              </li>
            ))}
          </ul>
        </section>

        <section>
          <h2 className="text-3xl font-semibold tracking-tight">{t("scenariosTitle")}</h2>
          <div className="mt-10 grid gap-x-8 gap-y-12 md:grid-cols-2 lg:grid-cols-3">
            {groups.map((group) => {
              const Art = featureArt[group];
              return (
                <InView key={group} className="flex flex-col gap-3">
                  <div aria-hidden className="flex h-36 items-center justify-center overflow-hidden rounded-xl bg-muted select-none">
                    <Art />
                  </div>
                  <h3 className="text-lg font-semibold">{t(`groups.${group}.title`)}</h3>
                  <ul className="divide-y border-y">
                    {Object.entries(scenarios[group]).map(([item, path]) => (
                      <li key={item}>
                        <a href={home + path} className="flex items-center justify-between gap-3 py-2.5 hover:underline hover:underline-offset-4">
                          {/* 每一組的名稱不同，組合起來的 key 型別推不出來；有沒有漏由 scenarios.test.ts 檢查。 */}
                          {t(`groups.${group}.items.${item}` as "groups.live.items.floor")}
                          <ChevronRight aria-hidden className="size-4 shrink-0 text-muted-foreground" />
                        </a>
                      </li>
                    ))}
                  </ul>
                </InView>
              );
            })}
          </div>
        </section>
      </main>
    </div>
  );
}
