import { getTranslations } from "next-intl/server";

import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { LiveUpdates } from "@/components/live-updates";
import { LocaleSwitcher } from "@/components/locale-switcher";
import { NavLink } from "@/components/nav-link";
import { SkipLink } from "@/components/skip-link";
import { SuspendedNotice } from "@/components/suspended-notice";
import { ThemeToggle } from "@/components/theme-toggle";
import { getTerminal } from "@/lib/pos";

import { endOperator } from "../actions";

export default async function TerminalLayout({ children }: LayoutProps<"/[locale]/app/pos">) {
  const [{ brand, location, suspended, operator }, t] = await Promise.all([getTerminal(), getTranslations()]);

  return (
    <div className="flex flex-1 flex-col">
      <SkipLink />
      <header className="border-b">
        <div className="mx-auto flex w-full max-w-6xl flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3">
          <div className="flex flex-wrap items-baseline gap-x-3">
            <p className="font-semibold">
              {brand.name} {location.name}
            </p>
            <p className="text-sm text-muted-foreground">
              {operator.displayName}（{t(`Role.${operator.role}`)}）
            </p>
          </div>
          <div className="flex items-center gap-2">
            <LocaleSwitcher />
            <ThemeToggle />
            <ActionForm action={endOperator}>
              <SubmitButton variant="outline">{t("Pos.switch")}</SubmitButton>
            </ActionForm>
          </div>
        </div>
        <nav aria-label={t("Nav.label")} className="mx-auto flex w-full max-w-6xl gap-1 overflow-x-auto px-3 pb-2">
          <NavLink href="/pos/floor" segment="floor">
            {t("Pos.floor")}
          </NavLink>
          <NavLink href="/pos/orders" segment="orders">
            {t("Pos.orders")}
          </NavLink>
          <NavLink href="/pos/bills" segment="bills">
            {t("Pos.bills")}
          </NavLink>
          <NavLink href="/pos/reservations" segment="reservations">
            {t("LocationNav.reservations")}
          </NavLink>
          <NavLink href="/pos/menu" segment="menu">
            {t("LocationNav.menu")}
          </NavLink>
        </nav>
      </header>
      <LiveUpdates url="/pos/live" className="mx-auto w-full max-w-6xl px-4 pt-4" />
      {suspended && <SuspendedNotice />}
      <main id="main" tabIndex={-1} className="mx-auto w-full max-w-6xl flex-1 px-4 py-8 outline-none">
        {children}
      </main>
    </div>
  );
}
