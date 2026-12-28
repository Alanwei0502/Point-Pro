"use client";

import { cn } from "cn";
import { Pause, Play } from "lucide-react";
import { useTranslations } from "next-intl";
import { type ReactNode, use, useEffect, useRef, useState } from "react";

import { Fixtures, FloorMap, tableClass } from "@/components/floor-map";
import { QrCode } from "@/components/qr-code";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { position } from "@/lib/floor-plan";

import { Hand } from "./illustrations";
import { DemoButton, PaidBadge, Pressed, Tap, TerminalHeader, TicketCard, useMoney } from "./screen";
import { firstFrameOf, pendingOf, steps, tabletFrames, type TabletFrame, type Ticket, totalOf } from "./timeline";
import { usePlayback } from "./use-playback";

const REACH = 620; // 手移過去要多久，和 site.css 的 .demo-hand 相同
const PRESS = 240;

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

  // 等客人點餐的時候手先收回去。輸入金額時停在原位。
  const resting = !hand || (!frame.tap && frame.dialog !== "cash");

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
      <div className="p-4">
        {(frame.screen === "floor" || frame.screen === "seat") && <Floor frame={frame} />}
        {frame.screen === "visit" && <Visit frame={frame} />}
        {frame.screen === "orders" && <Orders frame={frame} />}
      </div>
      {frame.dialog && <DemoDialog key={frame.dialog} frame={frame} />}
    </>
  );
}

const grid = { columns: 24, rows: 11 };

const others = [
  { name: "A1", x: 1, y: 3, people: 2, pending: 1 },
  { name: "A2", x: 6, y: 3 },
  { name: "B1", x: 11, y: 3, people: 4 },
  { name: "A3", x: 1, y: 7 },
  { name: "A4", x: 6, y: 7, people: 3 },
  { name: "G1", x: 18, y: 4, people: 8, pending: 3 },
].map((table) => ({ people: 0, pending: 0, ...table }));

// 座位圖。choosing 是入座時選桌子的樣子。
function Map({
  seated,
  pending,
  choosing,
  focused,
}: {
  seated: boolean;
  pending: number;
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
  const tables = [...others, { name: "B2", x: 11, y: 7, people: seated ? 2 : 0, pending }];
  return (
    // 窄的時候拉高，桌子裡才放得下字。
    <FloorMap grid={plan} style={{ minWidth: 0, aspectRatio: undefined }} className="aspect-24/17 @xl:aspect-24/11">
      <Fixtures plan={plan} />
      {tables.map(({ name, people, pending, x, y }) => {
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
                people > 0 || chosen
                  ? "border-primary bg-primary text-primary-foreground"
                  : cn("border-field bg-background", !choosing && "border-dashed"),
                choosing && people > 0 && "opacity-40",
                focused && name === "B2" && "demo-focus",
              )}
            >
              <span className="text-sm font-semibold">{name}</span>
              <span className="text-xs">
                {people === 0
                  ? t("Floor.capacity", { count: big ? 10 : 4 })
                  : choosing
                    ? t("Floor.occupied")
                    : t("Floor.people", { count: people })}
              </span>
              {/* 窄的時候桌子放不下，下面的卡片會顯示。 */}
              {pending > 0 && !choosing && (
                <span className="hidden text-xs @xl:inline">{t("Floor.pending", { count: pending })}</span>
              )}
            </Tap>
          </div>
        );
      })}
    </FloorMap>
  );
}

const Title = ({ children }: { children: ReactNode }) => (
  <p className="text-2xl font-semibold tracking-tight">{children}</p>
);

