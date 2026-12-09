import { getTranslations } from "next-intl/server";
import { Suspense } from "react";

import {
  ApiHealthStatus,
  ApiHealthStatusFallback,
} from "@/components/api-health-status";
import { LocaleSwitcher } from "@/components/locale-switcher";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";

export default async function HomePage() {
  const t = await getTranslations();

  return (
    <main className="mx-auto flex w-full max-w-2xl flex-1 flex-col gap-8 px-4 py-16">
      <header className="flex flex-wrap items-start justify-between gap-4">
        <div className="flex flex-col gap-2">
          <h1 className="text-3xl font-semibold tracking-tight">
            {t("HomePage.title")}
          </h1>
          <p className="text-muted-foreground">{t("HomePage.subtitle")}</p>
        </div>
        <LocaleSwitcher />
      </header>

      <Card>
        <CardHeader>
          <CardTitle>{t("ApiHealth.title")}</CardTitle>
        </CardHeader>
        <CardContent>
          <Suspense fallback={<ApiHealthStatusFallback />}>
            <ApiHealthStatus />
          </Suspense>
        </CardContent>
      </Card>
    </main>
  );
}
