import { cn } from "cn";
import { useFormatter, useTranslations } from "next-intl";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { clockFormat } from "@/lib/date";
import { type Ticket, type TicketLine, type Urgency, urgency, waitedMinutes } from "@/lib/kitchen";

const waitColors: Record<Urgency, string> = {
  normal: "bg-muted text-foreground",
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
  timeZone,
  now,
  busy,
  onServe,
}: {
  ticket: Ticket;
  timeZone: string;
  now: number;
  busy: string[]; // 已經按下、還在等伺服器回應的品項
  onServe: (where: string, lines: TicketLine[], count?: number) => void;
}) {
  const t = useTranslations("Kitchen");
  const orders = useTranslations("Orders");
  const format = useFormatter();

  const where = ticket.customerName ? orders("takeout", { name: ticket.customerName }) : ticket.tables.join("、");
  const minutes = waitedMinutes(ticket.since, now);
  const level = urgency(minutes);
  const clock = (at: string) => format.dateTime(new Date(at), { ...clockFormat, timeZone });
  const waiting = ticket.lines.some((l) => busy.includes(l.id));

  return (
    <article aria-label={`#${ticket.number} ${where}`} className={cn("rounded-xl border-2 bg-background", borderColors[level])}>
      <header className="flex items-center gap-3 border-b px-4 py-2">
        <div className="min-w-0">
          <h2 className="truncate text-2xl font-bold">{where}</h2>
          <p className="text-sm text-muted-foreground tabular-nums">
            #{ticket.number} · {clock(ticket.createdAt)}
          </p>
          {ticket.online && <p className="text-lg font-semibold tabular-nums">{t("pickup", { time: clock(ticket.online.pickupAt) })}</p>}
        </div>
        <p className={cn("ml-auto shrink-0 rounded-lg px-3 py-1.5 text-xl font-bold tabular-nums", waitColors[level])}>
          {minutes === 0 ? t("justNow") : t("waited", { minutes })}
        </p>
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
                className="flex min-h-16 min-w-0 flex-1 items-center gap-3 px-4 py-2 text-left outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:ring-inset active:bg-muted disabled:hover:bg-transparent"
              >
                <span className="w-9 shrink-0 text-3xl font-bold tabular-nums">{line.remaining}</span>
                <span className="min-w-0">
                  <span className={cn("block text-xl font-semibold", line.remaining === 0 && "text-muted-foreground line-through")}>
                    {line.name}
                  </span>
                  {line.set && <span className="block text-sm text-muted-foreground">{line.set}</span>}
                  {details && (
                    <span id={`${line.id}-details`} className="block text-lg font-medium text-red-700 dark:text-red-400">
                      {details}
                    </span>
                  )}
                  {line.cancelledQuantity > 0 && (
                    <Badge variant="destructive" className="h-7 text-sm">
                      {orders("cancelled", { count: line.cancelledQuantity })}
                    </Badge>
                  )}
                </span>
              </button>
              {line.remaining > 1 && (
                <button
                  type="button"
                  disabled={waiting}
                  aria-label={orders("serveOneOf", { name: line.name })}
                  onClick={() => onServe(where, [line], 1)}
                  className="shrink-0 border-l px-4 font-medium outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:ring-inset active:bg-muted"
                >
                  {orders("serveOne")}
                </button>
              )}
            </li>
          );
        })}
      </ul>
      <footer className="border-t p-2">
        <Button
          size="lg"
          disabled={waiting}
          className="h-12 w-full text-lg"
          aria-label={t("serveAllOf", { where })}
          onClick={() => onServe(where, ticket.lines)}
        >
          {t("serveAll")}
        </Button>
      </footer>
    </article>
  );
}
