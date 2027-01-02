"use client";

import { cn } from "cn";
import { Pause, Play } from "lucide-react";
import { useTranslations } from "next-intl";
import { type ReactNode, use, useEffect, useRef, useState } from "react";

import { Fixtures, FloorMap, tableClass, visitColors } from "@/components/floor-map";
import { QrCode } from "@/components/qr-code";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { cashSuggestions } from "@/lib/cash";
import { visitState } from "@/lib/floor";
import { position } from "@/lib/floor-plan";

import { Hand } from "./illustrations";
import { DemoButton, PaidBadge, Pressed, Tap, TerminalHeader, TicketCard, useMoney } from "./screen";
import {
  type Dish,
  firstFrameOf,
  type Line,
  minuteOfDay,
  otherTables,
  otherTickets,
  pendingOf,
  prices,
  steps,
  tabletFrames,
  type TabletFrame,
  type Ticket,
  totalOf,
} from "./timeline";
import { usePlayback } from "./use-playback";

const REACH = 620; // 手移過去要多久，和 site.css 的 .demo-hand 相同
const PRESS = 240;

const SERVING_AT = "18:44"; // 上菜那一步的時間

const last = tabletFrames.length - 1;

// 平板示範：一隻手照著劇本操作門市裝置。整台平板只是圖，內容由旁邊的文字說明；
// 下面的步驟是真的按鈕，可以直接跳到那一步。
export function TabletDemo() {
  const t = useTranslations("Site.demo");
  const root = useRef<HTMLDivElement>(null);
  const screen = useRef<HTMLDivElement>(null);
  const [index, setIndex] = useState(0);
  const [hand, setHand] = useState<{ x: number; y: number }>();
  const [pressed, setPressed] = useState<string>();
  const { playing, running, toggle } = usePlayback(root);
  const frame = tabletFrames[index];

  useEffect(() => {
    if (!running) {
      return;
    }
    const { tap, hold } = tabletFrames[index];
    const timers: ReturnType<typeof setTimeout>[] = [];
    const after = (ms: number, run: () => void) => timers.push(setTimeout(run, ms));
    if (tap) {
      after(hold, () => {
        const target = screen.current?.querySelector(`[data-tap="${tap}"]`)?.getBoundingClientRect();
        const box = screen.current?.getBoundingClientRect();
        if (target && box) {
          setHand({
            x: ((target.x + target.width * 0.55 - box.x) / box.width) * 100,
            y: ((target.y + target.height * 0.6 - box.y) / box.height) * 100,
          });
        }
      });
      after(hold + REACH, () => setPressed(tap));
    }
    after(tap ? hold + REACH + PRESS : hold, () => {
      setPressed(undefined);
      setIndex(index === last ? 0 : index + 1);
    });
    return () => {
      timers.forEach(clearTimeout);
      setPressed(undefined);
    };
  }, [index, running]);

  // 等客人點餐的時候手先收回去。
  const resting = !hand || !frame.tap;

  return (
    <div ref={root} className="demo flex flex-col gap-5" data-running={running || undefined}>
      <div aria-hidden className="demo-device tablet-in relative select-none">
        <div className="rounded-[calc(var(--u)*30)] bg-neutral-900 p-[calc(var(--u)*14)] shadow-2xl ring-1 ring-white/15">
          <div ref={screen} className="relative">
            <div className="relative aspect-3/5 overflow-hidden rounded-[calc(var(--u)*16)] bg-background text-sm @xl:aspect-3/2">
              <Pressed value={pressed}>
                <Screen frame={frame} />
              </Pressed>
            </div>
            <div
              className="demo-hand"
              data-pressed={pressed !== undefined || undefined}
              style={resting ? { left: "82%", top: "118%", opacity: 0 } : { left: `${hand.x}%`, top: `${hand.y}%` }}
            >
              <span className="demo-ripple" />
              <Hand className="demo-hand-art" />
            </div>
          </div>
        </div>
        <Phone frame={frame} />
      </div>

      <div className="flex items-center gap-3">
        <ol aria-label={t("stepsLabel")} className="grid flex-1 grid-cols-4 gap-2 sm:gap-3">
          {steps.map((step) => {
            const first = firstFrameOf(step);
            const count = tabletFrames.filter((f) => f.step === step).length;
            const progress = Math.min(Math.max((index - first + 1) / count, 0), 1);
            const active = frame.step === step;
            return (
              <li key={step}>
                <button
                  type="button"
                  aria-current={active ? "step" : undefined}
                  onClick={() => setIndex(first)}
                  className={cn(
                    "flex w-full flex-col gap-2 rounded-md py-1 pointer-coarse:py-2.5 text-left text-sm transition-colors outline-none hover:text-foreground focus-visible:ring-3 focus-visible:ring-ring/50",
                    active ? "font-medium" : "text-muted-foreground",
                  )}
                >
                  <span className="block h-1 w-full overflow-hidden rounded-full bg-foreground/10">
                    <span
                      className="block size-full origin-left rounded-full bg-(--spark) transition-transform duration-700 ease-out"
                      style={{ transform: `scaleX(${progress})` }}
                    />
                  </span>
                  {t(`steps.${step}`)}
                </button>
              </li>
            );
          })}
        </ol>
        <PlayButton playing={playing} onClick={toggle} />
      </div>
    </div>
  );
}

