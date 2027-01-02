"use client";

import { cn } from "cn";
import { useTranslations } from "next-intl";
import { Fragment, type ReactNode, use, useLayoutEffect, useRef, useState } from "react";

import { columnStarts } from "@/lib/ticket-columns";

import { ColumnHeight } from "./column-height";

const CONTINUED_HEIGHT = 44;
const BORDERS = 4;
const GAP_BELOW = 8;
const ROUNDING = 6;

export type CardRow = { id: string; content: ReactNode; className?: string; setName?: ReactNode };

type Props = {
  label?: string;
  title: string;
  header: ReactNode;
  headerColor: string;
  borderColor?: string;
  rows: CardRow[];
  footer?: ReactNode;
};

export function TicketCard({ label, title, header, headerColor, borderColor, rows, footer }: Props) {
  const t = useTranslations("Kitchen");
  const columnHeight = use(ColumnHeight);
  const card = useRef<HTMLElement>(null);
  const [starts, setStarts] = useState<number[]>([]);
  const shape = rows.map((r) => (r.setName ? `${r.id}+` : r.id)).join() + Boolean(footer);

  useLayoutEffect(() => {
    const el = card.current!;
    const measured = [...el.querySelectorAll<HTMLElement>("[data-measure]")];
    const measure = () => {
      const [top, ...parts] = measured.map((m) => ({ height: m.offsetHeight, inSet: m.dataset.measure === "in-set" }));
      const available = (columnHeight ?? Infinity) - BORDERS - GAP_BELOW - ROUNDING;
      const next = columnStarts(parts, { first: available - top.height, rest: available - CONTINUED_HEIGHT });
      setStarts((was) => (was.join() === next.join() ? was : next));
    };
    measure();
    const resize = new ResizeObserver(measure);
    measured.forEach((m) => resize.observe(m));
    return () => resize.disconnect();
  }, [columnHeight, shape]);

  const split = starts.length > 0;
  const continued = (at: number) =>
    starts.includes(at) && (
      <li aria-hidden className="break-before-column" data-continued>
        <p style={{ height: CONTINUED_HEIGHT }} className={cn("flex items-center gap-2 px-3 text-xl font-bold", headerColor)}>
          <span className="min-w-0 truncate">{title}</span>
          <span className="shrink-0 tabular-nums">{t("continued", { part: starts.indexOf(at) + 2, total: starts.length + 1 })}</span>
        </p>
        {rows[at]?.setName}
      </li>
    );

  return (
    <article
      ref={card}
      aria-label={label}
      className={cn(
        "@container overflow-clip rounded-xl border-2 box-decoration-clone bg-background",
        split && "break-before-column",
        borderColor,
      )}
    >
      <header data-measure="" className={cn("flex items-center gap-2 py-1 pr-1 pl-3", headerColor)}>
        {header}
      </header>
      <ul className="divide-y">
        {rows.map((row, i) => (
          <Fragment key={row.id}>
            {continued(i)}
            <li id={row.id} data-measure={row.setName ? "in-set" : ""} className={row.className}>
              {row.content}
            </li>
          </Fragment>
        ))}
        {footer && continued(rows.length)}
      </ul>
      {footer && (
        <footer data-measure="" className="flex flex-wrap items-center justify-end gap-1 border-t-2 p-1">
          {footer}
        </footer>
      )}
    </article>
  );
}
