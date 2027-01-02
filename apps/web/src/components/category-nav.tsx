import { cn } from "cn";
import { useTranslations } from "next-intl";
import type { ReactNode } from "react";

type Category = { id: string; name: string };

// 菜單很長時，固定在上方的分類連結。對應的 <section> 要用 categoryAnchor()。
// children 放在分類前面，例如搜尋欄；畫面夠寬時排成一列，分類放不下就換行，不用左右捲動去找。
// stacked 是 children 自己一列，分類用下一列的整個寬度。
// 上方還有其他固定的列時，由外層用 --sticky-top 指定它的高度。
export function CategoryNav({ categories, stacked, children }: { categories: Category[]; stacked?: boolean; children?: ReactNode }) {
  const t = useTranslations("Common");
  const links = categories.length > 1;
  if (!links && !children) {
    return null;
  }
  return (
    <div className={cn(
        "sticky top-[var(--sticky-top,0px)] z-10 -mx-[var(--page-x,1rem)] flex flex-col gap-2 border-b bg-background px-[var(--page-x,1rem)] py-2",
        !stacked && "@4xl:flex-row @4xl:items-center",
      )}>
      {children}
      {links && (
        <nav
          aria-label={t("categories")}
          className={cn(
            "flex gap-1 overflow-x-auto pos:lg:flex-wrap",
            children && "-mx-[var(--page-x,1rem)] px-[var(--page-x,1rem)] @4xl:mx-0 @4xl:flex-wrap @4xl:gap-y-0 @4xl:px-0",
          )}
        >
          {categories.map((c) => (
            <a
              key={c.id}
              href={`#category-${c.id}`}
              className="rounded-md px-3 py-1.5 text-sm whitespace-nowrap text-muted-foreground hover:bg-muted hover:text-foreground pointer-coarse:py-2.5 pos:bg-muted pos:px-3 pos:py-2 pos:text-lg pos:font-medium pos:text-foreground pos:hover:bg-foreground/15"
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
  className: "flex scroll-mt-[calc(var(--sticky-top,0px)+var(--category-nav,5rem))] flex-col gap-3 pos:gap-1.5",
});
