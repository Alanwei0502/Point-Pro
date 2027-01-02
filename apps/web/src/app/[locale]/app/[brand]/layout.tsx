import { getTranslations } from "next-intl/server";

import { AccountMenu } from "@/components/account-menu";
import { Link } from "@/components/link";
import { NavLink } from "@/components/nav-link";
import { SkipLink } from "@/components/skip-link";
import { SuspendedNotice } from "@/components/suspended-notice";
import { getBrand, getMe } from "@/lib/brand";

export default async function BrandLayout({ children, params }: LayoutProps<"/[locale]/app/[brand]">) {
  const { brand: slug } = await params;
  const [brand, me, t] = await Promise.all([getBrand(slug), getMe(), getTranslations()]);

  return (
    <div className="flex flex-1 flex-col">
      <SkipLink />
      <header className="border-b">
        <div className="mx-auto flex w-full max-w-6xl flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3">
          <div className="flex items-baseline gap-3">
            <Link href={`/${slug}`} className="font-semibold">
              {brand.name}
            </Link>
            {me.memberships.length > 1 && (
              <Link href="/" className="text-sm text-muted-foreground underline-offset-4 hover:underline">
                {t("Nav.switchBrand")}
              </Link>
            )}
          </div>
          <AccountMenu />
        </div>
        <nav aria-label={t("Nav.label")} className="mx-auto flex w-full max-w-6xl gap-1 overflow-x-auto px-3 pb-2">
          <NavLink href={`/${slug}`} segment={null}>
            {t("Nav.locations")}
          </NavLink>
          {brand.role === "admin" && (
            <>
              <NavLink href={`/${slug}/menu`} segment="menu">
                {t("Nav.menu")}
              </NavLink>
              <NavLink href={`/${slug}/members`} segment="members">
                {t("Nav.members")}
              </NavLink>
              <NavLink href={`/${slug}/plan`} segment="plan">
                {t("Nav.plan")}
              </NavLink>
              <NavLink href={`/${slug}/activity`} segment="activity">
                {t("Nav.activity")}
              </NavLink>
              <NavLink href={`/${slug}/guest-data`} segment="guest-data">
                {t("Nav.guestData")}
              </NavLink>
              <NavLink href={`/${slug}/export`} segment="export">
                {t("Nav.export")}
              </NavLink>
            </>
          )}
          {brand.locations.length > 0 && <span aria-hidden className="my-1.5 border-l" />}
          {brand.locations.map((l) => (
            <NavLink key={l.slug} href={`/${slug}/${l.slug}`} segment={l.slug}>
              {l.name}
            </NavLink>
          ))}
        </nav>
      </header>
      {brand.suspended && <SuspendedNotice />}
      <main id="main" tabIndex={-1} className="mx-auto w-full max-w-6xl flex-1 px-4 py-8 outline-none">
        {children}
      </main>
    </div>
  );
}
