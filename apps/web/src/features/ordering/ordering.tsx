"use client";

import { cn } from "cn";
import { useFormatter, useTranslations } from "next-intl";
import { type ComponentProps, type ReactNode, useRef, useState } from "react";

import { CategoryNav, categoryAnchor } from "@/components/category-nav";
import type { ActionForm } from "@/components/forms/action-form";
import { MenuImage } from "@/components/menu-image";
import { Badge } from "@/components/ui/badge";
import { Dialog, DialogContent } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import type { components } from "@/lib/api/schema";
import { addLine, type CartLine, MAX_QUANTITY, type MenuItem, priceCart, replaceLine } from "@/lib/cart";
import { searchMenu } from "@/lib/menu-search";
import { twd } from "@/lib/money";

import { CartPanel } from "./cart-panel";
import { ItemForm } from "./item-form";
import { useCart } from "./use-cart";

type Props = {
  menu: components["schemas"]["ShopMenu"];
  action: ComponentProps<typeof ActionForm>["action"];
  // 送出時一起填寫的欄位，例如外帶的取餐稱呼。
  children?: ReactNode;
  // 有給的話，重新整理頁面後購物車還在。門市裝置不給：上一位客人沒點完的內容不能留給下一位。
  storageKey?: string;
  // 店員代點：已經熟悉菜單，要的是一次看到很多道、按一下就加入。顧客則慢慢看照片與說明。
  staff?: boolean;
  // 送出之後接著付款。要填的欄位比較多，空間不夠時收起來，按「下一步」才顯示。
  prepay?: boolean;
  // 固定在上方、和搜尋同一列的標題。
  heading?: ReactNode;
  // 購物車的標題。店員同時服務很多桌，要寫明是哪一桌。
  cartTitle?: string;
};

// 菜單不長時直接看就好，不用搜尋。
const SEARCHABLE_ITEMS = 12;

// 菜單與購物車。顧客掃 QR code 點餐與成員代點共用。
export function Ordering({ menu, action, children, storageKey, staff = false, prepay, heading, cartTitle }: Props) {
  const t = useTranslations("Ordering");
  const shop = useTranslations("Shop");
  const [cart, setLines] = useCart(storageKey);
  // 正在選的餐點；index 是修改購物車的哪一行。
  const [choosing, setChoosing] = useState<{ item: MenuItem; index?: number }>();
  const [notice, setNotice] = useState("");
  const [query, setQuery] = useState("");
  const list = useRef<HTMLDivElement>(null);

  const soldOut = new Set(menu.soldOutItemIds);
  const all = menu.categories.flatMap((c) => c.items);
  const items = new Map(all.map((i) => [i.id, i]));
  const priced = priceCart(cart.lines, items, soldOut);
  const searchable = staff || all.length > SEARCHABLE_ITEMS;
  const categories = searchable ? searchMenu(menu.categories, query) : menu.categories;

  const add = (item: MenuItem, line: CartLine) => {
    setLines(addLine(cart.lines, line));
    setNotice(t("added", { name: item.name }));
  };
  const setQuantity = (index: number, quantity: number) => {
    setNotice("");
    setLines(
      quantity < 1
        ? cart.lines.filter((_, i) => i !== index)
        : cart.lines.map((l, i) => (i === index ? { ...l, quantity: Math.min(MAX_QUANTITY, quantity) } : l)),
    );
  };

  return (
    <div className="@container">
      <div className="flex flex-col gap-8 pos:gap-2 @4xl:grid @4xl:grid-cols-[minmax(0,1fr)_22rem] @4xl:items-start @4xl:gap-6 pos:@4xl:gap-2">
        <div
          ref={list}
          className={cn(
            "flex min-w-0 scroll-mt-[var(--sticky-top,0px)] flex-col gap-6 pos:gap-3",
            searchable && "[--category-nav:9.5rem] pos:[--category-nav:10.5rem]",
          )}
        >
          {all.length === 0 && <p className="text-muted-foreground">{shop("emptyMenu")}</p>}
          <CategoryNav categories={categories} stacked={staff}>
            {(heading || (searchable && all.length > 0)) && (
              <div className={staff ? "flex items-center gap-2" : "contents"}>
                {heading}
                {searchable && all.length > 0 && (
                  <Input
                    type="search"
                    aria-label={t("search")}
                    placeholder={t("search")}
                    title={t("searchHint")}
                    autoComplete="off"
                    enterKeyHint="search"
                    value={query}
                    onChange={(event) => {
                      setQuery(event.target.value);
                      // 捲到一半才搜尋時，結果會變短而跑到畫面外。
                      if (list.current && list.current.getBoundingClientRect().top < 0) {
                        list.current.scrollIntoView();
                      }
                    }}
                    className={staff ? "ml-auto w-40 shrink-0 md:w-56" : "@4xl:w-48 @4xl:shrink-0"}
                  />
                )}
              </div>
            )}
          </CategoryNav>
          <p role="status" className={query && categories.length === 0 ? "text-muted-foreground" : "sr-only"}>
            {query && categories.length === 0 && t("searchEmpty", { query })}
          </p>
          {categories.map((c) => (
            <section key={c.id} {...categoryAnchor(c)}>
              <h2 className={cn("font-semibold", staff ? "text-lg" : "text-xl")}>{c.name}</h2>
              <ul
                className={cn(
                  "grid",
                  staff ? "grid-cols-[repeat(auto-fill,minmax(min(100%,11rem),1fr))] gap-1.5" : "gap-3 sm:grid-cols-2",
                )}
              >
                {c.items.map((item) => (
                  <li key={item.id}>
                    <MenuButton
                      item={item}
                      soldOut={soldOut.has(item.id)}
                      compact={staff}
                      count={cart.lines.reduce((sum, l) => (l.itemId === item.id ? sum + l.quantity : sum), 0)}
                      onClick={() =>
                        // 沒有選項的，店員按一下就加入；備註與份數可以在購物車裡改。
                        staff && item.optionGroups.length === 0 && item.setGroups.length === 0
                          ? add(item, { itemId: item.id, optionIds: [], quantity: 1, note: "", unitPrice: item.price })
                          : setChoosing({ item })
                      }
                    />
                  </li>
                ))}
              </ul>
            </section>
          ))}
        </div>

        {/* 送出後購物車會消失，已點的餐點又在頁面最上方，所以在同一個位置說明已經送出。
            加入餐點時購物車本身就看得到，只需要唸給螢幕閱讀器聽。 */}
        <p
          role="status"
          className={
            notice && priced.lines.length === 0
              ? "sticky bottom-0 -mx-[var(--page-x,1rem)] border-t bg-background px-[var(--page-x,1rem)] py-4 text-center font-medium pos:text-xl @4xl:hidden"
              : "sr-only"
          }
        >
          {notice}
        </p>

        <CartPanel
          title={cartTitle ?? t("cart")}
          cart={cart}
          priced={priced}
          action={action}
          prepay={prepay}
          onPlaced={() => {
            setLines([]);
            setNotice(t("placed"));
          }}
          onQuantity={setQuantity}
          onEdit={(index) => {
            const item = items.get(cart.lines[index].itemId);
            if (item) {
              setChoosing({ item, index });
            }
          }}
        >
          {children}
        </CartPanel>
      </div>

      <Dialog open={choosing !== undefined} onOpenChange={(open) => !open && setChoosing(undefined)}>
        <DialogContent className={cn("max-h-[90dvh] overflow-y-auto", staff && (choosing?.item.setGroups.length ? "pos:sm:max-w-3xl" : "pos:sm:max-w-xl"))}>
          {choosing && (
            <ItemForm
              key={`${choosing.item.id}-${choosing.index}`}
              item={choosing.item}
              items={items}
              soldOut={soldOut}
              line={choosing.index === undefined ? undefined : cart.lines[choosing.index]}
              compact={staff}
              onSubmit={(line) => {
                if (choosing.index === undefined) {
                  add(choosing.item, line);
                } else {
                  setLines(replaceLine(cart.lines, choosing.index, line));
                }
                setChoosing(undefined);
              }}
            />
          )}
        </DialogContent>
      </Dialog>
    </div>
  );
}

