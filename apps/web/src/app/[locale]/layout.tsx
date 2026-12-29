import type { Metadata } from "next";
import { getLocale, getTranslations } from "next-intl/server";
import { Geist, Geist_Mono } from "next/font/google";

import { ClientMessages } from "@/components/client-messages";
import { ThemeScript } from "@/components/theme-script";
import { routing } from "@/i18n/routing";

import "../globals.css";

const geistSans = Geist({
  variable: "--font-geist-sans",
  subsets: ["latin"],
});

const geistMono = Geist_Mono({
  variable: "--font-geist-mono",
  subsets: ["latin"],
  preload: false, // 只有後台的兩個頁面用到，用到時才下載
});

// 建置時先為每個語系產生靜態外殼；動態的部分（例如 API 狀態）在請求時串流補上。
export function generateStaticParams() {
  return routing.locales.map((locale) => ({ locale }));
}

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations("Metadata");
  return {
    title: t("title"),
    description: t("description"),
  };
}

export default async function RootLayout({
  children,
}: LayoutProps<"/[locale]">) {
  const locale = await getLocale();

  return (
    <html
      lang={locale}
      className={`${geistSans.variable} ${geistMono.variable} h-full antialiased`}
      // ThemeScript 會在 React 接手前加上 dark，和伺服器輸出的不同是預期的。
      suppressHydrationWarning
    >
      <head>
        <ThemeScript />
      </head>
      <body className="flex min-h-full flex-col">
        {/* 這裡只給 error.tsx 用；site、app、shop 各自決定要送哪些翻譯。 */}
        <ClientMessages only={["ErrorPage"]}>{children}</ClientMessages>
      </body>
    </html>
  );
}
