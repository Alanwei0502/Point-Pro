import { cn } from "cn";
import { useTranslations } from "next-intl";
import type { ReactNode } from "react";

type Category = { id: string; name: string };

// 菜單很長時，固定在上方的分類連結。對應的 <section> 要用 categoryAnchor()。
// children 放在分類前面，例如搜尋欄；畫面夠寬時排成一列，分類放不下就換行，不用左右捲動去找。
// 上方還有其他固定的列時，由外層用 --sticky-top 指定它的高度。
export function CategoryNav({ categories, children }: { categories: Category[]; children?: ReactNode }) {
  const t = useTranslations("Common");
  const links = categories.length > 1;
  if (!links && !children) {
    return null;
  }
  return (
    <div className="sticky top-[var(--sticky-top,0px)] z-10 -mx-4 flex flex-col gap-2 border-b bg-background px-4 py-2 @4xl:flex-row @4xl:items-center">
      {children}
      {links && (
        <nav
          aria-label={t("categories")}
          className={cn(
            "flex gap-1 overflow-x-auto",
            children && "-mx-4 px-4 @4xl:mx-0 @4xl:flex-wrap @4xl:gap-y-0 @4xl:px-0",
          )}
        >
          {categories.map((c) => (
            <a
              key={c.id}
              href={`#category-${c.id}`}
              className="rounded-md px-3 py-1.5 text-sm whitespace-nowrap text-muted-foreground hover:bg-muted hover:text-foreground pointer-coarse:py-2.5"
            >
              {c.name}
            </a>
          ))}
        </nav>
      )}
    </div>
  );
}

// scroll-mt 留出上方固定列的高度，跳過去時標題才不會被蓋住。
export const categoryAnchor = (c: Category) => ({
  id: `category-${c.id}`,
  className: "flex scroll-mt-[calc(var(--sticky-top,0px)+var(--category-nav,5rem))] flex-col gap-3",
});
