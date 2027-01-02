"use client";

import { cn } from "cn";
import { useFormatter, useTranslations } from "next-intl";
import { createContext, type ReactNode, use } from "react";

import { Badge } from "@/components/ui/badge";
import { buttonVariants } from "@/components/ui/button";
import { headerColors, urgency } from "@/lib/kitchen";
import { twd } from "@/lib/money";

import { type Dish, type Line, prices, type Ticket } from "./timeline";

// 示範畫面共用的零件。外觀和門市裝置的畫面（app/pos）相同，但只是圖，不能操作。

export const Pressed = createContext<string | undefined>(undefined);

// 手指會按的地方。id 對應劇本裡的 tap。
export function Tap({ id, className, children }: { id?: string; className?: string; children?: ReactNode }) {
  const pressed = use(Pressed);
  return (
    <span
      data-tap={id}
      className={cn("transition-[scale,opacity] duration-150", className, id && pressed === id && "scale-94 opacity-75")}
    >
      {children}
    </span>
  );
}

export function DemoButton({
  id,
  variant,
  size,
  className,
  children,
}: {
  id?: string;
  variant?: "default" | "outline" | "ghost";
  size?: "sm" | "lg";
  className?: string;
  children: ReactNode;
}) {
  return (
    <Tap
      id={id}
      // 觸控裝置上的按鈕會變大，示範的畫面是等比縮放的，不能跟著變。
      className={cn(
        buttonVariants({ variant, size }),
        size === "sm" ? "h-7 px-2.5 text-xs" : size === "lg" ? "h-11 px-2.5 text-lg font-semibold" : "h-9 px-2.5 text-base",
        className,
      )}
    >
      {children}
    </Tap>
  );
}

const tabs = [
  "Pos.floor",
  "Pos.orders",
  "Pos.kitchen",
  "Pos.bills",
  "LocationNav.reservations",
  "LocationNav.menu",
] as const;

// 門市裝置最上面的門市名稱與導覽。
export function TerminalHeader({ active }: { active: "Pos.floor" | "Pos.orders" | "Pos.kitchen" | undefined }) {
  const t = useTranslations();
  return (
    <div className="flex flex-wrap items-center gap-x-4 gap-y-1 border-b px-2 py-1.5 whitespace-nowrap">
      <div className="flex min-w-0 items-baseline gap-2">
        <p className="truncate text-base font-semibold">{t("Site.demo.place")}</p>
        <p className="text-sm text-muted-foreground">{t("Site.demo.staff")}</p>
      </div>
      <DemoButton variant="outline" className="ml-auto @xl:order-last">
        {t("Pos.switch")}
      </DemoButton>
      <div className="-mx-1 flex gap-1">
        {tabs.map((tab) => (
          <Tap
            key={tab}
            id={tab === "Pos.floor" ? "floor" : tab === "Pos.orders" ? "orders" : undefined}
            className={cn(
              "rounded-md px-3 py-1.5 text-base",
              tab === active ? "bg-primary font-semibold text-primary-foreground" : "text-muted-foreground",
            )}
          >
            {t(tab)}
          </Tap>
        ))}
      </div>
    </div>
  );
}

// 廚房的一張訂單，和 KitchenTicket 長得一樣。
export function KitchenCard({
  ticket,
  waited,
  className,
  justServed,
}: {
  ticket: Ticket;
  waited: number; // 等了幾分鐘
  className?: string;
  justServed?: Dish;
}) {
  const t = useTranslations();
  return (
    <div className={cn("overflow-hidden rounded-xl border-2 bg-background", className)}>
      <div className={cn("flex items-center gap-2 py-1 pr-1 pl-3 whitespace-nowrap", headerColors[urgency(waited)])}>
        <div className="mr-auto">
          <p className="text-2xl leading-tight font-bold">{ticket.table}</p>
          <p className="text-sm leading-tight font-medium tabular-nums">#{ticket.number}</p>
        </div>
        <span className="text-lg font-bold tabular-nums">
          {waited === 0 ? t("Kitchen.justNow") : t("Kitchen.waited", { minutes: waited })}
        </span>
        <DemoButton className="h-12 w-14 px-1 text-center text-base leading-tight whitespace-normal">
          {t("Kitchen.serveAll")}
        </DemoButton>
      </div>
      <div className="divide-y">
        {ticket.lines
          // 上完的會離開；剛上完的多留一格，才看得出是哪一道。
          .filter((line) => line.served < line.quantity || line.dish === justServed)
          .map((line) => {
            const left = line.quantity - line.served;
            return (
              <div
                key={line.dish}
                className={cn("flex items-center gap-3 px-3 py-2.5", line.dish === justServed && "demo-served")}
              >
                <span className="w-5 text-2xl font-bold tabular-nums">{left}</span>
                <span className={cn("text-base font-semibold", left === 0 && "text-muted-foreground line-through")}>
                  {t(`Site.demo.items.${line.dish}`)}
                  {line.mild && (
                    <span className="block text-sm text-red-700 dark:text-red-400">{t("Site.demo.mild")}</span>
                  )}
                </span>
                {left > 1 && <span className="ml-auto text-sm font-medium">{t("Orders.serveOne")}</span>}
              </div>
            );
          })}
      </div>
    </div>
  );
}

