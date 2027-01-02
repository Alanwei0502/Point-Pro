import { getTranslations } from "next-intl/server";
import { redirect } from "next/navigation";

import { LocaleSwitcher } from "@/components/locale-switcher";
import { ThemeToggle } from "@/components/theme-toggle";
import { OfflineKeeper } from "@/features/offline/keeper";
import { titled } from "@/lib/page-title";
import { getDevice, getOperator, getRecentOperators } from "@/lib/pos";

import { PinForm } from "./pin-form";

export const generateMetadata = titled("Pos.title");

// 門市裝置的入口。不需要帳號登入：先由店長綁定裝置，成員再用員工編號與 PIN 操作。
export default async function PosPage() {
  const [device, operator, operators, t] = await Promise.all([
    getDevice(),
    getOperator(),
    getRecentOperators(),
    getTranslations("Pos"),
  ]);
  if (device && operator) {
    redirect("/pos/floor");
  }

  return (
    <main className="mx-auto flex w-full max-w-md flex-1 flex-col gap-3 px-4 py-4">
      <OfflineKeeper register={device?.offlineRegister ?? false} />
      <div className="flex gap-2 self-end">
        <LocaleSwitcher />
        <ThemeToggle />
      </div>
      {!device ? (
        <div className="flex flex-col gap-2">
          <h1 className="text-2xl font-semibold tracking-tight">{t("unboundTitle")}</h1>
          <p className="text-lg text-muted-foreground">{t("unboundHint")}</p>
        </div>
      ) : (
        <>
          <header>
            <p className="text-lg text-muted-foreground">{device.brand.name}</p>
            <h1 className="text-4xl font-bold tracking-tight">{device.location.name}</h1>
          </header>
          <PinForm operators={operators} />
        </>
      )}
    </main>
  );
}