export function PlayButton({ playing, onClick }: { playing: boolean; onClick: () => void }) {
  const t = useTranslations("Site.demo");
  const label = t(playing ? "pause" : "play");
  return (
    <Button type="button" variant="outline" size="icon" aria-label={label} title={label} onClick={onClick}>
      {playing ? <Pause aria-hidden /> : <Play aria-hidden />}
    </Button>
  );
}

function Screen({ frame }: { frame: TabletFrame }) {
  return (
    <>
      <TerminalHeader
        active={frame.screen === "orders" ? "Pos.orders" : frame.screen === "floor" ? "Pos.floor" : undefined}
      />
      {frame.change && <Change frame={frame} />}
      <div className="p-2">
        {(frame.screen === "floor" || frame.screen === "seat") && <Floor frame={frame} />}
        {frame.screen === "visit" && <Visit frame={frame} />}
        {frame.screen === "orders" && <Orders frame={frame} />}
      </div>
      {frame.dialog && <DemoDialog key={frame.dialog} frame={frame} />}
    </>
  );
}

const grid = { columns: 24, rows: 11 };

// 座位圖。choosing 是入座時選桌子的樣子。
function Map({
  seated,
  lines,
  choosing,
  focused,
}: {
  seated: boolean;
  lines: Line[]; // B2 點的餐
  choosing: boolean;
  focused: boolean; // 用強調色框出 B2：手指按下的時候，以及帶位時選中它
}) {
  const t = useTranslations();
  const plan = {
    ...grid,
    fixtures: [
      { label: t("Site.demo.kitchen"), x: 0, y: 0, width: 10, height: 2 },
      { label: t("Site.demo.counter"), x: 10, y: 0, width: 6, height: 2 },
      { label: t("Site.demo.restroom"), x: 20, y: 0, width: 4, height: 2 },
    ],
  };
  const pending = pendingOf(lines);
  const tables = [
    ...otherTables,
    {
      name: "B2",
      x: 11,
      y: 7,
      people: seated ? 2 : 0,
      minutes: 20,
      pending,
      state: seated ? visitState({ total: totalOf(lines), pendingQuantity: pending, paid: false, partlyPaid: false }) : undefined,
    },
  ];
  return (
    // 窄的時候拉高，桌子裡才放得下字。
    <FloorMap grid={plan} style={{ minWidth: 0, aspectRatio: undefined }} className="aspect-24/17 @xl:aspect-24/11">
      <Fixtures plan={plan} />
      {tables.map(({ name, people, minutes, pending, state, x, y }) => {
        const big = name === "G1";
        const placement = { x, y, width: big ? 5 : 4, height: big ? 5 : 3, shape: big ? "round" : "rectangle" } as const;
        const chosen = choosing && name === "B2";
        return (
          <div key={name} style={position(placement, plan)} className="absolute flex p-0.5">
            <Tap
              id={name === "B2" ? "table" : undefined}
              className={cn(
                tableClass(placement),
                "transition-[scale,opacity,background-color,color] duration-300",
                big && "my-auto aspect-square h-auto",
                chosen
                  ? "border-primary bg-primary text-primary-foreground"
                  : state && !choosing
                    ? visitColors[state]
                    : cn("border-field bg-background", !choosing && "border-dashed"),
                choosing && people > 0 && "opacity-40",
                focused && name === "B2" && "demo-focus",
              )}
            >
              <span className="text-base leading-tight font-bold">{name}</span>
              <span className="text-xs">
                {!state
                  ? t("Floor.capacity", { count: big ? 10 : 4 })
                  : choosing
                    ? t("Floor.occupied")
                    : state === "waiting"
                      ? t("Floor.pending", { count: pending })
                      : t(`Floor.state.${state}`)}
              </span>
              {/* 窄的時候桌子放不下，下面的卡片會顯示。 */}
              {state && !choosing && (
                <span className="hidden text-xs @xl:inline">{t.rich("Floor.peopleFor", { people: (chunks) => chunks, count: people, minutes })}</span>
              )}
            </Tap>
          </div>
        );
      })}
    </FloorMap>
  );
}

