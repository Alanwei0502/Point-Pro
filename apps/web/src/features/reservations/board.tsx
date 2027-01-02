"use client";

import { Search } from "lucide-react";
import { useRouter } from "next/navigation";
import { useFormatter, useTranslations } from "next-intl";
import { type FormEvent, type ReactNode, useEffect, useRef, useState, useTransition } from "react";

import { FormError } from "@/components/forms/action-form";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import type { Via } from "@/lib/auth/via";
import { calendarDate, clockFormat, dateIn, dayFormat, shortDayFormat } from "@/lib/date";
import { replyOf } from "@/lib/reply";

import { searchReservations } from "./actions";
import { BoardMap } from "./board-map";
import { bookable, type Day, freeTables, periodFrom, type Reservation, seatsOf, startTime, timesOf } from "./day";
import { ReservationDetail } from "./reservation-detail";
import { ReservationForm } from "./reservation-form";
import { ReservationList, ReservationRow } from "./reservation-list";
import { TimeStrip } from "./time-strip";
import { WeekStrip } from "./week-strip";

// 呼叫 API 需要的門市與憑證。
export type Target = { via: Via; brand: string; location: string };

// 正在填寫的訂位。日期與時間就是畫面上正在看的，不另外存。
export type Draft = {
  // 修改既有的訂位。換日期之後當天的資料裡就沒有它了，所以整筆留著。
  editing?: Reservation;
  picked: string[];
  partySize: string;
};

type Panel =
  | { kind: "list" }
  | { kind: "detail"; id: string }
  | { kind: "search"; query: string; found: Reservation[] }
  | { kind: "form"; draft: Draft };

