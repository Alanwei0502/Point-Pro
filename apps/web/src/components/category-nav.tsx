import { useTranslations } from "next-intl";

type Category = { id: string; name: string };

// 菜單很長時，固定在上方的分類連結。對應的 <section> 要用 categoryAnchor()。
export function CategoryNav({ categories }: { categories: Category[] }) {
  const t = useTranslations("Common");
  if (categories.length < 2) {
    return null;
  }
  return (
    <nav aria-label={t("categories")} className="sticky top-0 z-10 -mx-4 flex gap-1 overflow-x-auto border-b bg-background px-4 py-2">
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
  );
}

// scroll-mt 留出導覽列的高度，跳過去時標題才不會被蓋住。
export const categoryAnchor = (c: Category) => ({ id: `category-${c.id}`, className: "flex scroll-mt-20 flex-col gap-3" });
