import { cn } from "cn";
import { useTranslations } from "next-intl";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { type Ticket, type TicketLine, type Urgency, urgency, waitedMinutes } from "@/lib/kitchen";

// 等太久時整條標題變色，遠遠看也知道先做哪一張。
export const headerColors: Record<Urgency, string> = {
  normal: "bg-muted",
  late: "bg-amber-400 text-black",
  overdue: "bg-red-600 text-white",
};
const borderColors: Record<Urgency, string> = {
  normal: "",
  late: "border-amber-400",
  overdue: "border-red-600",
};

// 廚房的一張訂單。按一整行就是上菜，戴手套也按得到。
export function KitchenTicket({
  ticket,
  now,
  busy,
  onServe,
}: {
  ticket: Ticket;
  now: number;
  busy: string[]; // 已經按下、還在等伺服器回應的品項
  onServe: (where: string, lines: TicketLine[], count?: number) => void;
}) {
  const t = useTranslations("Kitchen");
  const orders = useTranslations("Orders");

  const where = ticket.customerName ? orders("takeout", { name: ticket.customerName }) : ticket.tables.join("、");
  const minutes = waitedMinutes(ticket.createdAt, now);
  const level = urgency(minutes);
  const waiting = ticket.lines.some((l) => busy.includes(l.id));

  return (
    <article
      aria-label={`#${ticket.number} ${where}`}
      className={cn("overflow-hidden rounded-xl border-2 bg-background", borderColors[level])}
    >
      <header className={cn("flex items-center gap-2 py-1 pr-1 pl-3", headerColors[level])}>
        <div className="min-w-0 flex-1">
          <h2 className="truncate text-[1.75rem]/8 font-bold">{ticket.customerName ?? where}</h2>
          <p className="truncate text-base/5 font-medium tabular-nums">
            #{ticket.number}
            {ticket.customerName && ` · ${t("takeout")}`}
          </p>
        </div>
        <p className="shrink-0 text-2xl font-bold tabular-nums">{minutes === 0 ? t("justNow") : t("waited", { minutes })}</p>
        <Button
          disabled={waiting}
          className="h-14 w-16 px-2 text-lg/5 font-semibold whitespace-normal pointer-coarse:h-14"
          aria-label={t("serveAllOf", { where })}
          onClick={() => onServe(where, ticket.lines)}
        >
          {t("serveAll")}
        </Button>
      </header>
      <ul className="divide-y">
        {ticket.lines.map((line) => {
          const details = [...line.options.map((o) => o.name), line.note].filter(Boolean).join("、");
          return (
            <li key={line.id} className={cn("flex items-stretch transition-opacity", busy.includes(line.id) && "opacity-40")}>
              <button
                type="button"
                disabled={line.remaining === 0 || waiting}
                aria-label={orders("serveOf", { name: line.name })}
                aria-describedby={details ? `${line.id}-details` : undefined}
                onClick={() => onServe(where, [line])}
                className="flex min-h-14 min-w-0 flex-1 items-center gap-2 px-3 py-1.5 text-left outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:ring-inset active:bg-muted disabled:hover:bg-transparent"
              >
                {/* 全部取消的不寫 0 份，只留劃掉的名稱與「取消」。 */}
                <span className="w-9 shrink-0 text-3xl font-bold tabular-nums">{line.remaining > 0 && line.remaining}</span>
                <span className="min-w-0">
                  <span className={cn("text-2xl/7 font-semibold", line.remaining === 0 && "text-muted-foreground line-through")}>
                    {line.name}
                  </span>
                  {line.cancelledQuantity > 0 && (
                    <Badge className="ml-2 h-7 bg-red-600 align-text-bottom text-base font-semibold text-white">
                      {orders("cancelled", { count: line.cancelledQuantity })}
                    </Badge>
                  )}
                  {line.set && <span className="block text-base/5 text-muted-foreground">{line.set}</span>}
                  {details && (
                    <span id={`${line.id}-details`} className="block text-xl/6 font-semibold text-red-700 dark:text-red-400">
                      {details}
                    </span>
                  )}
                </span>
              </button>
              {line.remaining > 1 && (
                <button
                  type="button"
                  disabled={waiting}
                  aria-label={orders("serveOneOf", { name: line.name })}
                  onClick={() => onServe(where, [line], 1)}
                  className="shrink-0 border-l px-3 text-lg font-medium outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:ring-inset active:bg-muted"
                >
                  {orders("serveOne")}
                </button>
              )}
            </li>
          );
        })}
      </ul>
    </article>
  );
}
