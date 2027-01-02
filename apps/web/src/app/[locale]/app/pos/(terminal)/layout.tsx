import { getTranslations } from "next-intl/server";
import { Suspense } from "react";

import { ActionForm, SubmitButton } from "@/components/forms/action-form";
import { LiveUpdates } from "@/components/live-updates";
import { NavLink } from "@/components/nav-link";
import { RefreshEvery } from "@/components/refresh-every";
import { SkipLink } from "@/components/skip-link";
import { SuspendedNotice } from "@/components/suspended-notice";
import { ThemeToggle } from "@/components/theme-toggle";
import { ChangeNotice } from "@/features/checkout/change-notice";
import { KitchenNotice } from "@/features/kitchen/kitchen-notice";
import { OfflineKeeper } from "@/features/offline/keeper";
import { PauseNotice } from "@/features/pause/pause-notice";
import { UnconfirmedNotice } from "@/features/offline/unconfirmed-notice";
import { PrinterNotice } from "@/features/printers/printer-notice";
import { getTerminal } from "@/lib/pos";

import { endOperator } from "../actions";
import { CallCount } from "./call-count";
import { IdleLock } from "./idle-lock";

export default async function TerminalLayout({ children }: LayoutProps<"/[locale]/app/pos">) {
  const [{ brand, location, suspended, orderingPause, printers, kitchenScreens, offlineRegister, unconfirmed, operator }, t] = await Promise.all([getTerminal(), getTranslations()]);

  return (
    // 平板橫拿以上時，頁首固定在上方；--sticky-top 讓頁面裡其他固定的列接在它下面。
    // 有 data-fill 的頁面（例如廚房、現場）剛好一個畫面高，由頁面自己決定怎麼捲動；手機放不下，照常往下捲。
    <div className="flex flex-1 flex-col [--page-x:0.5rem] lg:[--sticky-top:3.5rem] md:has-fill-md:h-dvh md:has-fill-md:flex-none lg:has-fill:h-dvh lg:has-fill:flex-none">
      <SkipLink />
      <IdleLock />
      <OfflineKeeper register={offlineRegister} />
      <header className="z-20 border-b bg-background lg:sticky lg:top-0">
        <div className="flex flex-wrap items-center gap-x-3 px-2 lg:h-14 lg:flex-nowrap">
          <div className="flex min-w-0 items-baseline gap-x-2 py-1">
            <p className="truncate text-lg font-semibold">{location.name}</p>
            <p className="truncate text-base text-muted-foreground">{operator.displayName}</p>
          </div>
          <nav
            aria-label={t("Nav.label")}
            className="order-last flex w-full gap-1 overflow-x-auto pb-1 lg:order-none lg:w-auto lg:pb-0"
          >
            <NavLink href="/pos/floor" segment="floor">
              {t("Pos.floor")}
              <Suspense>
                <CallCount />
              </Suspense>
            </NavLink>
            <NavLink href="/pos/orders" segment="orders">
              {t("Pos.orders")}
            </NavLink>
            <NavLink href="/pos/kitchen" segment="kitchen">
              {t("Pos.kitchen")}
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
          <div className="ml-auto flex shrink-0 items-center gap-2 py-1">
            <ThemeToggle />
            <ActionForm action={endOperator}>
              <SubmitButton variant="outline">{t("Pos.switch")}</SubmitButton>
            </ActionForm>
          </div>
        </div>
      </header>
      <LiveUpdates url="/pos/live" className="w-full px-2 pt-2">
        {offlineRegister && (
          // 不用 next/link：斷網時要由 service worker 打開存好的畫面。
          // eslint-disable-next-line @next/next/no-html-link-for-pages
          <a href="/pos/offline" className="font-medium underline">
            {t("Offline.start")}
          </a>
        )}
      </LiveUpdates>
      {suspended && <SuspendedNotice />}
      {orderingPause && <PauseNotice brand={brand.slug} location={location.slug} pause={orderingPause} />}
      {/* 出單機與廚房的平板沒有連線時不會有任何通知，只能定時看。 */}
      {(printers.length > 0 || kitchenScreens.length > 0) && <RefreshEvery seconds={60} />}
      <UnconfirmedNotice count={unconfirmed} />
      <PrinterNotice printers={printers} />
      <KitchenNotice brand={brand.slug} location={location.slug} screens={kitchenScreens} />
      <ChangeNotice>
        <main id="main" tabIndex={-1} className="w-full flex-1 p-2 outline-none has-fill:flex has-fill:min-h-0 has-fill:flex-col">
          {children}
        </main>
      </ChangeNotice>
    </div>
  );
}
