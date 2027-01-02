import type { VariantProps } from "class-variance-authority";
import { cn } from "cn";
import type { Metadata } from "next";
import { getLocale, getTranslations } from "next-intl/server";
import Image from "next/image";
import type { CSSProperties, ReactNode } from "react";

import { ThemeToggle } from "@/components/theme-toggle";
import { buttonVariants } from "@/components/ui/button";
import { featureArt, LocationDots } from "@/features/site/feature-art";
import { InView } from "@/features/site/in-view";
import { KitchenDemo } from "@/features/site/kitchen-demo";
import logo from "@/features/site/logo.svg";
import { TabletDemo } from "@/features/site/tablet-demo";
import { marketingHref } from "@/lib/marketing";

import "@/features/site/site.css";

// 發布到 GitHub Pages 的首頁（make showcase）。那裡只有這一頁，沒有後台可以登入。
const showcase = process.env.SHOWCASE_BASE_PATH;

// 經營章魚小二的公司，資料和公司官網一致。
const company = { url: "https://alanwei0502.github.io/octomind/", taxId: "62257899" } as const;

const features = ["reservations", "ordering", "live", "payment", "locations", "control"] as const;

const plans = [
  { key: "free", locations: 1 },
  { key: "pro", locations: 20 },
] as const;

export async function generateMetadata(): Promise<Metadata> {
  const [t, product, locale] = await Promise.all([getTranslations("Site"), getTranslations("Metadata"), getLocale()]);
  const title = t("metaTitle");
  const description = t("lead");
  return { title, description, openGraph: { type: "website", siteName: product("title"), title, description, locale: locale.replace("-", "_") } };
}

// 產品首頁：完全靜態，建置時就產生中英文兩份。
//
// 不能讀取執行期的設定（例如網域），所以後台的連結是 /start，由 proxy.ts 轉到正確的網址。
// 這裡的連結都用 <a>：/start 會離開這個網域，切換語系則是另一份靜態頁面。
export default async function HomePage() {
  const [t, product, locale] = await Promise.all([getTranslations("Site"), getTranslations("Metadata"), getLocale()]);
  const other = locale === "en" ? { lang: "zh-TW", label: "繁體中文" } as const : { lang: "en", label: "English" } as const;

  return (
    <div className="site flex flex-1 flex-col overflow-x-clip">
      <header className="border-b">
        <div className="mx-auto flex w-full max-w-7xl items-center justify-between px-4 py-4">
          <span className="flex items-center gap-2.5 text-lg font-semibold tracking-tight">
            {/* 旁邊就是產品名稱，所以 alt 是空的。 */}
            <Image src={logo} alt="" unoptimized loading="eager" className="size-9" />
            {product("title")}
          </span>
          <nav aria-label={t("navLabel")} className="flex items-center gap-1">
            <a href={marketingHref(other.lang, showcase)} hrefLang={other.lang} lang={other.lang} className={buttonVariants({ variant: "ghost" })}>
              {other.label}
            </a>
            <ThemeToggle />
            {!showcase && <StartLink variant="outline">{t("logIn")}</StartLink>}
          </nav>
        </div>
      </header>

      <main>
        <section className="mx-auto grid w-full max-w-7xl items-center gap-12 px-4 pt-10 pb-14 lg:grid-cols-[minmax(0,22rem)_minmax(0,1fr)] lg:gap-14 lg:py-20">
          <div className="flex flex-col items-start gap-6">
            <h1 className="rise text-4xl leading-tight font-semibold tracking-tight text-balance md:text-5xl md:leading-tight">
              {t("headline")}
            </h1>
            <p style={delay(100)} className="rise text-lg text-pretty text-muted-foreground">
              {t("lead")}
            </p>
            {!showcase && (
              <div style={delay(200)} className="rise">
                <StartLink size="lg">{t("start")}</StartLink>
              </div>
            )}
          </div>
          <TabletDemo />
        </section>

        {/* 固定用深色：和前後的段落分開，深色主題的門市畫面也長這樣。 */}
        <section className="dark border-y bg-background text-foreground">
          <div className="mx-auto w-full max-w-7xl px-4 py-14 lg:py-24">
            <KitchenDemo />
          </div>
        </section>

        <section className="mx-auto w-full max-w-7xl px-4 py-14 lg:py-24">
          <h2 className="reveal text-3xl font-semibold tracking-tight text-balance md:text-4xl">{t("featuresTitle")}</h2>
          <ul className="mt-10 grid gap-x-8 gap-y-10 sm:grid-cols-2 lg:grid-cols-3">
            {features.map((key) => {
              const Art = featureArt[key];
              return (
                <li key={key} className="reveal">
                  <InView className="flex flex-col gap-2">
                    <div aria-hidden className="mb-2 flex h-36 sm:mb-3 sm:h-44 items-center justify-center overflow-hidden rounded-xl bg-muted select-none">
                      <Art />
                    </div>
                    <h3 className="text-lg font-semibold">{t(`features.${key}.title`)}</h3>
                    <p className="text-pretty text-muted-foreground">{t(`features.${key}.text`)}</p>
                  </InView>
                </li>
              );
            })}
          </ul>
        </section>

        <section className="border-t bg-muted/40">
          <div className="mx-auto w-full max-w-7xl px-4 py-14 lg:py-24">
            <h2 className="reveal text-3xl font-semibold tracking-tight text-balance md:text-4xl">{t("plansTitle")}</h2>
            <div className="mt-10 grid gap-6 md:grid-cols-2">
              {plans.map(({ key, locations }) => (
                <InView key={key} className="reveal flex flex-col gap-2 rounded-xl border bg-background p-6">
                  <h3 className="text-xl font-semibold">{t(`plans.${key}.title`)}</h3>
                  <p className="text-2xl font-semibold">{t(`plans.${key}.limit`)}</p>
                  <p className="text-pretty text-muted-foreground">{t(`plans.${key}.text`)}</p>
                  <div className="mt-4">
                    <LocationDots count={locations} />
                  </div>
                </InView>
              ))}
            </div>
          </div>
        </section>
      </main>

      <footer className="mt-auto border-t">
        <div className="mx-auto flex w-full max-w-7xl flex-wrap justify-between gap-x-8 gap-y-2 px-4 py-8 text-sm text-muted-foreground">
          <p>
            {t.rich("operator", {
              company: (name) => (
                <a href={company.url} className="underline underline-offset-4">
                  {name}
                </a>
              ),
            })}
          </p>
          <p>{t("taxId", { id: company.taxId })}</p>
        </div>
      </footer>
    </div>
  );
}

// 進場動畫的先後。
const delay = (ms: number) => ({ "--d": `${ms}ms` }) as CSSProperties;

// 前往後台。
function StartLink({ children, ...style }: { children: ReactNode } & VariantProps<typeof buttonVariants>) {
  return (
    // eslint-disable-next-line @next/next/no-html-link-for-pages -- /start 不是頁面，會轉到另一個網域
    <a href="/start" className={cn(buttonVariants(style))}>
      {children}
    </a>
  );
}
