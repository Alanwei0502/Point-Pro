import { cn } from "cn";
import { useFormatter, useTranslations } from "next-intl";
import { Fragment } from "react";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { clockFormat } from "@/lib/date";
import { opensSet, type Ticket, type TicketLine, type Urgency, urgency, waitedMinutes } from "@/lib/kitchen";

// 等太久時整條標題變色，遠遠看也知道先做哪一張。
export const headerColors: Record<Urgency, string> = {
  normal: "bg-muted",
  late: "bg-amber-400 text-black",
  overdue: "bg-red-600 text-white",
};
const noteStyle = "text-xl/6 font-semibold text-red-700 dark:text-red-400";
// 左邊的線標出套餐有哪幾道，後面接著單點的才分得出來。
const setStyle = "border-l-4 border-l-muted-foreground";
const borderColors: Record<Urgency, string> = {
  normal: "",
  late: "border-amber-400",
  overdue: "border-red-600",
};
const freshColors = { header: "bg-blue-700 text-white", border: "border-blue-700" };

// 廚房的一張訂單。按一整行就是上菜，戴手套也按得到。
export function KitchenTicket({
  ticket,
  timeZone,
  now,
  fresh,
  busy,
  onServe,
}: {
  ticket: Ticket;
  timeZone: string;
  now: number;
  fresh: boolean; // 新來的，還沒有人看。標示只換顏色與文字：碰一下就消失，版面移動會害人按到別張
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
  const colors = fresh && level === "normal" ? freshColors : { header: headerColors[level], border: borderColors[level] };
  const waiting = ticket.lines.some((l) => busy.includes(l.id));

  return (
    <article
      aria-label={`#${ticket.number} ${where}`}
      className={cn("overflow-hidden rounded-xl border-2 bg-background", colors.border)}
    >
      <header className={cn("flex items-center gap-2 py-1 pr-1 pl-3", colors.header)}>
        <div className="min-w-0 flex-1">
          <h2 className="truncate text-[1.75rem]/8 font-bold">{ticket.customerName ?? where}</h2>
          <p className="truncate text-base/5 font-medium tabular-nums">
            #{ticket.number}
            {ticket.customerName && ` · ${ticket.online ? t("pickup", { time: clock(ticket.online.pickupAt) }) : t("takeout")}`}
            {fresh && ` · ${t("fresh")}`}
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
        {ticket.lines.map((line, i) => {
          const details = [...line.options.map((o) => o.name), !line.set && line.note].filter(Boolean).join("、");
          const opener = line.set && ticket.lines.findLast((l, j) => j <= i && opensSet(l, ticket.lines[j - 1]));
          const describedBy = [opener && `${opener.id}-set`, details && `${line.id}-details`].filter(Boolean).join(" ");
          return (
            <Fragment key={line.id}>
              {opener === line && (
                <li id={`${line.id}-set`} className={cn("bg-muted px-3 py-1 text-pretty", setStyle)}>
                  <span className="mr-2 text-lg/6 font-medium">{line.set}</span>
                  {line.note && <span className={cn("inline-block", noteStyle)}>{line.note}</span>}
                </li>
              )}
              <li className={cn("flex items-stretch transition-opacity", line.set && setStyle, busy.includes(line.id) && "opacity-40")}>
                <button
                  type="button"
                  disabled={line.remaining === 0 || waiting}
                  aria-label={orders("serveOf", { name: line.name })}
                  aria-describedby={describedBy || undefined}
                  onClick={() => onServe(where, [line])}
                  className="flex min-h-14 min-w-0 flex-1 items-center gap-2 py-1.5 pr-2 pl-3 text-left outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:ring-inset active:bg-muted disabled:hover:bg-transparent"
                >
                  {/* 全部取消的不寫 0 份，只留劃掉的名稱與「取消」。 */}
                  <span className="w-9 shrink-0 text-3xl font-bold tabular-nums">{line.remaining > 0 && line.remaining}</span>
                  <span className="min-w-0 text-pretty">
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
                </button>
                {line.remaining > 1 && (
                  <button
                    type="button"
                    disabled={waiting}
                    aria-label={orders("serveOneOf", { name: line.name })}
                    onClick={() => onServe(where, [line], 1)}
                    className="shrink-0 border-l px-2 text-lg font-medium outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:ring-inset active:bg-muted"
                  >
                    {orders("serveOne")}
                  </button>
                )}
              </li>
            </Fragment>
          );
        })}
      </ul>
    </article>
  );
}