// 訂位管理：上面選日期與時間，左邊是那個時間的座位圖，右邊是清單、內容或表單。
// 看訂位和選桌子用同一組日期、時間與座位圖：正在看的就是要訂的。
export function Board({ target, day, today, href }: { target: Target; day: Day; today: string; href: string }) {
  const t = useTranslations("Reservations");
  const format = useFormatter();
  const router = useRouter();
  // 選過的時間（HH:MM）。換日期時留著，問「那隔天七點呢」不用重選。
  const [chosen, setChosen] = useState<string>();
  const [panel, setPanel] = useState<Panel>({ kind: "list" });
  const [searchError, setSearchError] = useState<string>();
  const [searching, startSearch] = useTransition();
  const [moving, startMove] = useTransition();

  // 右邊換了內容時把焦點移過去；在手機上內容在座位圖下面，也會順便捲過去。
  const heading = useRef<HTMLHeadingElement>(null);
  const focusNext = useRef(false);
  useEffect(() => {
    if (focusNext.current) {
      focusNext.current = false;
      // 選桌子要看著座位圖，不能捲走。
      heading.current?.focus({ preventScroll: panel.kind === "form" });
    }
  }, [panel]);
  const show = (next: Panel) => {
    focusNext.current = true;
    setPanel(next);
  };

  const clock = (iso: string) => format.dateTime(new Date(iso), { ...clockFormat, timeZone: day.timeZone });
  const times = timesOf(day);
  const time = times.find((x) => clock(x) === chosen) ?? startTime(day, times);

  const draft = panel.kind === "form" ? panel.draft : undefined;
  const editing = draft?.editing;
  const period = time ? periodFrom(day, time, editing) : undefined;
  const free = period ? freeTables(day, period, editing) : [];
  const canBook = time !== undefined && bookable(day, time, editing);
  // 換了時間之後，選過的桌子可能已經有人：只算還空著的，換回來時又會是選好的。
  const picked = draft && canBook ? free.filter((x) => draft.picked.includes(x.id)) : [];
  const detail = panel.kind === "detail" ? day.reservations.find((r) => r.id === panel.id) : undefined;

  const setDraft = (change: Partial<Draft>) =>
    setPanel((now) => (now.kind === "form" ? { kind: "form", draft: { ...now.draft, ...change } } : now));
  const goTo = (date: string) => startMove(() => router.push(`${href}?date=${date}`, { scroll: false }));

  function open(r: Reservation) {
    const date = dateIn(r.startsAt, day.timeZone);
    if (date !== day.date) {
      goTo(date);
    }
    setChosen(clock(r.startsAt));
    show({ kind: "detail", id: r.id });
  }

  function create(table?: string) {
    show({ kind: "form", draft: { picked: table ? [table] : [], partySize: "2" } });
  }

  function edit(r: Reservation) {
    setChosen(clock(r.startsAt));
    const tables = day.holds.filter((h) => h.reservationId === r.id).map((h) => h.tableId);
    show({ kind: "form", draft: { editing: r, picked: tables, partySize: String(r.partySize) } });
  }

  function search(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const query = String(new FormData(event.currentTarget).get("query")).trim();
    if (!query) {
      return;
    }
    startSearch(async () => {
      const reply = await replyOf(searchReservations(target.via, target.brand, target.location, query));
      setSearchError(reply.error);
      if (!reply.error && "found" in reply) {
        show({ kind: "search", query, found: reply.found });
      }
    });
  }

  const title = (children: ReactNode) => (
    <h2 ref={heading} tabIndex={-1} className="text-lg font-semibold outline-none pos:text-2xl pos:font-bold">
      {children}
    </h2>
  );
  const back = () => show({ kind: "list" });

  return (
    <div className="flex flex-col gap-5 pos:gap-2 lg:in-fill:min-h-0 lg:in-fill:flex-1">
      {/* 門市裝置上標題、日期與搜尋排成一列，位置留給座位圖。 */}
      <div className="flex flex-col gap-5 pos:flex-row pos:flex-wrap pos:items-center pos:gap-2">
        <div className="flex flex-wrap items-center justify-between gap-3 pos:contents">
          <h1 className="text-2xl font-semibold tracking-tight pos:mr-2 pos:font-bold">{t("title")}</h1>
          {/* 填寫途中不能搜尋或重新開始，否則填好的內容會不見。 */}
          {!draft && (
            <div className="flex flex-wrap gap-2 pos:order-1 pos:ml-auto">
              <form role="search" onSubmit={search} className="flex gap-2">
                <Input
                  type="search"
                  name="query"
                  maxLength={50}
                  autoComplete="off"
                  aria-label={t("searchLabel")}
                  placeholder={t("searchPlaceholder")}
                  className="w-44 pos:w-52"
                />
                <Button type="submit" variant="outline" size="icon" aria-label={t("search")} aria-busy={searching}>
                  <Search aria-hidden />
                </Button>
              </form>
              <Button onClick={() => create()} className="pos:text-xl pos:font-semibold">
                {t("add")}
              </Button>
            </div>
          )}
        </div>
        <WeekStrip day={day} today={today} href={href} onPick={goTo} />
      </div>
      <FormError code={searchError} />

      <div
        aria-busy={moving}
        className="grid items-start gap-6 transition-opacity aria-busy:opacity-60 lg:grid-cols-[minmax(0,1fr)_21rem] pos:gap-2 lg:in-fill:min-h-0 lg:in-fill:flex-1 lg:in-fill:grid-rows-[minmax(0,1fr)] lg:in-fill:items-stretch"
      >
        <section className="flex min-w-0 flex-col gap-3 pos:gap-1.5 lg:in-fill:min-h-0">
          {time && period ? (
            <>
              <TimeStrip day={day} times={times} time={time} draft={draft} clock={clock} onPick={setChosen} />
              {day.tables.length === 0 ? (
                <p className="text-muted-foreground pos:text-xl">{t("noTables")}</p>
              ) : (
                <BoardMap
                  day={day}
                  time={time}
                  period={period}
                  clock={clock}
                  selected={detail?.id}
                  choice={
                    draft && {
                      editing,
                      enabled: canBook,
                      picked: picked.map((x) => x.id),
                      onChange: (tables) => setDraft({ picked: tables }),
                    }
                  }
                  summary={t("mapSummary", {
                    time: clock(time),
                    free: free.length,
                    total: day.tables.length,
                    seats: seatsOf(free),
                  })}
                  canCreate={canBook}
                  onCreate={create}
                  onOpen={open}
                />
              )}
            </>
          ) : (
            <p className="text-muted-foreground pos:text-xl">{t("closed")}</p>
          )}
        </section>

        <section className="flex min-w-0 flex-col gap-4 rounded-lg border p-4 pos:gap-3 pos:border-2 pos:p-3 lg:in-fill:min-h-0 lg:in-fill:overflow-y-auto">
          {panel.kind === "form" ? (
            <>
              {title(t(editing ? "edit" : "add"))}
              <ReservationForm
                // 換一筆時全部重填；只換日期或時間時，填好的內容要留著。
                key={editing?.id ?? "new"}
                target={target}
                draft={panel.draft}
                when={
                  time && period && canBook
                    ? {
                        startsAt: time,
                        label: `${format.dateTime(calendarDate(day.date), shortDayFormat)} ${clock(time)}–${clock(new Date(period.until).toISOString())}`,
                      }
                    : undefined
                }
                picked={picked}
                room={seatsOf(free)}
                onPartySize={(partySize) => setDraft({ partySize })}
                onDone={(id) => show({ kind: "detail", id })}
                onDiscard={() => show(editing ? { kind: "detail", id: editing.id } : { kind: "list" })}
              />
            </>
          ) : detail ? (
            <>
              {title(t("guest", { name: detail.name, count: detail.partySize }))}
              <ReservationDetail
                target={target}
                reservation={detail}
                tableIds={day.holds.filter((h) => h.reservationId === detail.id).map((h) => h.tableId)}
                now={day.now}
                clock={clock}
                onEdit={() => edit(detail)}
                onBack={back}
              />
            </>
          ) : panel.kind === "search" ? (
            <>
              {title(t("searchTitle", { query: panel.query }))}
              {panel.found.length === 0 ? (
                <p className="text-sm text-muted-foreground pos:text-lg">{t("searchEmpty")}</p>
              ) : (
                <ul className="-mx-2 divide-y">
                  {panel.found.map((r) => (
                    <ReservationRow
                      key={r.id}
                      reservation={r}
                      now={day.now}
                      stacked
                      when={`${format.dateTime(calendarDate(dateIn(r.startsAt, day.timeZone)), shortDayFormat)} ${clock(r.startsAt)}`}
                      onOpen={() => open(r)}
                    />
                  ))}
                </ul>
              )}
              <Button variant="outline" onClick={back}>
                {t("back")}
              </Button>
            </>
          ) : (
            <>
              {title(format.dateTime(calendarDate(day.date), dayFormat))}
              <ReservationList day={day} clock={clock} onOpen={open} />
            </>
          )}
        </section>
      </div>
    </div>
  );
}