const Title = ({ children }: { children: ReactNode }) => (
  <p className="text-xl font-bold whitespace-nowrap">{children}</p>
);

// 現場，以及帶位時選桌子的畫面。
function Floor({ frame }: { frame: TabletFrame }) {
  const t = useTranslations("Floor");
  const choosing = frame.screen === "seat";
  const pressed = use(Pressed);
  const tableCount = otherTables.length + 1; // 加上 B2
  const seated = otherTables.filter((table) => table.people > 0).length + (frame.seated ? 1 : 0);
  // 直放的手機只放得下兩組：剛入座的 B2 要看得到。
  const visits = [
    ...(frame.seated ? [{ name: "B2", people: 2, at: "18:38", pending: pendingOf(frame.lines) }] : []),
    ...otherTables.filter((table) => table.people > 0),
  ].slice(0, 2);
  return (
    <div className="flex flex-col gap-2">
      {/* 兩個畫面共用同一張座位圖，高度也固定：換畫面時圖不會跳動或閃爍。 */}
      <div className="flex h-11 items-center justify-between">
        <div className="flex items-center gap-4">
          <Title>{choosing ? t("seat") : t("summary", { visits: seated, free: tableCount - seated })}</Title>
          {choosing && (
            <span className="flex items-center gap-2 text-base font-medium">
              {t("partySize")}
              <span className="flex h-10 w-14 items-center justify-center rounded-lg border border-field text-2xl font-bold">2</span>
            </span>
          )}
        </div>
        <DemoButton id={choosing ? "seat" : undefined} size="lg" className="w-28">
          {t("seat")}
        </DemoButton>
      </div>
      <Map
        seated={frame.seated}
        lines={frame.seated ? frame.lines : []}
        choosing={choosing}
        focused={choosing || pressed === "table"}
      />
      <div className="grid gap-2 @xl:hidden">
        {visits.map((v) => (
          <div key={v.name} className="flex flex-col rounded-lg border px-3 py-1.5">
            <span className="flex items-center justify-between">
              <span className="text-2xl font-bold">{v.name}</span>
              {v.pending > 0 && <Badge>{t("pending", { count: v.pending })}</Badge>}
            </span>
            <span className="text-sm text-muted-foreground">
              {t("people", { count: v.people })} · {t("since", { at: v.at })}
            </span>
          </div>
        ))}
      </div>
    </div>
  );
}

// 結帳後要找給客人的錢，按「知道了」才消失。
function Change({ frame }: { frame: TabletFrame }) {
  const t = useTranslations("Checkout");
  const money = useMoney();
  return (
    <div className="demo-arrive flex items-center gap-4 bg-emerald-700 px-4 py-2.5 text-white">
      <p className="text-2xl font-bold">{t("change", { change: money(Number(frame.received) - totalOf(frame.lines)) })}</p>
      <p>{t("changeFrom", { where: "B2", received: money(Number(frame.received)) })}</p>
      <DemoButton id="change-done" variant="outline" className="ml-auto text-foreground">
        {t("changeDone")}
      </DemoButton>
    </div>
  );
}

function Visit({ frame }: { frame: TabletFrame }) {
  const t = useTranslations();
  const money = useMoney();
  const ticket: Ticket = { number: 23, table: "B2", at: "18:41", lines: frame.lines };
  return (
    <div className="flex flex-col gap-2 @xl:grid @xl:grid-cols-[minmax(0,1fr)_17rem] @xl:items-start">
      {/* 這一桌能做的事都在右邊。 */}
      <div className="flex flex-col gap-2 rounded-xl border-2 p-3 @xl:order-last">
        <div>
          <p className="text-3xl leading-tight font-bold">B2</p>
          <p className="text-base text-muted-foreground">
            {t("Floor.people", { count: 2 })} · {t("Floor.since", { at: "18:38" })}
          </p>
        </div>
        {!frame.paid && (
          <DemoButton size="lg" variant={frame.lines.length === 0 ? "default" : "outline"}>
            {t("Visit.order")}
          </DemoButton>
        )}
        <div className="grid grid-cols-2 gap-2 *:last:odd:col-span-2">
          {!frame.paid && (
            <DemoButton id="qr" variant="outline">
              {t("Visit.qr")}
            </DemoButton>
          )}
          <DemoButton variant="outline">{t("Visit.move")}</DemoButton>
        </div>
        {frame.lines.length > 0 && (
          <p className="border-t-2 pt-2 text-right text-2xl font-bold">
            {t("Charges.total", { total: money(totalOf(frame.lines)) })} {frame.paid && <PaidBadge />}
          </p>
        )}
        {frame.lines.length > 0 && !frame.paid ? (
          <DemoButton id="checkout" size="lg">
            {t("Checkout.checkout")}
          </DemoButton>
        ) : (
          <DemoButton id="end" size="lg" variant={frame.paid ? "default" : "outline"}>
            {t("Visit.end")}
          </DemoButton>
        )}
      </div>
      {frame.lines.length === 0 ? (
        <p className="py-4 text-center text-xl text-muted-foreground">{t("Visit.noOrders")}</p>
      ) : (
        <TicketCard ticket={ticket} className={frame.phone === "sent" ? "demo-arrive" : undefined} />
      )}
    </div>
  );
}

