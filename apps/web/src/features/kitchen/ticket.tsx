import { Button as ButtonPrimitive } from "@base-ui/react/button";
import { cn } from "cn";
import { useFormatter, useTranslations } from "next-intl";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { clockFormat } from "@/lib/date";
import { headerColors, opensSet, type Ticket, type TicketLine, type Urgency, urgency, waitedMinutes } from "@/lib/kitchen";

import { type CardRow, TicketCard } from "./ticket-card";

const noteStyle = "text-xl/6 font-semibold text-red-700 dark:text-red-400";
// 左邊的線標出套餐有哪幾道，後面接著單點的才分得出來。
const setStyle = "border-l-4 border-l-muted-foreground";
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

  const rows = ticket.lines.flatMap((line, i): CardRow[] => {
    const details = [...line.options.map((o) => o.name), !line.set && line.note].filter(Boolean).join("、");
    const opener = line.set && ticket.lines.findLast((l, j) => j <= i && opensSet(l, ticket.lines[j - 1]));
    const describedBy = [opener && `${opener.id}-set`, details && `${line.id}-details`].filter(Boolean).join(" ");
    const setName = line.set && (
      <p className={cn("bg-muted px-3 py-1 text-pretty wrap-anywhere", setStyle)}>
        <span className="mr-2 text-lg/6 font-medium">{line.set}</span>
        {line.note && <span className={cn("inline-block", noteStyle)}>{line.note}</span>}
      </p>
    );
    const dish = {
      id: line.id,
      className: cn("flex items-stretch transition-opacity", line.set && setStyle, busy.includes(line.id) && "opacity-40"),
      setName,
      content: (
        <>
          <ButtonPrimitive
            nativeButton={false}
            render={<div />}
            disabled={line.remaining === 0 || waiting}
            aria-label={orders("serveOf", { name: line.name })}
            aria-describedby={describedBy || undefined}
            onClick={() => onServe(where, [line])}
            className={cn(
              "flex min-h-14 min-w-0 flex-1 cursor-default items-center gap-2 py-1.5 pr-2 pl-3 text-left outline-none select-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:ring-inset active:bg-muted data-disabled:hover:bg-transparent",
              line.remaining > 1 && "border-r",
            )}
          >
            {/* 全部取消的不寫 0 份，只留劃掉的名稱與「取消」。 */}
            <span className="w-9 shrink-0 text-3xl font-bold tabular-nums">{line.remaining > 0 && line.remaining}</span>
            <span className="min-w-0 text-pretty wrap-anywhere">
              <span className={cn("text-2xl/7 font-semibold", line.remaining === 0 && "text-muted-foreground line-through")}>
                {line.name}
              </span>
              {line.cancelledQuantity > 0 && (
                <Badge className="ml-2 h-7 bg-red-600 align-text-bottom text-base font-semibold text-white">
                  {orders("cancelled", { count: line.cancelledQuantity })}
                </Badge>
              )}
              {details && (
                <span id={`${line.id}-details`} className={cn("block", noteStyle)}>
                  {details}
                </span>
              )}
            </span>
          </ButtonPrimitive>
          {line.remaining > 1 && (
            <button
              type="button"
              disabled={waiting}
              aria-label={orders("serveOneOf", { name: line.name })}
              onClick={() => onServe(where, [line], 1)}
              className="max-h-40 shrink-0 px-2 text-lg font-medium outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:ring-inset active:bg-muted"
            >
              {orders("serveOne")}
            </button>
          )}
        </>
      ),
    };
    return opener === line ? [{ id: `${line.id}-set`, content: setName }, dish] : [dish];
  });

  return (
    <TicketCard
      label={`#${ticket.number} ${where}`}
      title={ticket.customerName ?? where}
      headerColor={headerColors[level]}
      borderColor={borderColors[level]}
      rows={rows}
      header={
        <>
          <div className="min-w-0 flex-1">
            <h2 className="truncate text-[1.75rem]/8 font-bold">{ticket.customerName ?? where}</h2>
            <p className="truncate text-base/5 font-medium tabular-nums">
              #{ticket.number}
              {ticket.customerName && ` · ${ticket.online ? t("pickup", { time: clock(ticket.online.pickupAt) }) : t("takeout")}`}
            </p>
          </div>
          <p className="shrink-0 text-2xl font-bold tabular-nums">{minutes === 0 ? t("justNow") : t("waited", { minutes })}</p>
          <Button
            disabled={waiting}
            className="h-14 w-16 px-2 text-lg/5 font-semibold whitespace-normal"
            aria-label={t("serveAllOf", { where })}
            onClick={() => onServe(where, ticket.lines)}
          >
            {t("serveAll")}
          </Button>
        </>
      }
    />
  );
}
