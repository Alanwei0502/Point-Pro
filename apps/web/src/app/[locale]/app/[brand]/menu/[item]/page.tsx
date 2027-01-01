import { getTranslations } from "next-intl/server";
import { notFound } from "next/navigation";

import { load } from "@/lib/api/load";
import { sessionApi } from "@/lib/auth/session";
import { getBrand } from "@/lib/brand";
import { titled } from "@/lib/page-title";

import { createImageUpload, createPreset, saveItem } from "../actions";
import { getPresets } from "../presets";
import { ItemForm } from "./item-form";

export const generateMetadata = titled("Menu.itemTitle");

// 新增與編輯共用：/menu/new 是新增，/menu/{id} 是編輯。
export default async function ItemPage({ params }: PageProps<"/[locale]/app/[brand]/menu/[item]">) {
  const { brand: slug, item: id } = await params;
  const brand = await getBrand(slug);
  if (brand.role !== "admin") {
    notFound();
  }
  const api = await sessionApi();
  const [{ categories }, { presets, examples }, t] = await Promise.all([
    load(api.GET("/brands/{brand}/menu", { params: { path: { brand: slug } } })),
    getPresets(slug),
    getTranslations("Menu"),
  ]);
  const category = categories.find((c) => c.items.some((i) => i.id === id));
  const item = category?.items.find((i) => i.id === id);
  if ((id !== "new" && !item) || categories.length === 0) {
    notFound();
  }

  return (
    <div className="mx-auto flex max-w-2xl flex-col gap-6">
      <h1 className="text-2xl font-semibold tracking-tight">{item ? item.name : t("addItem")}</h1>
      <ItemForm
        action={saveItem.bind(null, slug, item?.id ?? null)}
        createUpload={createImageUpload.bind(null, slug)}
        createPreset={createPreset.bind(null, slug)}
        presets={presets}
        examples={examples}
        categories={categories.map(({ id, name }) => ({ id, name }))}
        categoryId={category?.id}
        candidates={categories
          .flatMap((c) => c.items)
          .filter((i) => i.id !== id && i.setGroups.length === 0)
          .map(({ id, name }) => ({ id, name }))}
        item={item}
      />
    </div>
  );
}