function Orders({ frame }: { frame: TabletFrame }) {
  const t = useTranslations("Orders");
  const tickets: Ticket[] = [...otherTickets, { number: 23, table: "B2", at: "18:41", lines: frame.lines }];
  const waiting = tickets.filter((ticket) => pendingOf(ticket.lines) > 0);
  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-center justify-between">
        <Title>
          {t("summary", { orders: waiting.length, portions: waiting.reduce((sum, ticket) => sum + pendingOf(ticket.lines), 0) })}
        </Title>
        <DemoButton size="lg">{t("newTakeout")}</DemoButton>
      </div>
      <div className="grid items-start gap-2 @xl:grid-cols-2">
        {waiting.map((ticket) => (
          <TicketCard
            key={ticket.number}
            ticket={ticket}
            waited={minuteOfDay(SERVING_AT) - minuteOfDay(ticket.at)}
            tappable={ticket.number === 23}
            justServed={ticket.number === 23 ? frame.justServed : undefined}
          />
        ))}
      </div>
    </div>
  );
}

function DemoDialog({ frame }: { frame: TabletFrame }) {
  const t = useTranslations();
  const money = useMoney();
  const total = totalOf(frame.lines);
  const change = Number(frame.received) - total;
  return (
    <div className="demo-overlay absolute inset-0 flex items-center justify-center bg-black/10">
      <div className="demo-dialog relative flex w-84 max-w-[92%] flex-col gap-3 rounded-xl bg-popover p-4 text-popover-foreground shadow-lg ring-1 ring-foreground/10">
        <p className="text-xl leading-none font-bold">
          {frame.dialog === "qr" ? t("Visit.qrTitle") : frame.dialog === "cash" ? t("Checkout.cash") : t("Visit.end")}
        </p>
        <DemoButton id="close" variant="ghost" size="sm" className="absolute top-2 right-2 px-2">
          ✕
        </DemoButton>
        {frame.dialog === "qr" && (
          <>
            <div className="mx-auto w-64">
              <QrCode value={t("Site.metaTitle")} label="" />
            </div>
            <p className="text-center text-sm text-muted-foreground">{t("Visit.qrHint")}</p>
          </>
        )}
        {frame.dialog === "cash" && (
          <>
            <p className="text-4xl font-bold tabular-nums">{money(total)}</p>
            <div className="flex flex-col gap-1.5">
              <span className="text-sm font-medium">{t("Checkout.method")}</span>
              <div className="grid grid-cols-2 gap-2">
                <span className="flex h-11 items-center justify-center rounded-lg border border-primary bg-primary text-lg font-semibold text-primary-foreground">
                  {t("PaymentMethod.cash")}
                </span>
                <span className="flex h-11 items-center justify-center rounded-lg border text-lg font-semibold">
                  {t("PaymentMethod.card")}
                </span>
              </div>
            </div>
            <div className="flex flex-col gap-1.5">
              <div className="grid grid-cols-2 gap-2">
                {cashSuggestions(total).map((amount) => (
                  <DemoButton
                    key={amount}
                    id={amount === 500 ? "received" : undefined}
                    variant="outline"
                    size="lg"
                    className={cn("tabular-nums", Number(frame.received) === amount && "border-primary bg-muted")}
                  >
                    {money(amount)}
                  </DemoButton>
                ))}
              </div>
              <span className="mt-1 text-sm font-medium">{t("Checkout.received")}</span>
              <span className="flex h-10 items-center rounded-lg border border-field px-2.5 text-lg tabular-nums">
                {frame.received}
              </span>
            </div>
            <p className={cn("text-2xl font-bold text-emerald-700 dark:text-emerald-400", change < 0 && "invisible")}>
              {t("Checkout.change", { change: money(Math.max(change, 0)) })}
            </p>
            <DemoButton id="confirm" size="lg">{t("Checkout.confirm", { total: money(total) })}</DemoButton>
          </>
        )}
        {frame.dialog === "end" && (
          <>
            <p className="text-base">{t("Visit.endConfirm")}</p>
            <DemoButton id="end-confirm" size="lg">
              {t("Visit.end")}
            </DemoButton>
          </>
        )}
      </div>
    </div>
  );
}

