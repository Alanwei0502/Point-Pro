import { getTranslations } from "next-intl/server";
import { redirect } from "next/navigation";

import { AccountMenu } from "@/components/account-menu";
import { Link } from "@/components/link";
import { Badge } from "@/components/ui/badge";
import { getMe } from "@/lib/brand";
import { titled } from "@/lib/page-title";

export const generateMetadata = titled("AppHome.chooseBrand");

// 後台首頁：沒有品牌就去開店，只有一個就直接進去，多個才需要選擇。
export default async function AppHomePage() {
  const { memberships, platformAdmin } = await getMe();
  if (memberships.length === 0) {
    redirect(platformAdmin ? "/platform" : "/onboarding");
  }
  if (memberships.length === 1 && !platformAdmin) {
    redirect(`/${memberships[0].brandSlug}`);
  }

  const t = await getTranslations();
  return (
    <main className="mx-auto flex w-full max-w-2xl flex-1 flex-col gap-6 px-4 py-16">
      <header className="flex items-center justify-between gap-4">
        <h1 className="text-2xl font-semibold tracking-tight">{t("AppHome.chooseBrand")}</h1>
        <AccountMenu />
      </header>
      <ul className="flex flex-col divide-y rounded-lg border">
        {memberships.map((m) => (
          <li key={m.brandSlug}>
            <Link href={`/${m.brandSlug}`} className="flex items-center justify-between p-4 hover:bg-muted">
              {m.brandName}
              <Badge variant="outline">{t(`Role.${m.role}`)}</Badge>
            </Link>
          </li>
        ))}
      </ul>
      <Link href="/onboarding" className="text-sm underline underline-offset-4">
        {t("AppHome.newBrand")}
      </Link>
      {platformAdmin && (
        <Link href="/platform" className="text-sm underline underline-offset-4">
          {t("Platform.title")}
        </Link>
      )}
    </main>
  );
}
