import type { VariantProps } from "class-variance-authority";
import { cn } from "cn";
import {
  BellRing,
  CalendarCheck,
  CreditCard,
  type LucideIcon,
  QrCode,
  ShieldCheck,
  Store,
} from "lucide-react";
import type { Metadata } from "next";
import { getLocale, getTranslations } from "next-intl/server";
import type { ReactNode } from "react";

import { ThemeToggle } from "@/components/theme-toggle";
import { Badge } from "@/components/ui/badge";
import { buttonVariants } from "@/components/ui/button";

const repository = "https://github.com/Alanwei0502/Point-Pro";

const features: [key: "reservations" | "ordering" | "live" | "payment" | "locations" | "control", icon: LucideIcon][] = [
  ["reservations", CalendarCheck],
  ["ordering", QrCode],
  ["live", BellRing],
  ["payment", CreditCard],
  ["locations", Store],
  ["control", ShieldCheck],
];

export async function generateMetadata(): Promise<Metadata> {
  const [t, locale] = await Promise.all([getTranslations("Site"), getLocale()]);
  const title = t("metaTitle");
  const description = t("lead");
  return { title, description, openGraph: { type: "website", siteName: "Point Pro", title, description, locale: locale.replace("-", "_") } };
}

// 產品首頁：完全靜態，建置時就產生中英文兩份。
//
// 不能讀取執行期的設定（例如網域），所以後台的連結是 /start，由 proxy.ts 轉到正確的網址。
// 這裡的連結都用 <a>：/start 會離開這個網域，切換語系則是另一份靜態頁面。
export default async function HomePage() {
  const [t, locale] = await Promise.all([getTranslations("Site"), getLocale()]);
  const other = locale === "en" ? { href: "/", lang: "zh-TW", label: "繁體中文" } : { href: "/en", lang: "en", label: "English" };

  return (
    <>
      <header className="border-b">
        <div className="mx-auto flex w-full max-w-6xl items-center justify-between px-4 py-4">
          <span className="text-lg font-semibold tracking-tight">Point Pro</span>
          <nav aria-label={t("navLabel")} className="flex items-center gap-1">
            <a href={other.href} hrefLang={other.lang} lang={other.lang} className={buttonVariants({ variant: "ghost" })}>
              {other.label}
            </a>
            <ThemeToggle />
            <StartLink variant="outline">
              {t("logIn")}
            </StartLink>
          </nav>
        </div>
      </header>

      <main>
        <section className="mx-auto grid w-full max-w-6xl items-center gap-12 px-4 py-16 md:grid-cols-2 md:py-24">
          <div className="flex flex-col items-start gap-6">
            <h1 className="text-4xl leading-tight font-semibold tracking-tight text-balance md:text-5xl">{t("headline")}</h1>
            <p className="text-lg text-pretty text-muted-foreground">{t("lead")}</p>
            <StartLink size="lg">
              {t("start")}
            </StartLink>
          </div>
          <Preview />
        </section>

        <section className="border-y bg-muted/40">
          <div className="mx-auto w-full max-w-6xl px-4 py-16">
            <h2 className="text-3xl font-semibold tracking-tight">{t("featuresTitle")}</h2>
            <ul className="mt-10 grid gap-x-10 gap-y-10 sm:grid-cols-2 lg:grid-cols-3">
              {features.map(([key, Icon]) => (
                <li key={key} className="flex flex-col gap-2">
                  <Icon aria-hidden className="size-6" />
                  <h3 className="text-lg font-semibold">{t(`features.${key}.title`)}</h3>
                  <p className="text-pretty text-muted-foreground">{t(`features.${key}.text`)}</p>
                </li>
              ))}
            </ul>
          </div>
        </section>

        <section className="mx-auto w-full max-w-6xl px-4 py-16">
          <h2 className="text-3xl font-semibold tracking-tight">{t("plansTitle")}</h2>
          <div className="mt-10 grid gap-6 md:grid-cols-2">
            {(["free", "pro"] as const).map((plan) => (
              <div key={plan} className="flex flex-col gap-2 rounded-xl border p-6">
                <h3 className="text-xl font-semibold">{t(`plans.${plan}.title`)}</h3>
                <p className="text-2xl font-semibold">{t(`plans.${plan}.limit`)}</p>
                <p className="text-muted-foreground">{t(`plans.${plan}.text`)}</p>
              </div>
            ))}
          </div>
        </section>
      </main>

      <footer className="mt-auto border-t">
        <p className="mx-auto w-full max-w-6xl px-4 py-8 text-sm text-muted-foreground">
          {t("footer")}{" "}
          <a href={repository} className="underline underline-offset-4">
            GitHub
          </a>
        </p>
      </footer>
    </>
  );
}

// 前往後台。
function StartLink({ children, ...style }: { children: ReactNode } & VariantProps<typeof buttonVariants>) {
  return (
    // eslint-disable-next-line @next/next/no-html-link-for-pages -- /start 不是頁面，會轉到另一個網域
    <a href="/start" className={cn(buttonVariants(style))}>
      {children}
    </a>
  );
}

// 示意畫面：顧客在手機點餐，門市立刻看到訂單。只是裝飾，內容在旁邊的文字都有說明。
async function Preview() {
  const t = await getTranslations("Site.preview");
  return (
    <div aria-hidden className="relative mx-auto w-full max-w-md pb-16 pl-16 select-none">
      <div className="rounded-xl border bg-card p-5 shadow-sm">
        <div className="flex items-center justify-between">
          <p className="font-semibold">{t("orders")}</p>
          <Badge>{t("new")}</Badge>
        </div>
        <Line name={t("item1")} note={t("note1")} price="NT$180" />
        <Line name={t("item2")} note={t("note2")} price="NT$60" />
        <p className="mt-4 border-t pt-4 text-right font-semibold">NT$240</p>
      </div>
      <div className="absolute bottom-0 left-0 w-40 rounded-2xl border bg-background p-4 shadow-lg">
        <p className="text-xs text-muted-foreground">{t("table")}</p>
        <p className="mt-1 text-sm font-semibold">{t("item1")}</p>
        <p className="mt-3 rounded-lg bg-primary py-2 text-center text-xs font-medium text-primary-foreground">{t("submit")}</p>
      </div>
    </div>
  );
}

function Line({ name, note, price }: { name: string; note: string; price: string }) {
  return (
    <div className="mt-4 flex items-baseline justify-between gap-4">
      <div>
        <p>{name}</p>
        <p className="text-sm text-muted-foreground">{note}</p>
      </div>
      <p className="tabular-nums">{price}</p>
    </div>
  );
}
