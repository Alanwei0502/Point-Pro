import { getTranslations } from "next-intl/server";
import { Suspense } from "react";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { unwrap } from "@/lib/api/result";
import { currentEmail, sessionApi } from "@/lib/auth/session";

export default async function AppHomePage() {
  const t = await getTranslations("AppHome");

  return (
    <main className="mx-auto flex w-full max-w-2xl flex-1 flex-col gap-8 px-4 py-16">
      <header className="flex items-start justify-between gap-4">
        <h1 className="text-3xl font-semibold tracking-tight">{t("title")}</h1>
        <form action="/auth/logout" method="post">
          <Button type="submit" variant="outline">
            {t("logout")}
          </Button>
        </form>
      </header>
      <Suspense fallback={<p className="text-muted-foreground">{t("loading")}</p>}>
        <Memberships />
      </Suspense>
    </main>
  );
}

async function Memberships() {
  const [me, email, t] = await Promise.all([
    sessionApi().then(async (api) => unwrap(await api.GET("/me"))),
    currentEmail(),
    getTranslations(),
  ]);

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("AppHome.signedInAs", { email: email ?? "" })}</CardTitle>
      </CardHeader>
      <CardContent>
        {me.memberships.length === 0 ? (
          <p className="text-muted-foreground">{t("AppHome.noBrand")}</p>
        ) : (
          <ul className="flex flex-col gap-2">
            {me.memberships.map((m) => (
              <li key={m.brandSlug} className="flex items-center gap-2">
                {m.brandName}
                <Badge variant="outline">{t(`Role.${m.role}`)}</Badge>
              </li>
            ))}
          </ul>
        )}
      </CardContent>
    </Card>
  );
}
