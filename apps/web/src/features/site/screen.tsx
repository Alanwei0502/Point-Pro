"use client";

import { cn } from "cn";
import { useFormatter, useTranslations } from "next-intl";
import { createContext, type ReactNode, use } from "react";

import { Badge } from "@/components/ui/badge";
import { buttonVariants } from "@/components/ui/button";
import { OrderItemText } from "@/features/orders/order-item-text";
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
      // 觸控裝置上的按鈕會變高，示範的畫面是等比縮放的，不能跟著變。
      className={cn(
        buttonVariants({ variant, size }),
        size === "sm" ? "text-xs pointer-coarse:h-7" : size === "lg" ? "pointer-coarse:h-9" : "pointer-coarse:h-8",
        className,
      )}
    >
      {children}
    </Tap>
  );
}

const tabs = ["Pos.floor", "Pos.orders", "Pos.bills", "LocationNav.reservations", "LocationNav.menu"] as const;

// 門市裝置最上面的門市名稱與導覽。
export function TerminalHeader({ active }: { active: "Pos.floor" | "Pos.orders" | undefined }) {
  const t = useTranslations();
  return (
    <div className="border-b">
      <div className="flex items-center justify-between gap-2 px-4 pt-3 pb-2">
        <div className="flex min-w-0 items-baseline gap-3 whitespace-nowrap">
          <p className="truncate text-base font-semibold">{t("Site.demo.place")}</p>
          <p className="text-sm text-muted-foreground">
            {t("Site.demo.staff")}（{t("Role.staff")}）
          </p>
        </div>
        <DemoButton variant="outline">{t("Pos.switch")}</DemoButton>
      </div>
      <div className="flex gap-1 px-3 pb-2">
        {tabs.map((tab) => (
          <Tap
            key={tab}
            id={tab === "Pos.floor" ? "floor" : tab === "Pos.orders" ? "orders" : undefined}
            className={cn(
              "rounded-md px-3 py-1.5 text-sm whitespace-nowrap",
              tab === active ? "bg-muted font-medium" : "text-muted-foreground",
            )}
          >
            {t(tab)}
          </Tap>
        ))}
      </div>
    </div>
  );
}

// 一張訂單，和 OrderCard 長得一樣。
export function TicketCard({
  ticket,
  className,
  tappable,
  justServed,
}: {
  ticket: Ticket;
  className?: string;
  tappable?: boolean;
  justServed?: Dish;
}) {
  const t = useTranslations("Orders");
  return (
    <div className={cn("rounded-lg border bg-background", className)}>
      <div className="flex items-baseline gap-3 border-b px-3 py-2.5 whitespace-nowrap">
        <span className="text-lg font-semibold">#{ticket.number}</span>
        <span className="text-base font-medium">{ticket.table}</span>
        <span className="ml-auto text-sm text-muted-foreground">
          {ticket.at} · {t("byGuest")}
        </span>
      </div>
      <div className="divide-y">
        {ticket.lines.map((line) => (
          <TicketLine key={line.dish} line={line} tappable={tappable} justServed={line.dish === justServed} />
        ))}
      </div>
    </div>
  );
}

function TicketLine({ line, tappable, justServed }: { line: Line; tappable?: boolean; justServed: boolean }) {
  const t = useTranslations();
  const left = line.quantity - line.served;
  return (
    <div className={cn("flex flex-wrap items-center gap-2 px-3 py-2 text-base", justServed && "demo-served")}>
      <OrderItemText
        item={{
          id: line.dish,
          name: t(`Site.demo.items.${line.dish}`),
          options: [],
          note: line.mild ? t("Site.demo.mild") : "",
          unitPrice: prices[line.dish],
          quantity: line.quantity,
          servedQuantity: line.served,
          cancelledQuantity: 0,
          version: 0,
        }}
      />
      <span className="flex w-full justify-end gap-1">
        {line.served > 0 && (
          <DemoButton variant="ghost" size="sm">
            {t("Orders.undo")}
          </DemoButton>
        )}
        {left > 1 && (
          <DemoButton variant="outline" size="sm">
            {t("Orders.serveOne")}
          </DemoButton>
        )}
        {left > 0 && (
          <DemoButton id={tappable ? `serve-${line.dish}` : undefined} size="sm">
            {t("Orders.serve")}
          </DemoButton>
        )}
      </span>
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