// 現場，以及帶位時選桌子的畫面。
function Floor({ frame }: { frame: TabletFrame }) {
  const t = useTranslations("Floor");
  const choosing = frame.screen === "seat";
  const pressed = use(Pressed);
  const visits = [
    { table: "A1", people: 2, at: "18:32", pending: 1 },
    { table: "B1", people: 4, at: "18:05", pending: 0 },
  ];
  return (
    <div className="flex flex-col gap-3">
      {/* 兩個畫面共用同一張座位圖，高度也固定：換畫面時圖不會跳動或閃爍。 */}
      <div className="flex h-9 items-center justify-between">
        <div className="flex items-center gap-4">
          <Title>{t(choosing ? "seat" : "visits")}</Title>
          {choosing && (
            <span className="flex items-center gap-2 text-sm font-medium">
              {t("partySize")}
              <span className="flex h-8 w-16 items-center rounded-lg border border-field px-2.5 font-normal">2</span>
            </span>
          )}
        </div>
        <DemoButton id={choosing ? "seat" : undefined}>{t("seat")}</DemoButton>
      </div>
      <Map
        seated={frame.seated}
        pending={frame.seated ? pendingOf(frame.lines) : 0}
        choosing={choosing}
        focused={choosing || pressed === "table"}
      />
      <div className="grid gap-3 @xl:hidden">
        {visits.map((v) => (
          <div key={v.table} className="flex flex-col gap-1 rounded-lg border p-3">
            <span className="flex items-center justify-between">
              <span className="text-lg font-semibold">{v.table}</span>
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

function Visit({ frame }: { frame: TabletFrame }) {
  const t = useTranslations();
  const money = useMoney();
  const ticket: Ticket = { number: 23, table: "B2", at: "18:41", lines: frame.lines };
  return (
    <div className="flex max-w-3xl flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <Title>B2</Title>
          <p className="text-base text-muted-foreground">
            {t("Floor.people", { count: 2 })} · {t("Floor.since", { at: "18:38" })}
          </p>
        </div>
        <div className="flex gap-2">
          {!frame.paid && (
            <>
              <DemoButton id="qr" variant="outline">
                {t("Visit.qr")}
              </DemoButton>
              <DemoButton variant="outline">{t("Visit.order")}</DemoButton>
            </>
          )}
          {frame.lines.length > 0 && !frame.paid ? (
            <DemoButton id="checkout">{t("Checkout.checkout")}</DemoButton>
          ) : (
            <DemoButton id="end">{t("Visit.end")}</DemoButton>
          )}
        </div>
      </div>
      {frame.lines.length === 0 ? (
        <p className="text-base text-muted-foreground">{t("Visit.noOrders")}</p>
      ) : (
        <>
          <TicketCard ticket={ticket} className={frame.phone === "sent" ? "demo-arrive" : undefined} />
          <p className="text-right text-lg font-semibold">
            {t("GuestOrder.total", { total: money(totalOf(frame.lines)) })} {frame.paid && <PaidBadge />}
          </p>
        </>
      )}
    </div>
  );
}

function Orders({ frame }: { frame: TabletFrame }) {
  const t = useTranslations("Orders");
  const tickets: Ticket[] = [
    { number: 21, table: "A1", at: "18:32", lines: [{ dish: "beef", quantity: 1, served: 0 }] },
    { number: 23, table: "B2", at: "18:41", lines: frame.lines },
  ];
  return (
    <div className="flex flex-col gap-4">
      <div className="flex items-center justify-between">
        <Title>{t("title")}</Title>
        <DemoButton>{t("newTakeout")}</DemoButton>
      </div>
      <div className="grid items-start gap-3 @xl:grid-cols-2">
        {tickets
          .filter((ticket) => pendingOf(ticket.lines) > 0)
          .map((ticket) => (
            <TicketCard
              key={ticket.number}
              ticket={ticket}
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
        <p className="text-base leading-none font-medium">
          {frame.dialog === "qr" ? t("Visit.qrTitle") : frame.dialog === "cash" ? t("Checkout.cash") : t("Visit.end")}
        </p>
        <DemoButton id="close" variant="ghost" size="sm" className="absolute top-2 right-2 px-2">
          ✕
        </DemoButton>
        {frame.dialog === "qr" && (
          <>
            <div className="mx-auto w-64">
              <QrCode value="https://github.com/Alanwei0502/Point-Pro" label="" />
            </div>
            <p className="text-center text-sm text-muted-foreground">{t("Visit.qrHint")}</p>
          </>
        )}
        {frame.dialog === "cash" && (
          <>
            <p className="text-3xl font-semibold tabular-nums">{money(total)}</p>
            <div className="grid grid-cols-2 gap-2 text-sm">
              <span className="flex h-9 items-center justify-center rounded-lg border border-primary bg-primary text-primary-foreground">
                {t("PaymentMethod.cash")}
              </span>
              <span className="flex h-9 items-center justify-center rounded-lg border">{t("PaymentMethod.card")}</span>
            </div>
            <div className="flex flex-col gap-1.5">
              <span className="text-sm font-medium">{t("Checkout.method")}</span>
              <div className="grid grid-cols-2 gap-2">
                <Tap
                  id="cash"
                  className="flex h-11 items-center justify-center rounded-lg border border-primary bg-primary text-sm text-primary-foreground"
                >
                  {t("PaymentMethod.cash")}
                </Tap>
                <span className="flex h-11 items-center justify-center rounded-lg border text-sm">
                  {t("PaymentMethod.card")}
                </span>
              </div>
            </div>
            <div className="flex flex-col gap-1.5">
              <span className="text-sm font-medium">{t("Checkout.received")}</span>
              <Tap id="received" className="flex h-8 items-center rounded-lg border border-field px-2.5 text-sm tabular-nums">
                {frame.received}
                <span className="demo-caret" />
              </Tap>
            </div>
            <p className={cn("text-lg", change < 0 && "invisible")}>
              {t("Checkout.change", { change: money(Math.max(change, 0)) })}
            </p>
            <DemoButton id="confirm">{t("Checkout.confirm", { total: money(total) })}</DemoButton>
          </>
        )}
        {frame.dialog === "end" && (
          <>
            <p className="text-sm">{t("Visit.endConfirm")}</p>
            <DemoButton id="end-confirm" className="self-end">
              {t("Visit.end")}
            </DemoButton>
          </>
        )}
      </div>
    </div>
  );
}

// 顧客的手機：掃碼之後出現，送出訂單後收回去。
function Phone({ frame }: { frame: TabletFrame }) {
  const t = useTranslations();
  const money = useMoney();
  const sent = frame.phone === "sent";
  const cart = tabletFrames.find((f) => f.lines.length > 0)!.lines;
  return (
    <div className="demo-phone" data-shown={frame.phone !== undefined || undefined}>
      <div className="rounded-[calc(var(--u)*30)] bg-neutral-900 p-[calc(var(--u)*8)] shadow-2xl ring-1 ring-white/15">
        <div className="flex aspect-9/16 flex-col gap-3 rounded-[calc(var(--u)*22)] bg-background p-4 text-sm">
          <p className="text-muted-foreground">{t("GuestOrder.table", { tables: "B2" })}</p>
          <p className="text-lg font-semibold">{t(sent ? "GuestOrder.ordered" : "Ordering.cart")}</p>
          <div className="flex flex-col gap-2.5">
            {cart.map((line) => (
              <p key={line.dish} className="flex justify-between gap-2">
                <span>{t(`Site.demo.items.${line.dish}`)}</span>
                <span className="tabular-nums">× {line.quantity}</span>
              </p>
            ))}
          </div>
          {sent ? (
            <p className="demo-arrive mt-auto rounded-lg bg-(--spark) px-2 py-2 text-center font-medium text-(--spark-foreground)">
              {t("Ordering.placed")}
            </p>
          ) : (
            <p className="mt-auto rounded-lg bg-primary px-2 py-2 text-center font-medium text-primary-foreground">
              {t("Ordering.submit", { total: money(totalOf(cart)) })}
            </p>
          )}
        </div>
      </div>
    </div>
  );
}
