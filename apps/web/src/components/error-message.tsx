"use client";

import { useTranslations } from "next-intl";

import { Button } from "@/components/ui/button";

// 沒有預期到的錯誤，例如連不上 Go API。細節只在伺服器的 log。
// retry 要用 Next.js 給 error.tsx 的 retry，不能用 reset：reset 不會重新讀取資料，按了還是同一個錯誤。
// recovering 代表會自己恢復，不用一直按。
export function ErrorMessage({ retry, recovering }: { retry: () => void; recovering?: boolean }) {
  const t = useTranslations("ErrorPage");
  return (
    <main className="mx-auto flex max-w-md flex-1 flex-col items-center justify-center gap-4 px-4 py-24 text-center">
      <h1 className="text-2xl font-semibold">{t("title")}</h1>
      <p className="text-muted-foreground">{t(recovering ? "recovering" : "description")}</p>
      <Button onClick={retry}>{t("retry")}</Button>
    </main>
  );
}