// 顧客的手機：掃碼後看到菜單，選好餐點加入購物車，送出訂單後收回去。
function Phone({ frame }: { frame: TabletFrame }) {
  const t = useTranslations();
  const money = useMoney();
  const { phone, cart, lines } = frame;
  const item = (dish: Dish) => t(`Site.demo.items.${dish}`);
  return (
    <div className="demo-phone" data-shown={phone !== undefined || undefined}>
      <div className="rounded-[calc(var(--u)*30)] bg-neutral-900 p-[calc(var(--u)*8)] shadow-2xl ring-1 ring-white/15">
        <div className="relative flex aspect-9/16 flex-col gap-2 overflow-hidden rounded-[calc(var(--u)*22)] bg-background p-3.5 text-sm">
          <p className="text-lg font-semibold">{t("GuestOrder.table", { tables: "B2" })}</p>
          {phone === "sent" ? (
            <>
              <p className="font-semibold">{t("GuestOrder.ordered")}</p>
              {lines.map((line) => (
                <p key={line.dish} className="flex items-center gap-1">
                  <span className="truncate">{item(line.dish)}</span>
                  <span className="mr-auto shrink-0">× {line.quantity}</span>
                  <Badge className="h-auto px-1.5 py-0.5 text-xs">
                    {t("Orders.served", { served: line.served, ordered: line.quantity })}
                  </Badge>
                </p>
              ))}
              <p className="text-right font-medium">{t("Charges.total", { total: money(totalOf(lines)) })}</p>
              <p className="demo-arrive mt-auto rounded-lg bg-(--spark) px-2 py-2 text-center font-medium text-(--spark-foreground)">
                {t("Ordering.placed")}
              </p>
            </>
          ) : (
            <>
              {menu.map((dish) => (
                <p key={dish} className="flex flex-col rounded-lg border px-2.5 py-1.5">
                  <span className="truncate font-medium">{item(dish)}</span>
                  <span className="text-xs tabular-nums">{money(prices[dish])}</span>
                </p>
              ))}
              {cart.length > 0 && (
                <div className="absolute inset-x-0 bottom-0 flex flex-col gap-1.5 border-t bg-background p-3.5">
                  <p className="font-semibold">{t("Ordering.cart")}</p>
                  {cart.map((line) => (
                    <p key={line.dish} className="demo-served flex justify-between gap-2">
                      <span className="truncate">{item(line.dish)}</span>
                      <span className="shrink-0 tabular-nums">× {line.quantity}</span>
                    </p>
                  ))}
                  <p className="mt-1 rounded-lg bg-primary px-2 py-2 text-center font-medium text-primary-foreground">
                    {t("Ordering.submit", { total: money(totalOf(cart)) })}
                  </p>
                </div>
              )}
              {phone === "options" && (
                <div className="demo-overlay absolute inset-0 flex items-center bg-black/10 p-2.5">
                  <div className="demo-dialog flex w-full flex-col gap-2.5 rounded-xl bg-popover p-3 text-popover-foreground shadow-lg ring-1 ring-foreground/10">
                    <p className="text-base font-medium">{item("chicken")}</p>
                    <p className="text-xs text-muted-foreground">{t("Ordering.chooseOne")}</p>
                    {(["plain", "mild"] as const).map((spice) => (
                      <p
                        key={spice}
                        className={cn("flex items-center gap-2 rounded-lg border px-2.5 py-1.5", spice === "mild" && "border-primary bg-muted")}
                      >
                        <span className={cn("size-3 rounded-full border border-field", spice === "mild" && "border-3 border-primary")} />
                        {t(`Site.demo.${spice}`)}
                      </p>
                    ))}
                    <p className="rounded-lg bg-primary px-2 py-2 text-center font-medium text-primary-foreground">
                      {t("Ordering.add", { total: money(prices.chicken) })}
                    </p>
                  </div>
                </div>
              )}
            </>
          )}
        </div>
      </div>
    </div>
  );
}

const menu: Dish[] = ["chicken", "clams", "beef", "cabbage", "rice"];