function MenuButton({
  item,
  soldOut,
  compact,
  count,
  onClick,
}: {
  item: MenuItem;
  soldOut: boolean;
  compact: boolean;
  count: number;
  onClick: () => void;
}) {
  const t = useTranslations("Ordering");
  const shop = useTranslations("Shop");
  const format = useFormatter();
  return (
    <button
      type="button"
      disabled={soldOut}
      onClick={onClick}
      className={cn(
        "relative flex h-full w-full gap-3 rounded-lg border text-left outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50 active:bg-muted disabled:opacity-60 disabled:hover:bg-transparent",
        compact ? "min-h-18 items-center gap-2 border-2 px-3 py-1.5" : "p-3",
        count > 0 && "border-primary",
      )}
    >
      {(!compact || item.imageUrl) && <MenuImage src={item.imageUrl} className={compact ? "-ml-1.5 size-14" : "size-20"} />}
      <span className={cn("flex min-w-0 flex-col", !compact && "gap-1")}>
        <span className={compact ? "text-xl/6 font-semibold text-pretty" : "font-medium"}>
          {item.name} {soldOut && <Badge variant="secondary">{shop("soldOut")}</Badge>}
        </span>
        {!compact && item.description && (
          <span className="text-sm whitespace-pre-line text-muted-foreground">{item.description}</span>
        )}
        <span className={cn("mt-auto tabular-nums", compact ? "text-lg/6 text-muted-foreground" : "text-sm")}>{format.number(item.price, twd)}</span>
      </span>
      {count > 0 && (
        <Badge className="absolute right-2 bottom-2 h-6 min-w-6 text-sm tabular-nums pos:right-1 pos:bottom-1 pos:h-9 pos:min-w-9 pos:text-2xl pos:font-bold">
          <span aria-hidden>{count}</span>
          <span className="sr-only">{t("inCart", { count })}</span>
        </Badge>
      )}
    </button>
  );
}