// 一張訂單，和 OrderCard 長得一樣。來客頁是同一桌的訂單，標題是單號，也不寫等了多久。
export function TicketCard({
  ticket,
  className,
  tappable,
  justServed,
  waited,
}: {
  ticket: Ticket;
  className?: string;
  tappable?: boolean;
  justServed?: Dish;
  waited?: number;
}) {
  const t = useTranslations();
  const number = `#${ticket.number}`;
  return (
    <div className={cn("overflow-hidden rounded-xl border-2 bg-background", className)}>
      <div className={cn("flex items-center gap-2 px-3 py-1 whitespace-nowrap", headerColors[urgency(waited ?? 0)])}>
        <div className="mr-auto">
          <p className="text-2xl leading-tight font-bold">{waited === undefined ? number : ticket.table}</p>
          <p className="text-sm leading-tight font-medium">
            {waited !== undefined && `${number} · `}
            {ticket.at} · {t("Orders.byGuest")}
          </p>
        </div>
        {waited !== undefined && (
          <span className="text-lg font-bold tabular-nums">
            {waited === 0 ? t("Kitchen.justNow") : t("Kitchen.waited", { minutes: waited })}
          </span>
        )}
      </div>
      <div className="divide-y">
        {ticket.lines.map((line) => (
          <TicketLine
            key={line.dish}
            line={line}
            priced={waited === undefined}
            tappable={tappable}
            justServed={line.dish === justServed}
          />
        ))}
      </div>
    </div>
  );
}

function TicketLine({
  line,
  priced,
  tappable,
  justServed,
}: {
  line: Line;
  priced: boolean;
  tappable?: boolean;
  justServed: boolean;
}) {
  const t = useTranslations();
  const money = useMoney();
  const left = line.quantity - line.served;
  return (
    <div className={cn("flex items-center gap-2 py-1 pr-1 pl-3 whitespace-nowrap", justServed && "demo-served")}>
      <span className={cn("w-5 text-2xl font-bold tabular-nums", left === 0 && "text-muted-foreground")}>{line.quantity}</span>
      <span className={cn("mr-auto text-base leading-tight font-semibold", left === 0 && "text-muted-foreground")}>
        {t(`Site.demo.items.${line.dish}`)}
        {line.mild && (
          <span className={cn("block text-sm", left > 0 && "text-red-700 dark:text-red-400")}>{t("Site.demo.mild")}</span>
        )}
      </span>
      {line.served > 0 && (
        <Badge variant={left === 0 ? "secondary" : "default"}>
          {t("Orders.served", { served: line.served, ordered: line.quantity })}
        </Badge>
      )}
      {priced && <span className="text-base tabular-nums">{money(line.quantity * prices[line.dish])}</span>}
      {left > 1 && <DemoButton variant="outline">{t("Orders.serveOne")}</DemoButton>}
      {left > 0 && (
        <DemoButton id={tappable ? `serve-${line.dish}` : undefined} className="w-14 font-semibold">
          {t("Orders.serve")}
        </DemoButton>
      )}
    </div>
  );
}

export function useMoney() {
  const format = useFormatter();
  return (value: number) => format.number(value, twd);
}

export function PaidBadge() {
  const t = useTranslations("Floor");
  return <Badge variant="secondary">{t("paid")}</Badge>;
}
